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
	return flattenTransactions(response.Data), nil
}

func (c *Client) CreateTransaction(ctx context.Context, budget domain.Budget, accountID string, transaction domain.Transaction) error {
	return c.request(ctx, "POST", budget.Password, path.Join("budgets", budget.SyncID, "accounts", accountID, "transactions"), url.Values{}, createTransactionRequest{Transaction: createTransactionDTOFromDomain(transaction)}, nil)
}

func (c *Client) UpdateTransaction(ctx context.Context, budget domain.Budget, transactionID string, transaction domain.Transaction) error {
	return c.request(ctx, "PATCH", budget.Password, path.Join("budgets", budget.SyncID, "transactions", transactionID), url.Values{}, updateTransactionRequest{Transaction: updateTransactionDTOFromDomain(transaction)}, nil)
}

func (c *Client) DeleteTransaction(ctx context.Context, budget domain.Budget, transactionID string) error {
	return c.request(ctx, "DELETE", budget.Password, path.Join("budgets", budget.SyncID, "transactions", transactionID), url.Values{}, nil, nil)
}

func flattenTransactions(items []transactionDTO) []domain.Transaction {
	transactions := make([]domain.Transaction, 0, len(items))
	for _, item := range items {
		transactions = appendFlattenedTransactions(transactions, item, nil)
	}
	return transactions
}

func appendFlattenedTransactions(transactions []domain.Transaction, item transactionDTO, parent *domain.Transaction) []domain.Transaction {
	current := toDomainTransaction(item, parent)
	transactions = append(transactions, current)
	for _, child := range item.Subtransactions {
		transactions = appendFlattenedTransactions(transactions, child, &current)
	}
	return transactions
}

func toDomainTransaction(item transactionDTO, parent *domain.Transaction) domain.Transaction {
	transaction := domain.Transaction{
		ID:              item.ID,
		AccountID:       firstNonEmpty(item.Account, parentAccountID(parent)),
		CategoryID:      item.Category,
		Date:            firstNonEmpty(item.Date, parentDate(parent)),
		Amount:          item.Amount,
		PayeeID:         item.Payee,
		ImportedPayee:   item.ImportedPayee,
		Notes:           item.Notes,
		ImportedID:      item.ImportedID,
		TransferID:      item.TransferID,
		Cleared:         item.Cleared,
		StartingBalance: item.StartingBalanceFlag,
		Parent:          parent,
	}
	return transaction
}

func createTransactionDTOFromDomain(item domain.Transaction) transactionDTO {
	return transactionDTO{
		ID:            item.ID,
		Account:       item.AccountID,
		Category:      item.CategoryID,
		Date:          item.Date,
		Amount:        item.Amount,
		PayeeName:     item.PayeeName,
		ImportedPayee: item.ImportedPayee,
		Notes:         item.Notes,
		ImportedID:    item.ImportedID,
		TransferID:    item.TransferID,
		Cleared:       item.Cleared,
	}
}

func updateTransactionDTOFromDomain(item domain.Transaction) transactionDTO {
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

func parentAccountID(parent *domain.Transaction) string {
	if parent == nil {
		return ""
	}
	return parent.AccountID
}

func parentDate(parent *domain.Transaction) string {
	if parent == nil {
		return ""
	}
	return parent.Date
}

func firstNonEmpty(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}
