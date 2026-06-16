package main

import (
	"log"

	"actual-sync/config"
	"actual-sync/internal/app"
)

func main() {
	cfg, err := config.New()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	if err := app.Run(cfg); err != nil {
		log.Fatalf("application error: %v", err)
	}
}
