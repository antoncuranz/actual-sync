package actualhttp

import (
	"context"
	"net/url"
	"path"

	"actual-sync/internal/domain"
)

func (c *Client) ListTransactions(ctx context.Context, budget domain.Budget, accountID, sinceDate, untilDate string) ([]domain.Transaction, error) {
	var response listResponse[transactionDTO]
	query := url.Values{}
	query.Set("since_date", sinceDate)
	if untilDate != "" {
		query.Set("until_date", untilDate)
	}
	if err := c.request(ctx, "GET", budget.Password, path.Join("budgets", budget.SyncID, "accounts", accountID, "transactions"), query, nil, &response); err != nil {
		return nil, err
	}
	transactions := make([]domain.Transaction, 0, len(response.Data))
	for _, item := range response.Data {
		transactions = append(transactions, toDomainTransaction(item))
	}
	return transactions, nil
}

func (c *Client) CreateTransaction(ctx context.Context, budget domain.Budget, accountID string, transaction domain.Transaction) error {
	return c.request(ctx, "POST", budget.Password, path.Join("budgets", budget.SyncID, "accounts", accountID, "transactions"), url.Values{}, createTransactionRequest{Transaction: fromDomainTransaction(transaction)}, nil)
}

func (c *Client) UpdateTransaction(ctx context.Context, budget domain.Budget, transactionID string, transaction domain.Transaction) error {
	return c.request(ctx, "PATCH", budget.Password, path.Join("budgets", budget.SyncID, "transactions", transactionID), url.Values{}, updateTransactionRequest{Transaction: fromDomainTransaction(transaction)}, nil)
}

func (c *Client) DeleteTransaction(ctx context.Context, budget domain.Budget, transactionID string) error {
	return c.request(ctx, "DELETE", budget.Password, path.Join("budgets", budget.SyncID, "transactions", transactionID), url.Values{}, nil, nil)
}

func toDomainTransaction(item transactionDTO) domain.Transaction {
	return domain.Transaction{
		ID:              item.ID,
		AccountID:       item.Account,
		CategoryID:      item.Category,
		Date:            item.Date,
		Amount:          item.Amount,
		PayeeID:         item.Payee,
		ImportedPayee:   item.ImportedPayee,
		Notes:           item.Notes,
		ImportedID:      item.ImportedID,
		TransferID:      item.TransferID,
		Cleared:         item.Cleared,
		StartingBalance: item.StartingBalanceFlag,
	}
}

func fromDomainTransaction(item domain.Transaction) transactionDTO {
	return transactionDTO{
		ID:            item.ID,
		Account:       item.AccountID,
		Category:      item.CategoryID,
		Date:          item.Date,
		Amount:        item.Amount,
		Payee:         item.PayeeID,
		ImportedPayee: item.ImportedPayee,
		Notes:         item.Notes,
		ImportedID:    item.ImportedID,
		TransferID:    item.TransferID,
		Cleared:       item.Cleared,
	}
}
