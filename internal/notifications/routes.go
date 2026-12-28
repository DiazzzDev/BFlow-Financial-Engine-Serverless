package notifications

import "github.com/diazzzdev/bflow-serverless/internal/platform/apigw"

func (handler *Handler) routes() map[string]apigw.Route {
	return map[string]apigw.Route{
		"GET /api/v1/notifications": {
			MessageKey: "notification.list.retrieved",
			Handle:     handler.list,
			MapError:   func(err error) error { return mapError(err, "list user notifications") },
		},
		"GET /api/v1/notifications/unread-count": {
			MessageKey: "notification.unreadCount.retrieved",
			Handle:     handler.unreadCount,
			MapError:   func(err error) error { return mapError(err, "count unread notifications") },
		},
		"PATCH /api/v1/notifications/{id}/read": {
			MessageKey: "notification.markedRead", Handle: handler.markRead,
			MapError: func(err error) error { return mapError(err, "mark notification read") },
		},
		"POST /api/v1/notifications/devices": {
			MessageKey: "notification.device.registered", Handle: handler.registerDevice,
			MapError: func(err error) error { return mapError(err, "register notification device") },
		},
		"DELETE /api/v1/notifications/devices": {
			MessageKey: "notification.device.unregistered", Handle: handler.unregisterDevice,
			MapError: func(err error) error { return mapError(err, "unregister notification device") },
		},
	}
}
