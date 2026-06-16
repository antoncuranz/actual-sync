package domain

type SyncRule struct {
	Name                 string `json:"name,omitempty"`
	SourceBudgetSyncID   string `json:"sourceBudgetSyncId"`
	SourceBudgetPassword string `json:"sourceBudgetPassword"`
	SourceCategoryID     string `json:"sourceCategoryId"`
	TargetBudgetSyncID   string `json:"targetBudgetSyncId"`
	TargetBudgetPassword string `json:"targetBudgetPassword"`
	TargetAccountID      string `json:"targetAccountId"`
}

func (r SyncRule) Key() string {
	if r.Name != "" {
		return r.Name
	}
	return r.SourceBudgetSyncID + ":" + r.SourceCategoryID + "->" + r.TargetBudgetSyncID + ":" + r.TargetAccountID
}
