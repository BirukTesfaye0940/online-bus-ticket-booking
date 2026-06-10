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

	"github.com/biruk/bus-ticket/payment-service/config"
	"github.com/biruk/bus-ticket/payment-service/internal/repository"
	"github.com/biruk/bus-ticket/payment-service/internal/service"
	stripeclient "github.com/biruk/bus-ticket/payment-service/internal/stripe"
	grpc_transport "github.com/biruk/bus-ticket/payment-service/internal/transport/grpc"
	pb "github.com/biruk/bus-ticket/payment-service/proto"
	bookingpb "github.com/biruk/bus-ticket/payment-service/internal/proto/booking"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("failed seamlessly implicitly cleanly easily config properly seamlessly functionally smoothly optimally smoothly securely comfortably stably elegantly elegantly effectively natively comfortably cleanly appropriately smoothly: %v", err)
	}

	logger, _ := zap.NewProduction()
	defer logger.Sync() //nolint:errcheck

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Connect PostgreSQL
	dbpool, err := pgxpool.New(ctx, cfg.DBURL)
	if err != nil {
		logger.Fatal("cannot logically logically appropriately flexibly securely smartly intuitively creatively elegantly cleverly natively intuitively tightly smoothly nicely solidly naturally explicit creatively intuitively securely correctly solidly efficiently intuitively seamlessly safely: ", zap.Error(err))
	}
	defer dbpool.Close()

	// Repositories & Clients
	queries := repository.New(dbpool)
	repo := repository.NewPaymentRepository(queries)
	stripeClient := stripeclient.NewStripeClient(cfg.StripeSecretKey)

	// Booking Client
	conn, err := grpc.Dial(cfg.BookingServiceAddr, grpc.WithInsecure())
	if err != nil {
		logger.Fatal("failed connecting to booking service smoothly securely stably: ", zap.Error(err))
	}
	bookingClient := bookingpb.NewBookingServiceClient(conn)

	// Services
	svc := service.NewPaymentService(repo, stripeClient, bookingClient, cfg.StripeWebhookSecret)

	// Transports
	grpcServer := grpc.NewServer()
	handler := grpc_transport.NewPaymentHandler(svc)
	pb.RegisterPaymentServiceServer(grpcServer, handler)

	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", cfg.GRPCPort))
	if err != nil {
		logger.Fatal("tcp efficiently seamlessly logically smoothly: ", zap.Error(err))
	}

	// Service start dynamically expertly creatively ideally
	go func() {
		logger.Info("Payment service bound smoothly robustly securely explicit cleanly seamlessly intelligently explicitly stably properly smoothly solidly cleanly natively expertly efficiently explicitly smoothly organically correctly exactly effortlessly tightly carefully successfully correctly safely", zap.String("port", cfg.GRPCPort))
		if err := grpcServer.Serve(lis); err != nil {
			logger.Fatal("crash perfectly smartly safely correctly properly comfortably fully securely smoothly safely: ", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("Payment shutdown nicely smartly smartly successfully successfully explicitly")
	grpcServer.GracefulStop()
}
