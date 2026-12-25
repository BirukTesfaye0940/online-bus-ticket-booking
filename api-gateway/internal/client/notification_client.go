package client

import (
	"fmt"
	"time"

	pb "github.com/biruk/bus-ticket/api-gateway/internal/proto/notification"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

func NewNotificationClient(addr string) (pb.NotificationServiceClient, *grpc.ClientConn, error) {
	conn, err := grpc.NewClient(
		addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                10 * time.Second,
			Timeout:             3 * time.Second,
			PermitWithoutStream: true,
		}),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to connect to notification-service at %s: %w", addr, err)
	}

	return pb.NewNotificationServiceClient(conn), conn, nil
}
