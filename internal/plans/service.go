package plans

import (
	"context"
	"fmt"
)

// Service builds plan responses from plans and their benefits.
type Service interface {
	List(context.Context) ([]Response, error)
	Get(context.Context, string) (Response, error)
}

type service struct{ repository Repository }

// NewService creates the plan response service.
func NewService(repository Repository) Service { return &service{repository: repository} }

func (service *service) List(ctx context.Context) ([]Response, error) {
	plans, err := service.repository.ListActive(ctx)
	if err != nil {
		return nil, err
	}
	responses := make([]Response, 0, len(plans))
	for _, plan := range plans {
		benefits, benefitErr := service.repository.ListBenefits(ctx, plan.ID)
		if benefitErr != nil {
			return nil, fmt.Errorf("load benefits for plan %s: %w", plan.ID, benefitErr)
		}
		responses = append(responses, response(plan, benefits))
	}
	return responses, nil
}

func (service *service) Get(ctx context.Context, id string) (Response, error) {
	plan, err := service.repository.FindActive(ctx, id)
	if err != nil {
		return Response{}, err
	}
	benefits, err := service.repository.ListBenefits(ctx, plan.ID)
	if err != nil {
		return Response{}, fmt.Errorf("load benefits for plan %s: %w", plan.ID, err)
	}
	return response(plan, benefits), nil
}
