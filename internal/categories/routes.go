package categories

import (
	"context"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
)

type routeHandler func(*Handler, context.Context, apigw.Request) (events.APIGatewayV2HTTPResponse, error)

var routes = map[string]routeHandler{
	"GET /api/v1/categories": (*Handler).list,
}
