package config

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	HTTP   HTTP
	Log    Log
	Actual Actual
	Sync   Sync
}

type HTTP struct {
	Port            string        `env:"HTTP_PORT" envDefault:"8080"`
	ShutdownTimeout time.Duration `env:"HTTP_SHUTDOWN_TIMEOUT" envDefault:"5s"`
	ReadTimeout     time.Duration `env:"HTTP_READ_TIMEOUT" envDefault:"10s"`
	WriteTimeout    time.Duration `env:"HTTP_WRITE_TIMEOUT" envDefault:"10s"`
}

type Log struct {
	Level string `env:"LOG_LEVEL" envDefault:"info"`
}

type Actual struct {
	BaseURL string        `env:"ACTUAL_BASE_URL"`
	APIKey  string        `env:"ACTUAL_API_KEY"`
	Timeout time.Duration `env:"ACTUAL_TIMEOUT" envDefault:"30s"`
}

type Sync struct {
	LookbackDays int        `env:"SYNC_LOOKBACK_DAYS" envDefault:"30"`
	RulesJSON    string     `env:"SYNC_RULES_JSON"`
	Rules        []SyncRule `env:"-"`
}

type SyncRule struct {
	SourceBudgetSyncID   string `json:"sourceBudgetSyncId"`
	SourceBudgetPassword string `json:"sourceBudgetPassword"`
	SourceCategoryID     string `json:"sourceCategoryId"`
	TargetBudgetSyncID   string `json:"targetBudgetSyncId"`
	TargetBudgetPassword string `json:"targetBudgetPassword"`
	TargetAccountID      string `json:"targetAccountId"`
}

func New() (*Config, error) {
	cfg := &Config{}
	if err := env.Parse(cfg); err != nil {
		return nil, fmt.Errorf("parse env: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) validate() error {
	if strings.TrimSpace(c.Actual.BaseURL) == "" {
		return fmt.Errorf("ACTUAL_BASE_URL is required")
	}
	if strings.TrimSpace(c.Actual.APIKey) == "" {
		return fmt.Errorf("ACTUAL_API_KEY is required")
	}
	if c.Sync.LookbackDays <= 0 {
		return fmt.Errorf("SYNC_LOOKBACK_DAYS must be greater than zero")
	}
	if strings.TrimSpace(c.Sync.RulesJSON) == "" {
		return fmt.Errorf("SYNC_RULES_JSON is required")
	}
	if err := json.Unmarshal([]byte(c.Sync.RulesJSON), &c.Sync.Rules); err != nil {
		return fmt.Errorf("parse SYNC_RULES_JSON: %w", err)
	}
	if len(c.Sync.Rules) == 0 {
		return fmt.Errorf("SYNC_RULES_JSON must contain at least one rule")
	}
	for i, rule := range c.Sync.Rules {
		prefix := fmt.Sprintf("SYNC_RULES_JSON[%d]", i)
		if strings.TrimSpace(rule.SourceBudgetSyncID) == "" {
			return fmt.Errorf("%s.sourceBudgetSyncId is required", prefix)
		}
		if strings.TrimSpace(rule.SourceCategoryID) == "" {
			return fmt.Errorf("%s.sourceCategoryId is required", prefix)
		}
		if strings.TrimSpace(rule.TargetBudgetSyncID) == "" {
			return fmt.Errorf("%s.targetBudgetSyncId is required", prefix)
		}
		if strings.TrimSpace(rule.TargetAccountID) == "" {
			return fmt.Errorf("%s.targetAccountId is required", prefix)
		}
	}
	return nil
}
