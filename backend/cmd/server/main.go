// Command server is the single csmoments.org backend binary. Its role
// (HTTP API, background worker, or both) is selected via SERVER_ROLE.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"csmoments.org/backend/internal/api"
	"csmoments.org/backend/internal/config"
	"csmoments.org/backend/internal/db"
	"csmoments.org/backend/internal/processing"
	"csmoments.org/backend/internal/storage"
)

const shutdownTimeout = 10 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	if err := db.Migrate(cfg.DatabaseURL); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	runsAPI := cfg.ServerRole == config.RoleAPI || cfg.ServerRole == config.RoleAll
	runsWorker := cfg.ServerRole == config.RoleWorker || cfg.ServerRole == config.RoleAll

	// Both roles need storage: the API presigns downloads/logs, the worker
	// uploads compressed demos/logs.
	store, err := storage.NewS3Storage(ctx, cfg)
	if err != nil {
		log.Fatalf("configuring storage: %v", err)
	}

	var wg sync.WaitGroup
	var httpServer *http.Server

	if runsAPI {
		srv := api.NewServer(pool, cfg, store)
		httpServer = &http.Server{Addr: cfg.HTTPAddr, Handler: srv.Router()}
		wg.Add(1)
		go func() {
			defer wg.Done()
			log.Printf("api listening on %s (role=%s)", cfg.HTTPAddr, cfg.ServerRole)
			if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Fatalf("http server: %v", err)
			}
		}()
	}

	if runsWorker {
		if err := os.MkdirAll(cfg.TempDir, 0o755); err != nil {
			log.Fatalf("preparing temp dir: %v", err)
		}
		if err := processing.RecoverStuck(ctx, pool, cfg.TempDir); err != nil {
			log.Fatalf("recovering stuck demos: %v", err)
		}

		worker := processing.NewWorker(pool, store, cfg)
		wg.Add(1)
		go func() {
			defer wg.Done()
			log.Printf("worker running (role=%s)", cfg.ServerRole)
			worker.Run(ctx)
		}()
	}

	<-ctx.Done()
	log.Println("shutting down")

	if httpServer != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}

	wg.Wait()
}
