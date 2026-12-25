package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/biruk/bus-ticket/notification-service/config"
	bookingpb "github.com/biruk/bus-ticket/notification-service/internal/proto/booking"
	"github.com/biruk/bus-ticket/notification-service/internal/provider"
	"github.com/biruk/bus-ticket/notification-service/internal/queue"
	"github.com/biruk/bus-ticket/notification-service/internal/repository"
	"github.com/biruk/bus-ticket/notification-service/internal/service"
	grpc_transport "github.com/biruk/bus-ticket/notification-service/internal/transport/grpc"
	pb "github.com/biruk/bus-ticket/notification-service/proto"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("failed to load notification config: %v", err)
	}

	logger, _ := zap.NewProduction()
	defer logger.Sync() //nolint:errcheck

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Connect PostgreSQL
	dbpool, err := pgxpool.New(ctx, cfg.DBURL)
	if err != nil {
		logger.Fatal("cannot connect to notification database", zap.Error(err))
	}
	defer dbpool.Close()
	logger.Info("connected to notification postgres database")

	// 2. Connect booking-service gRPC client (used by reminder worker to verify status)
	bookingConn, err := grpc.NewClient(
		cfg.BookingServiceAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		logger.Fatal("failed connecting to booking-service", zap.Error(err))
	}
	defer bookingConn.Close()
	bookingChecker := grpc_transport.NewGRPCBookingStatusChecker(bookingpb.NewBookingServiceClient(bookingConn))

	// 3. Setup repository, providers, and asynq queue client
	queries := repository.New(dbpool)
	repo := repository.NewNotificationRepository(queries)
	emailSender := provider.NewSMTPEmailSender(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPFrom, cfg.SMTPUser, cfg.SMTPPass)
	smsSender := provider.NewMockSMSSender(logger)
	pushSender := provider.NewMockPushSender(logger)

	queueClient := queue.NewAsynqQueueClient(cfg.RedisURL)
	defer queueClient.Close() //nolint:errcheck

	// 4. Build core notification service
	svc := service.NewNotificationService(
		repo,
		queueClient,
		emailSender,
		smsSender,
		pushSender,
		bookingChecker,
		cfg.ReminderOffsets,
		logger,
	)

	// 5. Start asynq worker server
	workerSrv := queue.NewServer(cfg.RedisURL, 10, logger)
	mux := queue.NewServeMux(svc.ProcessTask, logger)
	go func() {
		logger.Info("starting asynq notification worker", zap.String("redis", cfg.RedisURL))
		if err := workerSrv.Run(mux); err != nil {
			logger.Fatal("asynq worker exited with error", zap.Error(err))
		}
	}()

	// 6. Start gRPC server
	grpcServer := grpc.NewServer()
	pb.RegisterNotificationServiceServer(grpcServer, grpc_transport.NewNotificationHandler(svc))

	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", cfg.GRPCPort))
	if err != nil {
		logger.Fatal("failed listening on gRPC port", zap.String("port", cfg.GRPCPort), zap.Error(err))
	}

	go func() {
		logger.Info("notification gRPC server listening", zap.String("port", cfg.GRPCPort))
		if err := grpcServer.Serve(lis); err != nil {
			logger.Fatal("notification gRPC server failed", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("shutting down notification-service")
	grpcServer.GracefulStop()
	workerSrv.Shutdown()
	logger.Info("notification-service stopped cleanly")
}
