package transactions

import "github.com/diazzzdev/bflow-serverless/internal/platform/paging"

func page(result Page, request paging.Request) paging.PageResponse {
	return paging.NewResponse(result.Items, result.Total, len(result.Items), request)
}
