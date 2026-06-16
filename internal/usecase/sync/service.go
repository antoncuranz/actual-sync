package sync

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"actual-sync/internal/domain"
	"actual-sync/internal/repo"

	"github.com/rs/zerolog"
)

type RuleConfig domain.SyncRule

type Config struct {
	LookbackDays int
	Rules        []RuleConfig
	Log          zerolog.Logger
}

type Service struct {
	repo         repo.ActualRepository
	lookbackDays int
	rules        []domain.SyncRule
	log          zerolog.Logger
}

type preparedRule struct {
	rule    domain.SyncRule
	source  []domain.Transaction
	target  []domain.Transaction
	desired []domain.Transaction
	result  domain.SyncRuleResult
}

func NewService(repository repo.ActualRepository, cfg Config) *Service {
	rules := make([]domain.SyncRule, 0, len(cfg.Rules))
	for _, rule := range cfg.Rules {
		rules = append(rules, domain.SyncRule(rule))
	}
	return &Service{repo: repository, lookbackDays: cfg.LookbackDays, rules: rules, log: cfg.Log}
}

func (s *Service) SyncAll(ctx context.Context) (domain.SyncRunResult, error) {
	result := domain.SyncRunResult{Status: "ok", RuleCount: len(s.rules), Results: make([]domain.SyncRuleResult, 0, len(s.rules))}
	if err := s.validateRules(); err != nil {
		result.Status = "failed"
		result.FailedRules = len(s.rules)
		return result, err
	}

	windowStart, windowEnd := syncWindow(s.lookbackDays)
	prepared := make([]preparedRule, 0, len(s.rules))
	seenTransactionIDs := map[string]string{}

	for _, rule := range s.rules {
		s.log.Info().Str("rule", rule.Key()).Msg("sync rule started")
		item, err := s.prepareRuleSync(ctx, rule, windowStart, windowEnd, seenTransactionIDs)
		if err != nil {
			return s.failRun(result, item.result, err)
		}
		prepared = append(prepared, item)
	}

	for _, item := range prepared {
		updatedResult, err := s.applyRuleDiff(ctx, item)
		if err != nil {
			return s.failRun(result, updatedResult, err)
		}
		result.Created += updatedResult.Created
		result.Updated += updatedResult.Updated
		result.Deleted += updatedResult.Deleted
		result.Results = append(result.Results, updatedResult)
	}

	return result, nil
}

func (s *Service) prepareRuleSync(ctx context.Context, rule domain.SyncRule, windowStart, windowEnd string, seenTransactionIDs map[string]string) (preparedRule, error) {
	item := preparedRule{rule: rule, result: domain.SyncRuleResult{RuleKey: rule.Key(), Status: "ok"}}
	sourceBudget := domain.Budget{SyncID: rule.SourceBudgetSyncID, Password: rule.SourceBudgetPassword}
	targetBudget := domain.Budget{SyncID: rule.TargetBudgetSyncID, Password: rule.TargetBudgetPassword}

	if err := s.ensureCategoryExists(ctx, sourceBudget, rule.SourceCategoryID); err != nil {
		item.result = failedRuleResult(item.result, err)
		return item, err
	}
	if err := s.ensureAccountExists(ctx, targetBudget, rule.TargetAccountID); err != nil {
		item.result = failedRuleResult(item.result, err)
		return item, err
	}

	sourceTransactions, err := s.listBudgetTransactions(ctx, sourceBudget, windowStart, windowEnd)
	if err != nil {
		item.result = failedRuleResult(item.result, err)
		return item, err
	}
	item.source = s.filterSourceTransactions(sourceTransactions, rule.SourceCategoryID, windowStart)
	sourcePayees, err := s.repo.ListPayees(ctx, sourceBudget)
	if err != nil {
		item.result = failedRuleResult(item.result, err)
		return item, err
	}
	item.desired, err = s.buildDesiredTransactions(item.source, rule.TargetAccountID, rule.Key(), payeeNamesByID(sourcePayees), seenTransactionIDs)
	if err != nil {
		item.result = failedRuleResult(item.result, err)
		return item, err
	}

	item.target, err = s.repo.ListTransactions(ctx, targetBudget, rule.TargetAccountID, windowStart, windowEnd)
	if err != nil {
		item.result = failedRuleResult(item.result, err)
		return item, err
	}
	item.result.SourceCount = len(item.source)
	item.result.TargetCount = len(item.target)
	return item, nil
}

func (s *Service) buildDesiredTransactions(source []domain.Transaction, targetAccountID, ruleKey string, payeeNames map[string]string, seenTransactionIDs map[string]string) ([]domain.Transaction, error) {
	desired := make([]domain.Transaction, 0, len(source))
	for _, transaction := range source {
		if owner, exists := seenTransactionIDs[transaction.ID]; exists {
			return nil, fmt.Errorf("source transaction id collision for %s between %s and %s", transaction.ID, owner, ruleKey)
		}
		seenTransactionIDs[transaction.ID] = ruleKey
		desired = append(desired, transformTransaction(transaction, targetAccountID, payeeNames[transaction.PayeeID]))
	}
	return desired, nil
}

func (s *Service) applyRuleDiff(ctx context.Context, item preparedRule) (domain.SyncRuleResult, error) {
	targetBudget := domain.Budget{SyncID: item.rule.TargetBudgetSyncID, Password: item.rule.TargetBudgetPassword}
	diff := diffTransactions(item.desired, item.target)

	for _, transaction := range diff.ToCreate {
		if err := s.repo.CreateTransaction(ctx, targetBudget, item.rule.TargetAccountID, transaction); err != nil {
			return failedRuleResult(item.result, err), err
		}
	}
	for _, transaction := range diff.ToUpdate {
		if err := s.repo.UpdateTransaction(ctx, targetBudget, transaction.ID, transaction); err != nil {
			return failedRuleResult(item.result, err), err
		}
	}
	for _, transaction := range diff.ToDelete {
		if err := s.repo.DeleteTransaction(ctx, targetBudget, transaction.ID); err != nil {
			return failedRuleResult(item.result, err), err
		}
	}

	item.result.Created = len(diff.ToCreate)
	item.result.Updated = len(diff.ToUpdate)
	item.result.Deleted = len(diff.ToDelete)
	return item.result, nil
}

func (s *Service) failRun(result domain.SyncRunResult, ruleResult domain.SyncRuleResult, err error) (domain.SyncRunResult, error) {
	result.Status = "failed"
	result.FailedRules++
	result.Results = append(result.Results, ruleResult)
	return result, err
}

func failedRuleResult(ruleResult domain.SyncRuleResult, err error) domain.SyncRuleResult {
	ruleResult.Status = "failed"
	ruleResult.Error = err.Error()
	return ruleResult
}

func (s *Service) validateRules() error {
	seen := map[string]struct{}{}
	for _, rule := range s.rules {
		if strings.TrimSpace(rule.SourceBudgetSyncID) == "" || strings.TrimSpace(rule.SourceCategoryID) == "" || strings.TrimSpace(rule.TargetBudgetSyncID) == "" || strings.TrimSpace(rule.TargetAccountID) == "" {
			return fmt.Errorf("sync rule contains empty required ids")
		}
		key := rule.Key()
		if _, exists := seen[key]; exists {
			return fmt.Errorf("duplicate sync rule: %s", key)
		}
		seen[key] = struct{}{}
	}
	return nil
}

func (s *Service) ensureCategoryExists(ctx context.Context, budget domain.Budget, categoryID string) error {
	categories, err := s.repo.ListCategories(ctx, budget)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(categories, func(category domain.Category) bool { return category.ID == categoryID }) {
		return fmt.Errorf("source category %s not found", categoryID)
	}
	return nil
}

func (s *Service) ensureAccountExists(ctx context.Context, budget domain.Budget, accountID string) error {
	accounts, err := s.repo.ListAccounts(ctx, budget)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(accounts, func(account domain.Account) bool { return account.ID == accountID }) {
		return fmt.Errorf("target account %s not found", accountID)
	}
	return nil
}

func (s *Service) listBudgetTransactions(ctx context.Context, budget domain.Budget, sinceDate, untilDate string) ([]domain.Transaction, error) {
	accounts, err := s.repo.ListAccounts(ctx, budget)
	if err != nil {
		return nil, err
	}
	transactions := make([]domain.Transaction, 0)
	for _, account := range accounts {
		accountTransactions, err := s.repo.ListTransactions(ctx, budget, account.ID, sinceDate, untilDate)
		if err != nil {
			return nil, err
		}
		transactions = append(transactions, accountTransactions...)
	}
	return transactions, nil
}

func (s *Service) filterSourceTransactions(transactions []domain.Transaction, categoryID, sinceDate string) []domain.Transaction {
	filtered := make([]domain.Transaction, 0, len(transactions))
	for _, transaction := range transactions {
		if transaction.StartingBalance {
			continue
		}
		if transaction.CategoryID != categoryID {
			continue
		}
		if transaction.Date < sinceDate {
			continue
		}
		filtered = append(filtered, transaction)
	}
	return filtered
}

func transformTransaction(source domain.Transaction, targetAccountID, payeeName string) domain.Transaction {
	return domain.Transaction{
		ID:            source.ID,
		AccountID:     targetAccountID,
		CategoryID:    "",
		Date:          source.Date,
		Amount:        source.Amount,
		PayeeName:     payeeName,
		ImportedPayee: source.ImportedPayee,
		Notes:         exportedNotesForTransaction(source),
		ImportedID:    source.ImportedID,
		TransferID:    source.TransferID,
		Cleared:       source.Cleared,
	}
}

func payeeNamesByID(payees []domain.Payee) map[string]string {
	lookup := make(map[string]string, len(payees))
	for _, payee := range payees {
		lookup[payee.ID] = payee.Name
	}
	return lookup
}

func exportedNotesForTransaction(transaction domain.Transaction) string {
	if transaction.Parent != nil {
		return transaction.Parent.Notes
	}
	return transaction.Notes
}

func syncWindow(lookbackDays int) (string, string) {
	now := time.Now().UTC()
	return now.AddDate(0, 0, -lookbackDays).Format("2006-01-02"), now.Format("2006-01-02")
}
