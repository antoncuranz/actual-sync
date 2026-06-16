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
	source := domain.Transaction{ID: "tx1", AccountID: "source", CategoryID: "cat", Date: "2026-06-01", Amount: 25, ImportedPayee: "Coffee", Cleared: true}
	result := transformTransaction(source, "target")
	if result.CategoryID != "" {
		t.Fatalf("expected empty category, got %q", result.CategoryID)
	}
	if result.AccountID != "target" {
		t.Fatalf("expected target account, got %q", result.AccountID)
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

func TestPatchInsteadOfDeleteCreate(t *testing.T) {
	desired := []domain.Transaction{{ID: "same", AccountID: "target", Date: "2026-06-01", Amount: 99}}
	actual := []domain.Transaction{{ID: "same", AccountID: "target", Date: "2026-06-01", Amount: 10}}
	result := diffTransactions(desired, actual)
	if len(result.ToUpdate) != 1 || len(result.ToCreate) != 0 || len(result.ToDelete) != 0 {
		t.Fatalf("unexpected diff: %+v", result)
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
	if result.FailedRules != 1 {
		t.Fatalf("expected one failed rule, got %+v", result)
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
