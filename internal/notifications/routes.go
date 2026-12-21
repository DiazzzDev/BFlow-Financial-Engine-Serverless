package notifications

import (
	"context"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
)

type routeHandler func(*Handler, context.Context, apigw.Request, apigw.Identity) (events.APIGatewayV2HTTPResponse, error)

var routes = map[string]routeHandler{
	"GET /api/v1/notifications":              (*Handler).list,
	"GET /api/v1/notifications/unread-count": (*Handler).unreadCount,
}
