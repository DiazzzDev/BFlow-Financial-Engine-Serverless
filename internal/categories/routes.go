package categories

import "github.com/diazzzdev/bflow-serverless/internal/platform/apigw"

func (handler *Handler) routes(write bool) map[string]apigw.Route {
	if write {
		return map[string]apigw.Route{
			"POST /api/v1/categories": {
				MessageKey: "category.created",
				StatusCode: 201,
				Handle:     handler.create,
				MapError:   mapError,
			},
		}
	}
	return map[string]apigw.Route{
		"GET /api/v1/categories": {
			MessageKey: "category.retrieved",
			Handle:     handler.list,
			MapError:   mapError,
		},
	}
}
