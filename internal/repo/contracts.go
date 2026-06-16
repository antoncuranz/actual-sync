package repo

import (
	"context"

	"actual-sync/internal/domain"
)

type ActualRepository interface {
	ListAccounts(ctx context.Context, budget domain.Budget) ([]domain.Account, error)
	ListCategories(ctx context.Context, budget domain.Budget) ([]domain.Category, error)
	ListPayees(ctx context.Context, budget domain.Budget) ([]domain.Payee, error)
	ListTransactions(ctx context.Context, budget domain.Budget, accountID, sinceDate, untilDate string) ([]domain.Transaction, error)
	CreateTransaction(ctx context.Context, budget domain.Budget, accountID string, transaction domain.Transaction) error
	UpdateTransaction(ctx context.Context, budget domain.Budget, transactionID string, transaction domain.Transaction) error
	DeleteTransaction(ctx context.Context, budget domain.Budget, transactionID string) error
}
