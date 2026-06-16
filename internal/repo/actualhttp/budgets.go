package actualhttp

import (
	"context"
	"fmt"
	"net/url"
	"path"

	"actual-sync/internal/domain"
)

func (c *Client) ListAccounts(ctx context.Context, budget domain.Budget) ([]domain.Account, error) {
	var response listResponse[accountDTO]
	if err := c.request(ctx, "GET", budget.Password, path.Join("budgets", budget.SyncID, "accounts"), url.Values{}, nil, &response); err != nil {
		return nil, err
	}
	accounts := make([]domain.Account, 0, len(response.Data))
	for _, item := range response.Data {
		accounts = append(accounts, domain.Account{ID: item.ID, Name: item.Name, Closed: item.Closed})
	}
	return accounts, nil
}

func (c *Client) ListCategories(ctx context.Context, budget domain.Budget) ([]domain.Category, error) {
	var response listResponse[categoryDTO]
	if err := c.request(ctx, "GET", budget.Password, path.Join("budgets", budget.SyncID, "categories"), url.Values{}, nil, &response); err != nil {
		return nil, err
	}
	categories := make([]domain.Category, 0, len(response.Data))
	for _, item := range response.Data {
		categories = append(categories, domain.Category{ID: item.ID, Name: item.Name})
	}
	return categories, nil
}

func (c *Client) validate() error {
	if c.baseURL == nil {
		return fmt.Errorf("actual base URL is invalid")
	}
	return nil
}
