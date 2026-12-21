package categories

import "github.com/diazzzdev/bflow-serverless/internal/platform/apigw"

func (handler *Handler) routes() map[string]apigw.Route {
	return map[string]apigw.Route{
		"GET /api/v1/categories": {
			MessageKey: "category.retrieved",
			Handle:     handler.list,
			MapError:   mapError,
		},
	}
}
