package plans

import (
	"context"
	"errors"
	"testing"
)

type planRepositoryFake struct {
	plans    []Plan
	benefits map[string][]Benefit
	get      Plan
	err      error
}

func (repository planRepositoryFake) ListActive(context.Context) ([]Plan, error) {
	return repository.plans, repository.err
}

func (repository planRepositoryFake) FindActive(context.Context, string) (Plan, error) {
	return repository.get, repository.err
}

func (repository planRepositoryFake) ListBenefits(_ context.Context, id string) ([]Benefit, error) {
	return repository.benefits[id], repository.err
}

func TestServiceBuildsPlanResponses(t *testing.T) {
	benefitLimit := 8
	repository := planRepositoryFake{
		plans:    []Plan{{ID: "plan-id", Code: "PRO", Name: "Pro", Price: "12.50", BillingPeriod: "MONTHLY"}},
		benefits: map[string][]Benefit{"plan-id": {{Code: "BUDGETS", Limit: &benefitLimit, Enabled: true}}},
	}
	result, err := NewService(repository).List(context.Background())
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(result) != 1 || result[0].ID != "plan-id" || result[0].Price != "12.50" ||
		len(result[0].Benefits) != 1 || result[0].Benefits[0].Limit != &benefitLimit {
		t.Fatalf("List() = %#v", result)
	}
}

func TestServicePreservesNotFound(t *testing.T) {
	repository := planRepositoryFake{err: ErrNotFound}
	_, err := NewService(repository).Get(context.Background(), "missing")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get() error = %v, want ErrNotFound", err)
	}
}
