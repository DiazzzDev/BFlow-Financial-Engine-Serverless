package plans

import (
	"net/http"

	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
)

func (handler *Handler) routes() map[string]apigw.Route {
	return map[string]apigw.Route{
		"GET /api/v1/plans": {
			Public: true, MessageKey: "subscription.plan.list.retrieved",
			StatusCode: http.StatusOK, Handle: handler.list,
		},
		"GET /api/v1/plans/{id}": {
			Public: true, Middleware: []apigw.Middleware{apigw.ValidatePathUUID("id", "plan id must be a UUID")},
			MessageKey: "subscription.plan.retrieved", StatusCode: http.StatusOK,
			Handle: handler.get, MapError: handler.mapError,
		},
	}
}
