package categories

import "context"

type Repository interface {
	ListCategories(context.Context) ([]Category, error)
}

type Service interface {
	ListCategories(context.Context) ([]Category, error)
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
