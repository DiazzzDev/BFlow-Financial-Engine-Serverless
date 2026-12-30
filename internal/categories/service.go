package categories

import "context"

// Repository is the public type used by this package.
type Repository interface {
	ListCategories(context.Context) ([]Category, error)
	CreateCategory(context.Context, CreateCategory) (Category, error)
}

// Service is the public type used by this package.
type Service interface {
	ListCategories(context.Context) ([]Category, error)
	CreateCategory(context.Context, CreateCategory) (Category, error)
}

type service struct {
	repository Repository
}

// NewService constructs a new Service.
func NewService(repository Repository) Service {
	return &service{repository: repository}
}

func (service *service) ListCategories(ctx context.Context) ([]Category, error) {
	return service.repository.ListCategories(ctx)
}

func (service *service) CreateCategory(ctx context.Context, input CreateCategory) (Category, error) {
	return service.repository.CreateCategory(ctx, input)
}
