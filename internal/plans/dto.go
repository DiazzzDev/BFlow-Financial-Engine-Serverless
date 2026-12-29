package plans

import json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

// Plan is the stored plan data used to build the public response.
type Plan struct {
	ID            string
	Code          string
	Name          string
	Price         string
	BillingPeriod string
}

// Benefit describes one feature included in a plan.
type Benefit struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Limitable bool   `json:"limitable"`
	Limit     *int   `json:"limit"`
	Enabled   bool   `json:"enabled"`
}

// Response is the API representation returned for a plan.
type Response struct {
	ID            string      `json:"id"`
	Code          string      `json:"code"`
	Name          string      `json:"name"`
	Price         json.Number `json:"price"`
	BillingPeriod string      `json:"billingPeriod"`
	Benefits      []Benefit   `json:"benefits"`
}

func response(plan Plan, benefits []Benefit) Response {
	return Response{
		ID: plan.ID, Code: plan.Code, Name: plan.Name,
		Price: json.Number(plan.Price), BillingPeriod: plan.BillingPeriod,
		Benefits: benefits,
	}
}
