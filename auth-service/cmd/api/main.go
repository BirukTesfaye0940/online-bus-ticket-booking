package main

import (
	"context"
	"fmt"
	"log"
	"net"

	"github.com/biruk/bus-ticket/auth-service/config"
	notifpb "github.com/biruk/bus-ticket/auth-service/internal/proto/notification"
	"github.com/biruk/bus-ticket/auth-service/internal/repository"
	"github.com/biruk/bus-ticket/auth-service/internal/service"
	transport "github.com/biruk/bus-ticket/auth-service/internal/transport/grpc"
	pb "github.com/biruk/bus-ticket/auth-service/proto"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"
)

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	pool, err := pgxpool.New(context.Background(), cfg.DBURL)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(context.Background()); err != nil {
		log.Fatalf("failed to ping database: %v", err)
	}

	queries := repository.New(pool)
	userRepo := repository.NewUserRepository(queries)
	companyRepo := repository.NewCompanyRepository(queries)
	verificationRepo := repository.NewVerificationRepository(queries)

	var notifClient notifpb.NotificationServiceClient
	if cfg.EmailVerificationEnabled {
		notifConn, err := grpc.NewClient(
			cfg.NotificationServiceAddr,
			grpc.WithTransportCredentials(insecure.NewCredentials()),
		)
		if err != nil {
			log.Fatalf("failed to connect to notification-service: %v", err)
		}
		defer notifConn.Close()
		notifClient = notifpb.NewNotificationServiceClient(notifConn)
	}

	authService := service.WithCompanyRepository(
		service.WithEmailVerification(
			service.NewAuthService(userRepo, cfg.JWTSecret, cfg.TokenDuration),
			verificationRepo,
			notifClient,
			cfg.EmailVerificationEnabled,
			cfg.VerificationCodeTTL,
		),
		companyRepo,
	)
	authHandler := transport.NewAuthHandler(authService)

	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", cfg.GRPCPort))
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	grpcServer := grpc.NewServer()
	pb.RegisterAuthServiceServer(grpcServer, authHandler)
	reflection.Register(grpcServer)

	log.Printf("starting gRPC server on port %s", cfg.GRPCPort)
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
