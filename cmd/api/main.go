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

	// Zonas horarias dentro del binario: la imagen del contenedor puede no traerlas.
	_ "time/tzdata"

	"github.com/misgastos/backend/internal/adapters/httpapi"
	"github.com/misgastos/backend/internal/adapters/postgres"
	"github.com/misgastos/backend/internal/adapters/security"
	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
	"github.com/misgastos/backend/internal/core/services"
)

type config struct {
	Port        string
	DatabaseURL string
	JWTSecret   string
	TokenTTL    time.Duration
	CORSOrigins []string
	Debug       bool
	// Zona horaria con la que el servidor decide qué día es hoy (tareas programadas).
	Location *time.Location
	// Cada cuánto se revisan los ingresos guardados que ya vencieron.
	ReservesInterval time.Duration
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
	loc, err := time.LoadLocation(env("APP_TIMEZONE", "America/Lima"))
	if err != nil {
		return config{}, errors.New("APP_TIMEZONE inválida (ej: America/Lima)")
	}
	interval, err := time.ParseDuration(env("RESERVES_INTERVAL", "15m"))
	if err != nil || interval <= 0 {
		return config{}, errors.New("RESERVES_INTERVAL inválido (ej: 15m)")
	}
	cfg := config{
		Port:        env("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   os.Getenv("JWT_SECRET"),
		TokenTTL:    ttl,
		CORSOrigins: strings.Split(env("CORS_ORIGINS", "*"), ","),
		Debug:       os.Getenv("DEBUG") == "true",
		Location:    loc, ReservesInterval: interval,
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
	defer func() {
		if err := store.Close(); err != nil {
			slog.Error("error cerrando la base de datos", "err", err)
		}
	}()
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
	accountService := services.NewAccountService(store, accounts, reports, schedule, expenseService)
	svc := httpapi.Services{
		Auth:       services.NewAuthService(store, users, people, categories, security.BcryptHasher{}, tokens),
		People:     services.NewPeopleService(people, expenses, reports),
		Categories: services.NewCategoryService(categories),
		Accounts:   accountService,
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

	// ─── Tareas programadas ────────────────────────────────────────────────
	// Corre en este mismo proceso y se detiene con ctx al apagar.
	go settleReservesLoop(ctx, accountService, cfg.Location, cfg.ReservesInterval)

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

// settleReservesLoop registra como gasto los ingresos guardados cuyo día ya
// llegó, para todos los usuarios: una vez al arrancar y luego cada interval.
// Así el gasto aparece aunque nadie abra la app (que también lo pide al
// abrirse). Procesa todo lo vencido hasta hoy, de modo que si la API estuvo
// caída se pone al día sola, y repetirlo no duplica nada.
func settleReservesLoop(ctx context.Context, accounts ports.AccountService, loc *time.Location, interval time.Duration) {
	settle := func() {
		today := time.Now().In(loc).Format(domain.DateLayout)
		n, err := accounts.SettleAllReserves(ctx, today)
		if err != nil {
			slog.Error("liquidar ingresos guardados", "err", err, "date", today)
		}
		if n > 0 {
			slog.Info("ingresos guardados registrados como gasto", "count", n, "date", today)
		}
	}
	settle()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			settle()
		}
	}
}
