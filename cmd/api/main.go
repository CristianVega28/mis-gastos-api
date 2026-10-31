// Composition root: crea los adaptadores, los inyecta en los servicios y levanta el servidor.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"github.com/misgastos/backend/internal/adapters/httpapi"
	"github.com/misgastos/backend/internal/adapters/postgres"
	"github.com/misgastos/backend/internal/adapters/security"
	"github.com/misgastos/backend/internal/core/services"
)

type config struct {
	Port        string
	DatabaseURL string
	JWTSecret   string
	TokenTTL    time.Duration
	CORSOrigins []string
	Debug       bool
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func loadConfig() (config, error) {
	// En desarrollo lee backend/.env. Las variables ya definidas (Docker) tienen prioridad.
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return config{}, fmt.Errorf("leer .env: %w", err)
	}
	ttl, err := time.ParseDuration(env("TOKEN_TTL", "720h"))
	if err != nil {
		return config{}, errors.New("TOKEN_TTL inválido (ej: 720h)")
	}
	cfg := config{
		Port:        env("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   os.Getenv("JWT_SECRET"),
		TokenTTL:    ttl,
		CORSOrigins: strings.Split(env("CORS_ORIGINS", "*"), ","),
		Debug:       os.Getenv("DEBUG") == "true",
	}
	if cfg.DatabaseURL == "" {
		return cfg, errors.New("falta DATABASE_URL (copia backend/.env.example a backend/.env)")
	}
	return cfg, nil
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("no se pudo iniciar", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	// ─── Adaptadores de salida ─────────────────────────────────────────────
	store, err := postgres.Open(cfg.DatabaseURL, cfg.Debug)
	if err != nil {
		return err
	}
	defer store.Close()
	if err := store.Migrate(); err != nil {
		return err
	}
	tokens, err := security.NewJWTIssuer(cfg.JWTSecret, cfg.TokenTTL)
	if err != nil {
		return err
	}

	var (
		users      = postgres.UserRepo{Store: store}
		people     = postgres.PersonRepo{Store: store}
		categories = postgres.CategoryRepo{Store: store}
		accounts   = postgres.AccountRepo{Store: store}
		expenses   = postgres.ExpenseRepo{Store: store}
		debts      = postgres.DebtRepo{Store: store}
		schedule   = postgres.ScheduleRepo{Store: store}
		reports    = postgres.ReportRepo{Store: store}
		backups    = postgres.BackupRepo{Store: store}
	)

	// ─── Núcleo ────────────────────────────────────────────────────────────
	expenseService := services.NewExpenseService(store, expenses, people, categories, accounts)
	svc := httpapi.Services{
		Auth:       services.NewAuthService(store, users, people, categories, security.BcryptHasher{}, tokens),
		People:     services.NewPeopleService(people, expenses, reports),
		Categories: services.NewCategoryService(categories),
		Accounts:   services.NewAccountService(accounts, expenses, reports, categories, people),
		Expenses:   expenseService,
		Debts:      services.NewDebtService(store, debts, people, reports),
		Schedule:   services.NewScheduleService(store, schedule, expenseService),
		Stats:      services.NewStatsService(reports),
		Backup:     services.NewBackupService(store, backups, people, categories, accounts, schedule, expenses, debts),
	}

	// ─── Adaptador de entrada ──────────────────────────────────────────────
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           httpapi.NewServer(svc, cfg.CORSOrigins, store.Ping, cfg.Debug).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() {
		slog.Info("API escuchando", "port", cfg.Port)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		slog.Info("apagando…")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}
