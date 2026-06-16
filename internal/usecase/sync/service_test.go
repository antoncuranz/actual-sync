package sync

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"actual-sync/internal/domain"
	"actual-sync/internal/repo/actualhttp"

	json "github.com/goccy/go-json"
	"github.com/rs/zerolog"
)

type stubRepo struct {
	accounts       []domain.Account
	categories     []domain.Category
	payeesByBudget map[string][]domain.Payee
	sourceByBudget map[string][]domain.Transaction
	targetByBudget map[string][]domain.Transaction
	created        []domain.Transaction
	updated        []domain.Transaction
	deleted        []string
	listCalls      []string
}

func (s *stubRepo) ListAccounts(context.Context, domain.Budget) ([]domain.Account, error) {
	return s.accounts, nil
}

func (s *stubRepo) ListCategories(context.Context, domain.Budget) ([]domain.Category, error) {
	return s.categories, nil
}

func (s *stubRepo) ListPayees(_ context.Context, budget domain.Budget) ([]domain.Payee, error) {
	return s.payeesByBudget[budget.SyncID], nil
}

func (s *stubRepo) ListTransactions(_ context.Context, budget domain.Budget, accountID, _, _ string) ([]domain.Transaction, error) {
	s.listCalls = append(s.listCalls, budget.SyncID+":"+accountID)
	if value, ok := s.sourceByBudget[budget.SyncID]; ok {
		filtered := make([]domain.Transaction, 0, len(value))
		for _, item := range value {
			if item.AccountID == accountID {
				filtered = append(filtered, item)
			}
		}
		return filtered, nil
	}
	if value, ok := s.targetByBudget[budget.SyncID]; ok {
		filtered := make([]domain.Transaction, 0, len(value))
		for _, item := range value {
			if item.AccountID == accountID {
				filtered = append(filtered, item)
			}
		}
		return filtered, nil
	}
	return nil, nil
}

func (s *stubRepo) CreateTransaction(_ context.Context, _ domain.Budget, _ string, transaction domain.Transaction) error {
	s.created = append(s.created, transaction)
	return nil
}

func (s *stubRepo) UpdateTransaction(_ context.Context, _ domain.Budget, _ string, transaction domain.Transaction) error {
	s.updated = append(s.updated, transaction)
	return nil
}

func (s *stubRepo) DeleteTransaction(_ context.Context, _ domain.Budget, transactionID string) error {
	s.deleted = append(s.deleted, transactionID)
	return nil
}

func TestDiffTransactions(t *testing.T) {
	desired := []domain.Transaction{{ID: "1", AccountID: "a", Date: "2026-06-01", Amount: 10}, {ID: "2", AccountID: "a", Date: "2026-06-02", Amount: 20}}
	actual := []domain.Transaction{{ID: "2", AccountID: "a", Date: "2026-06-02", Amount: 30}, {ID: "3", AccountID: "a", Date: "2026-06-03", Amount: 40}}
	result := diffTransactions(desired, actual)
	if len(result.ToCreate) != 1 || result.ToCreate[0].ID != "1" {
		t.Fatalf("unexpected create diff: %+v", result.ToCreate)
	}
	if len(result.ToUpdate) != 1 || result.ToUpdate[0].ID != "2" {
		t.Fatalf("unexpected update diff: %+v", result.ToUpdate)
	}
	if len(result.ToDelete) != 1 || result.ToDelete[0].ID != "3" {
		t.Fatalf("unexpected delete diff: %+v", result.ToDelete)
	}
}

func TestTransformTransactionDropsCategory(t *testing.T) {
	source := domain.Transaction{ID: "tx1", AccountID: "source", CategoryID: "cat", Date: "2026-06-01", Amount: 25, PayeeID: "source-payee", ImportedPayee: "Coffee", Cleared: true}
	result := transformTransaction(source, "target", "Coffee Shop")
	if result.CategoryID != "" {
		t.Fatalf("expected empty category, got %q", result.CategoryID)
	}
	if result.AccountID != "target" {
		t.Fatalf("expected target account, got %q", result.AccountID)
	}
	if result.PayeeID != "" {
		t.Fatalf("expected empty payee id, got %q", result.PayeeID)
	}
	if result.PayeeName != "Coffee Shop" {
		t.Fatalf("expected payee name, got %q", result.PayeeName)
	}
}

func TestTransformTransactionUsesParentNotesForChild(t *testing.T) {
	parent := domain.Transaction{ID: "parent", Notes: "parent-notes"}
	child := domain.Transaction{ID: "child", AccountID: "source", CategoryID: "cat", Date: "2026-06-01", Amount: 25, Notes: "child-notes", Parent: &parent}
	result := transformTransaction(child, "target", "")
	if result.Notes != "parent-notes" {
		t.Fatalf("expected parent notes, got %q", result.Notes)
	}
}

func TestTransformTransactionUsesOwnNotesForParent(t *testing.T) {
	transaction := domain.Transaction{ID: "tx1", AccountID: "source", CategoryID: "cat", Date: "2026-06-01", Amount: 25, Notes: "own-notes"}
	result := transformTransaction(transaction, "target", "")
	if result.Notes != "own-notes" {
		t.Fatalf("expected own notes, got %q", result.Notes)
	}
}

func TestEqualCoreIgnoresParentRelationship(t *testing.T) {
	parent := domain.Transaction{ID: "parent", Notes: "parent-notes"}
	left := domain.Transaction{ID: "tx", AccountID: "acct", Date: "2026-06-01", Amount: 25, Notes: "notes", Parent: &parent}
	right := domain.Transaction{ID: "tx", AccountID: "acct", Date: "2026-06-01", Amount: 25, Notes: "notes"}
	if !left.EqualCore(right) {
		t.Fatalf("expected EqualCore to ignore parent relationship")
	}
}

func TestFilterSourceTransactionsStartingBalanceIsPerRow(t *testing.T) {
	service := NewService(&stubRepo{}, Config{LookbackDays: 30, Log: zerolog.Nop()})
	parent := domain.Transaction{ID: "parent", CategoryID: "cat", Date: "2026-06-01", StartingBalance: true}
	child := domain.Transaction{ID: "child", CategoryID: "cat", Date: "2026-06-01", Parent: &parent}
	filtered := service.filterSourceTransactions([]domain.Transaction{parent, child}, "cat", "2026-05-01")
	if len(filtered) != 1 || filtered[0].ID != "child" {
		t.Fatalf("expected only child row, got %+v", filtered)
	}
}

func TestServiceSyncAllCreateUpdateDelete(t *testing.T) {
	now := time.Now().UTC().Format("2006-01-02")
	repo := &stubRepo{
		accounts:   []domain.Account{{ID: "source-account"}, {ID: "target-account"}},
		categories: []domain.Category{{ID: "source-category"}},
		sourceByBudget: map[string][]domain.Transaction{
			"source-budget": {
				{ID: "create", AccountID: "source-account", CategoryID: "source-category", Date: now, Amount: 10},
				{ID: "update", AccountID: "source-account", CategoryID: "source-category", Date: now, Amount: 11},
			},
		},
		targetByBudget: map[string][]domain.Transaction{
			"target-budget": {
				{ID: "update", AccountID: "target-account", Date: now, Amount: 15},
				{ID: "delete", AccountID: "target-account", Date: now, Amount: 20},
			},
		},
	}
	service := NewService(repo, Config{LookbackDays: 30, Rules: []RuleConfig{{SourceBudgetSyncID: "source-budget", SourceCategoryID: "source-category", TargetBudgetSyncID: "target-budget", TargetAccountID: "target-account"}}, Log: zerolog.Nop()})
	result, err := service.SyncAll(context.Background())
	if err != nil {
		t.Fatalf("expected success, got error %v", err)
	}
	if result.Created != 1 || result.Updated != 1 || result.Deleted != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(repo.created) != 1 || repo.created[0].CategoryID != "" {
		t.Fatalf("expected category-less create, got %+v", repo.created)
	}
}

func TestServiceSyncAllResolvesPayeeNameForCreates(t *testing.T) {
	now := time.Now().UTC().Format("2006-01-02")
	repo := &stubRepo{
		accounts:       []domain.Account{{ID: "source-account"}, {ID: "target-account"}},
		categories:     []domain.Category{{ID: "source-category"}},
		payeesByBudget: map[string][]domain.Payee{"source-budget": []domain.Payee{{ID: "source-payee", Name: "Coffee Shop"}}},
		sourceByBudget: map[string][]domain.Transaction{
			"source-budget": {{ID: "create", AccountID: "source-account", CategoryID: "source-category", Date: now, Amount: 10, PayeeID: "source-payee"}},
		},
		targetByBudget: map[string][]domain.Transaction{"target-budget": {}},
	}
	service := NewService(repo, Config{LookbackDays: 30, Rules: []RuleConfig{{SourceBudgetSyncID: "source-budget", SourceCategoryID: "source-category", TargetBudgetSyncID: "target-budget", TargetAccountID: "target-account"}}, Log: zerolog.Nop()})
	result, err := service.SyncAll(context.Background())
	if err != nil {
		t.Fatalf("expected success, got error %v", err)
	}
	if result.Created != 1 || len(repo.created) != 1 {
		t.Fatalf("unexpected result: %+v created=%+v", result, repo.created)
	}
	if repo.created[0].PayeeName != "Coffee Shop" || repo.created[0].PayeeID != "" {
		t.Fatalf("expected resolved payee_name only, got %+v", repo.created[0])
	}
}

func TestServiceSyncAllOmitsPayeeWhenSourcePayeeIsUnresolved(t *testing.T) {
	now := time.Now().UTC().Format("2006-01-02")
	repo := &stubRepo{
		accounts:       []domain.Account{{ID: "source-account"}, {ID: "target-account"}},
		categories:     []domain.Category{{ID: "source-category"}},
		payeesByBudget: map[string][]domain.Payee{"source-budget": []domain.Payee{{ID: "other-payee", Name: "Other"}}},
		sourceByBudget: map[string][]domain.Transaction{
			"source-budget": {{ID: "create", AccountID: "source-account", CategoryID: "source-category", Date: now, Amount: 10, PayeeID: "missing-payee"}},
		},
		targetByBudget: map[string][]domain.Transaction{"target-budget": {}},
	}
	service := NewService(repo, Config{LookbackDays: 30, Rules: []RuleConfig{{SourceBudgetSyncID: "source-budget", SourceCategoryID: "source-category", TargetBudgetSyncID: "target-budget", TargetAccountID: "target-account"}}, Log: zerolog.Nop()})
	result, err := service.SyncAll(context.Background())
	if err != nil {
		t.Fatalf("expected success, got error %v", err)
	}
	if result.Created != 1 || len(repo.created) != 1 {
		t.Fatalf("unexpected result: %+v created=%+v", result, repo.created)
	}
	if repo.created[0].PayeeName != "" || repo.created[0].PayeeID != "" {
		t.Fatalf("expected no payee fields, got %+v", repo.created[0])
	}
}

func TestServiceExportsOnlyMatchingChildTransactions(t *testing.T) {
	now := time.Now().UTC().Format("2006-01-02")
	parent := domain.Transaction{ID: "parent", AccountID: "source-account", CategoryID: "other", Date: now, Notes: "parent-notes"}
	child := domain.Transaction{ID: "child", AccountID: "source-account", CategoryID: "source-category", Date: now, Notes: "child-notes", Parent: &parent}
	repo := &stubRepo{
		accounts:   []domain.Account{{ID: "source-account"}, {ID: "target-account"}},
		categories: []domain.Category{{ID: "source-category"}},
		sourceByBudget: map[string][]domain.Transaction{
			"source-budget": {parent, child},
		},
		targetByBudget: map[string][]domain.Transaction{"target-budget": {}},
	}
	service := NewService(repo, Config{LookbackDays: 30, Rules: []RuleConfig{{SourceBudgetSyncID: "source-budget", SourceCategoryID: "source-category", TargetBudgetSyncID: "target-budget", TargetAccountID: "target-account"}}, Log: zerolog.Nop()})
	result, err := service.SyncAll(context.Background())
	if err != nil {
		t.Fatalf("expected success, got error %v", err)
	}
	if result.Created != 1 || len(repo.created) != 1 || repo.created[0].ID != "child" {
		t.Fatalf("expected only matching child export, got result=%+v created=%+v", result, repo.created)
	}
	if repo.created[0].Notes != "parent-notes" {
		t.Fatalf("expected inherited parent notes, got %+v", repo.created[0])
	}
}

func TestServiceDoesNotExportNonMatchingChildrenWhenParentMatches(t *testing.T) {
	now := time.Now().UTC().Format("2006-01-02")
	parent := domain.Transaction{ID: "parent", AccountID: "source-account", CategoryID: "source-category", Date: now, Notes: "parent-notes"}
	child := domain.Transaction{ID: "child", AccountID: "source-account", CategoryID: "other", Date: now, Notes: "child-notes", Parent: &parent}
	repo := &stubRepo{
		accounts:   []domain.Account{{ID: "source-account"}, {ID: "target-account"}},
		categories: []domain.Category{{ID: "source-category"}},
		sourceByBudget: map[string][]domain.Transaction{
			"source-budget": {parent, child},
		},
		targetByBudget: map[string][]domain.Transaction{"target-budget": {}},
	}
	service := NewService(repo, Config{LookbackDays: 30, Rules: []RuleConfig{{SourceBudgetSyncID: "source-budget", SourceCategoryID: "source-category", TargetBudgetSyncID: "target-budget", TargetAccountID: "target-account"}}, Log: zerolog.Nop()})
	result, err := service.SyncAll(context.Background())
	if err != nil {
		t.Fatalf("expected success, got error %v", err)
	}
	if result.Created != 1 || len(repo.created) != 1 || repo.created[0].ID != "parent" {
		t.Fatalf("expected only parent export, got result=%+v created=%+v", result, repo.created)
	}
}

func TestServiceMultipleRulesSingleRun(t *testing.T) {
	now := time.Now().UTC().Format("2006-01-02")
	repo := &stubRepo{
		accounts:   []domain.Account{{ID: "source-account-1"}, {ID: "source-account-2"}, {ID: "target-account"}},
		categories: []domain.Category{{ID: "cat-1"}, {ID: "cat-2"}},
		sourceByBudget: map[string][]domain.Transaction{
			"source-budget-1": {{ID: "one", AccountID: "source-account-1", CategoryID: "cat-1", Date: now, Amount: 10}},
			"source-budget-2": {{ID: "two", AccountID: "source-account-2", CategoryID: "cat-2", Date: now, Amount: 20}},
		},
		targetByBudget: map[string][]domain.Transaction{"target-budget": {}},
	}
	service := NewService(repo, Config{LookbackDays: 30, Rules: []RuleConfig{{SourceBudgetSyncID: "source-budget-1", SourceCategoryID: "cat-1", TargetBudgetSyncID: "target-budget", TargetAccountID: "target-account"}, {SourceBudgetSyncID: "source-budget-2", SourceCategoryID: "cat-2", TargetBudgetSyncID: "target-budget", TargetAccountID: "target-account"}}, Log: zerolog.Nop()})
	result, err := service.SyncAll(context.Background())
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if result.RuleCount != 2 || result.Created != 2 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestServiceCollisionFails(t *testing.T) {
	now := time.Now().UTC().Format("2006-01-02")
	repo := &stubRepo{
		accounts:   []domain.Account{{ID: "source-account-1"}, {ID: "source-account-2"}, {ID: "target-account"}},
		categories: []domain.Category{{ID: "source-category"}},
		sourceByBudget: map[string][]domain.Transaction{
			"source-budget-1": {{ID: "same", AccountID: "source-account-1", CategoryID: "source-category", Date: now}},
			"source-budget-2": {{ID: "same", AccountID: "source-account-2", CategoryID: "source-category", Date: now}},
		},
		targetByBudget: map[string][]domain.Transaction{"target-budget": {}},
	}
	service := NewService(repo, Config{LookbackDays: 30, Rules: []RuleConfig{{SourceBudgetSyncID: "source-budget-1", SourceCategoryID: "source-category", TargetBudgetSyncID: "target-budget", TargetAccountID: "target-account"}, {SourceBudgetSyncID: "source-budget-2", SourceCategoryID: "source-category", TargetBudgetSyncID: "target-budget", TargetAccountID: "target-account"}}, Log: zerolog.Nop()})
	result, err := service.SyncAll(context.Background())
	if err == nil || result.Status != "failed" {
		t.Fatalf("expected failure, got result=%+v err=%v", result, err)
	}
}

func TestServiceCollisionFailsForFlattenedChildTransactions(t *testing.T) {
	now := time.Now().UTC().Format("2006-01-02")
	parent1 := domain.Transaction{ID: "parent-1", AccountID: "source-account-1", CategoryID: "other", Date: now}
	child1 := domain.Transaction{ID: "same-child", AccountID: "source-account-1", CategoryID: "source-category", Date: now, Parent: &parent1}
	parent2 := domain.Transaction{ID: "parent-2", AccountID: "source-account-2", CategoryID: "other", Date: now}
	child2 := domain.Transaction{ID: "same-child", AccountID: "source-account-2", CategoryID: "source-category", Date: now, Parent: &parent2}
	repo := &stubRepo{
		accounts:   []domain.Account{{ID: "source-account-1"}, {ID: "source-account-2"}, {ID: "target-account"}},
		categories: []domain.Category{{ID: "source-category"}},
		sourceByBudget: map[string][]domain.Transaction{
			"source-budget-1": {parent1, child1},
			"source-budget-2": {parent2, child2},
		},
		targetByBudget: map[string][]domain.Transaction{"target-budget": {}},
	}
	service := NewService(repo, Config{LookbackDays: 30, Rules: []RuleConfig{{SourceBudgetSyncID: "source-budget-1", SourceCategoryID: "source-category", TargetBudgetSyncID: "target-budget", TargetAccountID: "target-account"}, {SourceBudgetSyncID: "source-budget-2", SourceCategoryID: "source-category", TargetBudgetSyncID: "target-budget", TargetAccountID: "target-account"}}, Log: zerolog.Nop()})
	result, err := service.SyncAll(context.Background())
	if err == nil || result.Status != "failed" || !strings.Contains(err.Error(), "same-child") {
		t.Fatalf("expected flattened child collision, got result=%+v err=%v", result, err)
	}
}

func TestPatchInsteadOfDeleteCreate(t *testing.T) {
	desired := []domain.Transaction{{ID: "same", AccountID: "target", Date: "2026-06-01", Amount: 99}}
	actual := []domain.Transaction{{ID: "same", AccountID: "target", Date: "2026-06-01", Amount: 10}}
	result := diffTransactions(desired, actual)
	if len(result.ToUpdate) != 1 || len(result.ToCreate) != 0 || len(result.ToDelete) != 0 {
		t.Fatalf("unexpected diff: %+v", result)
	}
}

func TestDiffTransactionsPreservesActualPayeeIDForUpdates(t *testing.T) {
	desired := []domain.Transaction{{ID: "same", AccountID: "target", Date: "2026-06-01", Amount: 99, PayeeID: "", PayeeName: "Coffee Shop"}}
	actual := []domain.Transaction{{ID: "same", AccountID: "target", Date: "2026-06-01", Amount: 10, PayeeID: "target-payee"}}
	result := diffTransactions(desired, actual)
	if len(result.ToUpdate) != 1 {
		t.Fatalf("unexpected diff: %+v", result)
	}
	if result.ToUpdate[0].PayeeID != "target-payee" {
		t.Fatalf("expected update to preserve actual payee id, got %+v", result.ToUpdate[0])
	}
}

func TestDeleteLimitedToTargetAccountWindow(t *testing.T) {
	now := time.Now().UTC().Format("2006-01-02")
	repo := &stubRepo{
		accounts:   []domain.Account{{ID: "source-account"}, {ID: "target-account"}},
		categories: []domain.Category{{ID: "source-category"}},
		sourceByBudget: map[string][]domain.Transaction{
			"source-budget": {},
		},
		targetByBudget: map[string][]domain.Transaction{
			"target-budget": {{ID: "stale", AccountID: "target-account", Date: now, Amount: 1}},
		},
	}
	service := NewService(repo, Config{LookbackDays: 30, Rules: []RuleConfig{{SourceBudgetSyncID: "source-budget", SourceCategoryID: "source-category", TargetBudgetSyncID: "target-budget", TargetAccountID: "target-account"}}, Log: zerolog.Nop()})
	result, err := service.SyncAll(context.Background())
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if result.Deleted != 1 || len(repo.deleted) != 1 || repo.deleted[0] != "stale" {
		t.Fatalf("unexpected deletes: %+v %v", result, repo.deleted)
	}
}

func TestSyncFailureCounts(t *testing.T) {
	repo := &stubRepo{accounts: []domain.Account{}, categories: []domain.Category{{ID: "cat"}}, sourceByBudget: map[string][]domain.Transaction{"source-budget": {}}, targetByBudget: map[string][]domain.Transaction{"target-budget": {}}}
	service := NewService(repo, Config{LookbackDays: 30, Rules: []RuleConfig{{SourceBudgetSyncID: "source-budget", SourceCategoryID: "cat", TargetBudgetSyncID: "target-budget", TargetAccountID: "missing-account"}}, Log: zerolog.Nop()})
	result, err := service.SyncAll(context.Background())
	if err == nil {
		t.Fatal("expected failure")
	}
	if result.FailedRules != 1 || len(result.Results) != 1 || result.Results[0].Status != "failed" {
		t.Fatalf("expected one failed rule result, got %+v", result)
	}
}

func TestDuplicateRulesFailValidation(t *testing.T) {
	service := NewService(&stubRepo{}, Config{LookbackDays: 30, Rules: []RuleConfig{{SourceBudgetSyncID: "source-budget", SourceCategoryID: "cat", TargetBudgetSyncID: "target-budget", TargetAccountID: "target-account"}, {SourceBudgetSyncID: "source-budget", SourceCategoryID: "cat", TargetBudgetSyncID: "target-budget", TargetAccountID: "target-account"}}, Log: zerolog.Nop()})
	result, err := service.SyncAll(context.Background())
	if err == nil || result.Status != "failed" {
		t.Fatalf("expected duplicate-rule failure, got result=%+v err=%v", result, err)
	}
}

func TestActualHTTPClientSendsEncryptionPassword(t *testing.T) {
	var gotPassword string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPassword = r.Header.Get("budget-encryption-password")
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()
	client := actualhttp.New(server.URL, "key", time.Second)
	_, err := client.ListTransactions(context.Background(), domain.Budget{SyncID: "budget", Password: "secret"}, "account", "2026-01-01", "2026-01-31")
	if err != nil {
		t.Fatalf("list transactions: %v", err)
	}
	if gotPassword != "secret" {
		t.Fatalf("expected encryption password header, got %q", gotPassword)
	}
}

func TestActualHTTPClientSendsEncryptionPasswordForPayees(t *testing.T) {
	var gotPassword string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPassword = r.Header.Get("budget-encryption-password")
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()
	client := actualhttp.New(server.URL, "key", time.Second)
	_, err := client.ListPayees(context.Background(), domain.Budget{SyncID: "budget", Password: "secret"})
	if err != nil {
		t.Fatalf("list payees: %v", err)
	}
	if gotPassword != "secret" {
		t.Fatalf("expected encryption password header, got %q", gotPassword)
	}
}

func TestActualHTTPClientIntegrationCRUD(t *testing.T) {
	steps := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		steps = append(steps, r.Method+" "+r.URL.Path)
		w.Header().Set("content-type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/accounts/"):
			_, _ = w.Write([]byte(`{"data":[{"id":"t1","account":"acct","category":"cat","date":"2026-06-01","amount":10}]}`))
		default:
			_, _ = w.Write([]byte(`{"message":"ok"}`))
		}
	}))
	defer server.Close()
	client := actualhttp.New(server.URL, "key", time.Second)
	budget := domain.Budget{SyncID: "budget"}
	transactions, err := client.ListTransactions(context.Background(), budget, "acct", "2026-06-01", "2026-06-30")
	if err != nil || len(transactions) != 1 {
		t.Fatalf("list transactions failed: %v %+v", err, transactions)
	}
	if err := client.CreateTransaction(context.Background(), budget, "acct", domain.Transaction{ID: "t1", AccountID: "acct", Date: "2026-06-01"}); err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if err := client.UpdateTransaction(context.Background(), budget, "t1", domain.Transaction{ID: "t1", AccountID: "acct", Date: "2026-06-01"}); err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if err := client.DeleteTransaction(context.Background(), budget, "t1"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if len(steps) != 4 {
		t.Fatalf("expected 4 requests, got %v", steps)
	}
}

func TestClientReportsAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad request", http.StatusBadRequest)
	}))
	defer server.Close()
	client := actualhttp.New(server.URL, "key", time.Second)
	_, err := client.ListAccounts(context.Background(), domain.Budget{SyncID: "budget"})
	if err == nil || !strings.Contains(err.Error(), "status 400") {
		t.Fatalf("expected api error, got %v", err)
	}
}

func TestResponseBodyShape(t *testing.T) {
	result := domain.SyncRunResult{Status: "ok", Results: []domain.SyncRuleResult{{RuleKey: "rule", Status: "ok"}}}
	body, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	if !strings.Contains(string(body), `"ruleKey":"rule"`) {
		t.Fatalf("unexpected json: %s", body)
	}
}

func TestServiceWholeFlowHandlesNestedSubtransactions(t *testing.T) {
	now := time.Now().UTC().Format("2006-01-02")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/budgets/source-budget/categories"):
			_, _ = w.Write([]byte(`{"data":[{"id":"source-category","name":"Source"}]}`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/budgets/source-budget/accounts"):
			_, _ = w.Write([]byte(`{"data":[{"id":"source-account","name":"Source","closed":false}]}`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/budgets/target-budget/accounts"):
			_, _ = w.Write([]byte(`{"data":[{"id":"target-account","name":"Target","closed":false}]}`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/budgets/source-budget/payees"):
			_, _ = w.Write([]byte(`{"data":[{"id":"source-payee","name":"Coffee Shop"}]}`))
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/budgets/source-budget/accounts/source-account/transactions"):
			_, _ = w.Write([]byte(`{"data":[{"id":"parent","account":"source-account","category":"other","date":"` + now + `","amount":100,"notes":"parent-notes","subtransactions":[{"id":"child","account":"source-account","category":"source-category","date":"` + now + `","amount":40,"notes":"child-notes","payee":"source-payee"}]}]}`))
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/budgets/target-budget/accounts/target-account/transactions"):
			_, _ = w.Write([]byte(`{"data":[]}`))
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/budgets/target-budget/accounts/target-account/transactions"):
			var request map[string]map[string]any
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Fatalf("decode create request: %v", err)
			}
			if request["transaction"]["notes"] != "parent-notes" {
				t.Fatalf("expected inherited parent notes, got %+v", request)
			}
			if request["transaction"]["payee_name"] != "Coffee Shop" {
				t.Fatalf("expected resolved payee_name, got %+v", request)
			}
			if _, exists := request["transaction"]["payee"]; exists {
				t.Fatalf("expected create payload to omit payee id, got %+v", request)
			}
			_, _ = w.Write([]byte(`{"message":"ok"}`))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	repo := actualhttp.New(server.URL, "key", time.Second)
	service := NewService(repo, Config{LookbackDays: 30, Rules: []RuleConfig{{SourceBudgetSyncID: "source-budget", SourceCategoryID: "source-category", TargetBudgetSyncID: "target-budget", TargetAccountID: "target-account"}}, Log: zerolog.Nop()})
	result, err := service.SyncAll(context.Background())
	if err != nil {
		t.Fatalf("expected success, got %v with result %+v", err, result)
	}
	if result.Status != "ok" || result.Created != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
}
