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
	windowStart := time.Now().UTC().AddDate(0, 0, -s.lookbackDays).Format("2006-01-02")
	windowEnd := time.Now().UTC().Format("2006-01-02")
	type preparedRule struct {
		rule    domain.SyncRule
		source  []domain.Transaction
		target  []domain.Transaction
		desired []domain.Transaction
		result  domain.SyncRuleResult
	}
	prepared := make([]preparedRule, 0, len(s.rules))
	seenTransactionIDs := map[string]string{}
	for _, rule := range s.rules {
		ruleResult := domain.SyncRuleResult{RuleKey: rule.Key(), Status: "ok"}
		s.log.Info().Str("rule", rule.Key()).Msg("sync rule started")
		sourceBudget := domain.Budget{SyncID: rule.SourceBudgetSyncID, Password: rule.SourceBudgetPassword}
		targetBudget := domain.Budget{SyncID: rule.TargetBudgetSyncID, Password: rule.TargetBudgetPassword}
		if err := s.ensureCategoryExists(ctx, sourceBudget, rule.SourceCategoryID); err != nil {
			ruleResult.Status = "failed"
			ruleResult.Error = err.Error()
			result.Status = "failed"
			result.FailedRules++
			result.Results = append(result.Results, ruleResult)
			return result, err
		}
		if err := s.ensureAccountExists(ctx, targetBudget, rule.TargetAccountID); err != nil {
			ruleResult.Status = "failed"
			ruleResult.Error = err.Error()
			result.Status = "failed"
			result.FailedRules++
			result.Results = append(result.Results, ruleResult)
			return result, err
		}
		sourceTransactions, err := s.listBudgetTransactions(ctx, sourceBudget, windowStart, windowEnd)
		if err != nil {
			ruleResult.Status = "failed"
			ruleResult.Error = err.Error()
			result.Status = "failed"
			result.FailedRules++
			result.Results = append(result.Results, ruleResult)
			return result, err
		}
		filteredSource := s.filterSourceTransactions(sourceTransactions, rule.SourceCategoryID, windowStart)
		desired := make([]domain.Transaction, 0, len(filteredSource))
		for _, transaction := range filteredSource {
			if owner, exists := seenTransactionIDs[transaction.ID]; exists {
				err = fmt.Errorf("source transaction id collision for %s between %s and %s", transaction.ID, owner, rule.Key())
				ruleResult.Status = "failed"
				ruleResult.Error = err.Error()
				result.Status = "failed"
				result.FailedRules++
				result.Results = append(result.Results, ruleResult)
				return result, err
			}
			seenTransactionIDs[transaction.ID] = rule.Key()
			desired = append(desired, transformTransaction(transaction, rule.TargetAccountID))
		}
		targetTransactions, err := s.repo.ListTransactions(ctx, targetBudget, rule.TargetAccountID, windowStart, windowEnd)
		if err != nil {
			ruleResult.Status = "failed"
			ruleResult.Error = err.Error()
			result.Status = "failed"
			result.FailedRules++
			result.Results = append(result.Results, ruleResult)
			return result, err
		}
		ruleResult.SourceCount = len(filteredSource)
		ruleResult.TargetCount = len(targetTransactions)
		prepared = append(prepared, preparedRule{rule: rule, source: filteredSource, target: targetTransactions, desired: desired, result: ruleResult})
	}
	for _, item := range prepared {
		targetBudget := domain.Budget{SyncID: item.rule.TargetBudgetSyncID, Password: item.rule.TargetBudgetPassword}
		diff := diffTransactions(item.desired, item.target)
		for _, transaction := range diff.ToCreate {
			if err := s.repo.CreateTransaction(ctx, targetBudget, item.rule.TargetAccountID, transaction); err != nil {
				item.result.Status = "failed"
				item.result.Error = err.Error()
				result.Status = "failed"
				result.FailedRules++
				result.Results = append(result.Results, item.result)
				return result, err
			}
		}
		for _, transaction := range diff.ToUpdate {
			if err := s.repo.UpdateTransaction(ctx, targetBudget, transaction.ID, transaction); err != nil {
				item.result.Status = "failed"
				item.result.Error = err.Error()
				result.Status = "failed"
				result.FailedRules++
				result.Results = append(result.Results, item.result)
				return result, err
			}
		}
		for _, transaction := range diff.ToDelete {
			if err := s.repo.DeleteTransaction(ctx, targetBudget, transaction.ID); err != nil {
				item.result.Status = "failed"
				item.result.Error = err.Error()
				result.Status = "failed"
				result.FailedRules++
				result.Results = append(result.Results, item.result)
				return result, err
			}
		}
		item.result.Created = len(diff.ToCreate)
		item.result.Updated = len(diff.ToUpdate)
		item.result.Deleted = len(diff.ToDelete)
		result.Created += item.result.Created
		result.Updated += item.result.Updated
		result.Deleted += item.result.Deleted
		result.Results = append(result.Results, item.result)
	}
	return result, nil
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

func transformTransaction(source domain.Transaction, targetAccountID string) domain.Transaction {
	return domain.Transaction{
		ID:            source.ID,
		AccountID:     targetAccountID,
		CategoryID:    "",
		Date:          source.Date,
		Amount:        source.Amount,
		PayeeID:       source.PayeeID,
		ImportedPayee: source.ImportedPayee,
		Notes:         source.Notes,
		ImportedID:    source.ImportedID,
		TransferID:    source.TransferID,
		Cleared:       source.Cleared,
	}
}
