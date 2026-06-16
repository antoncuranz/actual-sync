package actualhttp

import (
	"context"
	"net/url"
	"path"

	"actual-sync/internal/domain"
)

func (c *Client) ListPayees(ctx context.Context, budget domain.Budget) ([]domain.Payee, error) {
	var response listResponse[payeeDTO]
	if err := c.request(ctx, "GET", budget.Password, path.Join("budgets", budget.SyncID, "payees"), url.Values{}, nil, &response); err != nil {
		return nil, err
	}
	payees := make([]domain.Payee, 0, len(response.Data))
	for _, item := range response.Data {
		payees = append(payees, domain.Payee{ID: item.ID, Name: item.Name})
	}
	return payees, nil
}
