package app

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"actual-sync/config"
	controller "actual-sync/internal/controller/http"
	"actual-sync/internal/controller/http/v1/response"
	"actual-sync/internal/repo/actualhttp"
	"actual-sync/internal/usecase"
	syncusecase "actual-sync/internal/usecase/sync"
	"actual-sync/pkg/httpserver"
	"actual-sync/pkg/logger"
)

func Run(cfg *config.Config) error {
	log := logger.New(cfg.Log.Level).Logger()
	repository := actualhttp.New(cfg.Actual.BaseURL, cfg.Actual.APIKey, cfg.Actual.Timeout)
	rules := make([]syncusecase.RuleConfig, 0, len(cfg.Sync.Rules))
	for _, rule := range cfg.Sync.Rules {
		rules = append(rules, syncusecase.RuleConfig{
			Name:                 "",
			SourceBudgetSyncID:   rule.SourceBudgetSyncID,
			SourceBudgetPassword: rule.SourceBudgetPassword,
			SourceCategoryID:     rule.SourceCategoryID,
			TargetBudgetSyncID:   rule.TargetBudgetSyncID,
			TargetBudgetPassword: rule.TargetBudgetPassword,
			TargetAccountID:      rule.TargetAccountID,
		})
	}
	useCases := usecase.UseCases{
		Sync: syncusecase.NewService(repository, syncusecase.Config{
			LookbackDays: cfg.Sync.LookbackDays,
			Rules:        rules,
			Log:          log,
		}),
	}
	server := httpserver.New(
		httpserver.Port(cfg.HTTP.Port),
		httpserver.ReadTimeout(cfg.HTTP.ReadTimeout),
		httpserver.WriteTimeout(cfg.HTTP.WriteTimeout),
		httpserver.ShutdownTimeout(cfg.HTTP.ShutdownTimeout),
		httpserver.ErrorHandler(response.ErrorHandler),
	)
	controller.NewRouter(server.App, useCases, log)
	server.Start()

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM)

	select {
	case sig := <-interrupt:
		log.Info().Str("signal", sig.String()).Msg("shutdown signal received")
	case err := <-server.Notify():
		if err != nil {
			return fmt.Errorf("server listen: %w", err)
		}
	}

	if err := server.Shutdown(); err != nil {
		return fmt.Errorf("server shutdown: %w", err)
	}
	return nil
}
