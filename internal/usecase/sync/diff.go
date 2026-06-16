package sync

import "actual-sync/internal/domain"

type diffResult struct {
	ToCreate []domain.Transaction
	ToUpdate []domain.Transaction
	ToDelete []domain.Transaction
}

func diffTransactions(desired []domain.Transaction, actual []domain.Transaction) diffResult {
	desiredByID := make(map[string]domain.Transaction, len(desired))
	actualByID := make(map[string]domain.Transaction, len(actual))
	for _, item := range desired {
		desiredByID[item.ID] = item
	}
	for _, item := range actual {
		actualByID[item.ID] = item
	}
	result := diffResult{}
	for id, desiredItem := range desiredByID {
		actualItem, exists := actualByID[id]
		if !exists {
			result.ToCreate = append(result.ToCreate, desiredItem)
			continue
		}
		if !desiredItem.EqualCore(actualItem) {
			desiredItem.PayeeID = actualItem.PayeeID
			result.ToUpdate = append(result.ToUpdate, desiredItem)
		}
	}
	for id, actualItem := range actualByID {
		if _, exists := desiredByID[id]; !exists {
			result.ToDelete = append(result.ToDelete, actualItem)
		}
	}
	return result
}
