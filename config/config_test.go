package config

import "testing"

func TestValidateRejectsInvalidLookback(t *testing.T) {
	cfg := &Config{Actual: Actual{BaseURL: "http://example.com", APIKey: "key"}, Sync: Sync{LookbackDays: 0, RulesJSON: `[]`}}
	if err := cfg.validate(); err == nil {
		t.Fatal("expected invalid lookback to fail")
	}
}

func TestValidateRejectsMalformedRulesJSON(t *testing.T) {
	cfg := &Config{Actual: Actual{BaseURL: "http://example.com", APIKey: "key"}, Sync: Sync{LookbackDays: 30, RulesJSON: `{`}}
	if err := cfg.validate(); err == nil {
		t.Fatal("expected malformed rules json to fail")
	}
}

func TestValidateParsesRules(t *testing.T) {
	cfg := &Config{Actual: Actual{BaseURL: "http://example.com", APIKey: "key"}, Sync: Sync{LookbackDays: 30, RulesJSON: `[{"sourceBudgetSyncId":"source","sourceCategoryId":"category","targetBudgetSyncId":"target","targetAccountId":"account"},{"sourceBudgetSyncId":"source-2","sourceBudgetPassword":"secret","sourceCategoryId":"category-2","targetBudgetSyncId":"target","targetBudgetPassword":"secret","targetAccountId":"account"}]`}}
	if err := cfg.validate(); err != nil {
		t.Fatalf("expected valid config, got %v", err)
	}
	if len(cfg.Sync.Rules) != 2 {
		t.Fatalf("expected two rules, got %d", len(cfg.Sync.Rules))
	}
	if cfg.Sync.Rules[0].SourceBudgetPassword != "" || cfg.Sync.Rules[1].SourceBudgetPassword != "secret" {
		t.Fatalf("unexpected password parsing: %+v", cfg.Sync.Rules)
	}
}
