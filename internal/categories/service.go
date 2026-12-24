package categories

import "context"

type Repository interface {
	ListCategories(context.Context) ([]Category, error)
	CreateCategory(context.Context, CreateCategory) (Category, error)
}

type Service interface {
	ListCategories(context.Context) ([]Category, error)
	CreateCategory(context.Context, CreateCategory) (Category, error)
}

type service struct {
	repository Repository
}

func NewService(repository Repository) Service {
	return &service{repository: repository}
}

func (service *service) ListCategories(ctx context.Context) ([]Category, error) {
	return service.repository.ListCategories(ctx)
}

func (service *service) CreateCategory(ctx context.Context, input CreateCategory) (Category, error) {
	return service.repository.CreateCategory(ctx, input)
}
