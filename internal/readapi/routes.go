package readapi

import (
	"context"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
)

type routeHandler func(*Handler, context.Context, apigw.Request, apigw.Identity) (events.APIGatewayV2HTTPResponse, error)

var routeTables = map[Domain]map[string]routeHandler{}
