package wallets

import (
	"context"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
)

type routeHandler func(*Handler, context.Context, apigw.Request, apigw.Identity) (events.APIGatewayV2HTTPResponse, error)

var routes = map[string]routeHandler{
	"GET /api/v1/wallets":               (*Handler).list,
	"GET /api/v1/wallets/{id}":          (*Handler).detail,
	"GET /api/v1/wallets/{id}/info":     (*Handler).info,
	"GET /api/v1/wallets/{id}/expenses": (*Handler).expenses,
	"GET /api/v1/wallets/{id}/incomes":  (*Handler).incomes,
	"GET /api/v1/wallets/{id}/members":  (*Handler).members,
}
