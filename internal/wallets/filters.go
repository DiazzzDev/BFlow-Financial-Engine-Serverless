package wallets

import (
	"errors"
	"net/url"
	"strings"

	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
)

func parsePage(request apigw.Request) (paging.Request, error) {
	values, err := request.QueryValues()
	if err != nil {
		return paging.Request{}, err
	}
	return paging.ParseRequest(values)
}

func parseFilter(values url.Values) (Filter, error) {
	filter := Filter{Query: strings.TrimSpace(values.Get("query"))}
	if value := values.Get("role"); value != "" {
		normalized := strings.ToUpper(value)
		if normalized != "OWNER" && normalized != "MEMBER" {
			return Filter{}, errors.New("invalid wallet role")
		}
		filter.Role = &normalized
	}
	if value := values.Get("scope"); value != "" {
		normalized := strings.ToUpper(value)
		if normalized != "MINE" && normalized != "SHARED" {
			return Filter{}, errors.New("invalid wallet scope")
		}
		filter.Scope = &normalized
	}
	return filter, nil
}
