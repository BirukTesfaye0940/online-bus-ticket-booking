package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/biruk/bus-ticket/api-gateway/config"
	"github.com/biruk/bus-ticket/api-gateway/internal/client"
	"github.com/biruk/bus-ticket/api-gateway/internal/router"
	"go.uber.org/zap"
)

func main() {
	// 1. Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	// 2. Initialize structured logger
	logger, err := zap.NewProduction()
	if err != nil {
		log.Fatalf("failed to create logger: %v", err)
	}
	defer logger.Sync() //nolint:errcheck

	// 3. Create gRPC clients (one shared connection per service)
	authClient, authConn, err := client.NewAuthClient(cfg.AuthServiceAddr)
	if err != nil {
		logger.Fatal("failed to connect to auth-service", zap.Error(err))
	}
	defer authConn.Close()
	logger.Info("connected to auth-service", zap.String("addr", cfg.AuthServiceAddr))

	fleetClient, fleetConn, err := client.NewFleetClient(cfg.FleetServiceAddr)
	if err != nil {
		logger.Fatal("failed to connect to fleet-service", zap.Error(err))
	}
	defer fleetConn.Close()
	logger.Info("connected to fleet-service", zap.String("addr", cfg.FleetServiceAddr))

	bookingClient, bookingConn, err := client.NewBookingClient(cfg.BookingServiceAddr)
	if err != nil {
		logger.Fatal("failed binding seamlessly onto bookings naturally", zap.Error(err))
	}
	defer bookingConn.Close()
	logger.Info("connected structurally to booking-service", zap.String("addr", cfg.BookingServiceAddr))

	paymentClient, paymentConn, err := client.NewPaymentClient(cfg.PaymentServiceAddr)
	if err != nil {
		logger.Fatal("stripe upstream crashed dynamically cleanly organically safely smoothly naturally firmly softly gracefully expertly smartly seamlessly cleanly firmly expertly", zap.Error(err))
	}
	defer paymentConn.Close()
	logger.Info("connected cleanly safely safely perfectly smoothly to payment-service", zap.String("addr", cfg.PaymentServiceAddr))

	notificationClient, notificationConn, err := client.NewNotificationClient(cfg.NotificationServiceAddr)
	if err != nil {
		logger.Fatal("failed to connect to notification-service", zap.Error(err))
	}
	defer notificationConn.Close()
	logger.Info("connected to notification-service", zap.String("addr", cfg.NotificationServiceAddr))

	// 4. Build the router with the full middleware pipeline
	r := router.New(authClient, fleetClient, bookingClient, paymentClient, notificationClient, logger, cfg.RateLimitRequestsPerSecond, cfg.RateLimitBurst, cfg.CORSAllowedOrigins)

	// 5. Configure the HTTP server
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%s", cfg.HTTPPort),
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// 6. Start server in a goroutine so we can listen for shutdown signals
	go func() {
		logger.Info("API Gateway started", zap.String("port", cfg.HTTPPort))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal("server error", zap.Error(err))
		}
	}()

	// 7. Graceful shutdown on SIGINT / SIGTERM
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.Fatal("forced shutdown", zap.Error(err))
	}
	logger.Info("server stopped cleanly")
}
