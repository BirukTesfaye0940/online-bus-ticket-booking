package handler

import (
	"net/http"
	"strconv"

	"github.com/biruk/bus-ticket/api-gateway/internal/middleware"
	pb "github.com/biruk/bus-ticket/api-gateway/internal/proto/notification"
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type NotificationHandler struct {
	notificationClient pb.NotificationServiceClient
}

func NewNotificationHandler(nc pb.NotificationServiceClient) *NotificationHandler {
	return &NotificationHandler{notificationClient: nc}
}

// ListMyNotifications handles GET /api/v1/notifications
func (h *NotificationHandler) ListMyNotifications(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}

	limit, offset := parseLimitOffset(r)
	resp, err := h.notificationClient.ListUserNotifications(r.Context(), &pb.ListUserNotificationsRequest{
		UserId: userID,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}

// ListFailedNotifications handles GET /api/v1/admin/notifications/failed
func (h *NotificationHandler) ListFailedNotifications(w http.ResponseWriter, r *http.Request) {
	limit, offset := parseLimitOffset(r)
	resp, err := h.notificationClient.ListFailedNotifications(r.Context(), &pb.ListFailedNotificationsRequest{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}

// RetryNotification handles POST /api/v1/admin/notifications/{id}/retry
func (h *NotificationHandler) RetryNotification(w http.ResponseWriter, r *http.Request) {
	notificationID := chi.URLParam(r, "id")
	if notificationID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing notification id"})
		return
	}

	resp, err := h.notificationClient.RetryNotification(r.Context(), &pb.RetryNotificationRequest{
		NotificationId: notificationID,
	})
	if err != nil {
		switch status.Code(err) {
		case codes.NotFound:
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "notification not found"})
		case codes.FailedPrecondition:
			writeJSON(w, http.StatusConflict, map[string]string{"error": status.Convert(err).Message()})
		case codes.InvalidArgument:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": status.Convert(err).Message()})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}

func parseLimitOffset(r *http.Request) (int32, int32) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if limit <= 0 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return int32(limit), int32(offset)
}
