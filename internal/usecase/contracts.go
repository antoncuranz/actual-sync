package usecase

import (
	"context"

	"actual-sync/internal/domain"
)

type SyncService interface {
	SyncAll(ctx context.Context) (domain.SyncRunResult, error)
}

type UseCases struct {
	Sync SyncService
}
