package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/signal"
	"path"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/web"
	"github.com/gin-gonic/gin"
)

// This bootstrap-only environment gate precedes setup and dependency injection.
// Suppressing individual workers after initialization is too late for a clone.
func parseMigrationStandby(raw string) (bool, error) {
	if strings.TrimSpace(raw) == "" {
		return false, nil
	}
	enabled, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return false, errors.New("RUNTIME_MIGRATION_STANDBY must be a boolean")
	}
	return enabled, nil
}

func migrationStandbyHandler(frontend http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		read := r.Method == http.MethodGet || r.Method == http.MethodHead
		if read && r.Header.Get("Upgrade") == "" {
			switch r.URL.Path {
			case "/health", "/healthz":
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "mode": "migration_standby",
					"version": Version, "commit": Commit, "business_ready": false, "workers_started": false})
				return
			case "/readyz":
				// Liveness must not be confused with permission to send business traffic.
			default:
				clean := path.Clean(r.URL.Path)
				static := clean == "/" || clean == "/login" || clean == "/index.html" ||
					clean == "/favicon.ico" || clean == "/logo.svg" || strings.HasPrefix(clean, "/assets/")
				if static && clean == r.URL.Path && frontend != nil {
					frontend.ServeHTTP(w, r)
					return
				}
			}
		}
		w.Header().Set("Retry-After", "60")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{"mode": "migration_standby", "business_ready": false,
			"error": map[string]string{"code": "migration_standby", "type": "api_error",
				"message": "Migration standby: waiting for explicit data-authority and traffic handoff."}})
	})
}

func runMigrationStandbyServer() error {
	static := gin.New()
	if web.HasEmbeddedFrontend() {
		static.Use(web.ServeEmbeddedFrontend())
	}
	srv := &http.Server{Addr: config.GetServerAddress(), Handler: migrationStandbyHandler(static),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 64 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	result := make(chan error, 1)
	go func() { result <- srv.ListenAndServe() }()
	select {
	case err := <-result:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("migration standby listener: %w", err)
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			_ = srv.Close()
			return err
		}
		return nil
	}
}
