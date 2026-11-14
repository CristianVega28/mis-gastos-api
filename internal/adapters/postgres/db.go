// Package postgres implementa los puertos de persistencia con GORM.
// Los modelos de GORM viven solo aquí; el núcleo no los conoce.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
)

type Store struct {
	db *gorm.DB
}

var _ ports.TxManager = (*Store)(nil)

func Open(dsn string, debug bool) (*Store, error) {
	cfg := logger.Config{
		SlowThreshold:             200 * time.Millisecond,
		LogLevel:                  logger.Warn,
		IgnoreRecordNotFoundError: true,
		// Fuera de debug el log muestra el SQL sin valores: nunca correos ni hashes.
		ParameterizedQueries: true,
	}
	if debug {
		cfg.LogLevel, cfg.ParameterizedQueries, cfg.Colorful = logger.Info, false, true
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger:         logger.New(log.New(os.Stdout, "", log.LstdFlags), cfg),
		TranslateError: true,
	})
	if err != nil {
		return nil, fmt.Errorf("conectar a postgres: %w", err)
	}
	return &Store{db: db}, nil
}

// Migrate crea o actualiza las tablas con AutoMigrate.
func (s *Store) Migrate() error {
	if err := s.db.AutoMigrate(
		&User{}, &Person{}, &Category{}, &Account{}, &AccountDeposit{},
		&ScheduledPayment{}, &Expense{}, &ExpenseSplit{}, &Debt{}, &DebtPayment{},
	); err != nil {
		return fmt.Errorf("migrar: %w", err)
	}
	if err := s.backfillCurrencies(); err != nil {
		return fmt.Errorf("migrar monedas: %w", err)
	}
	// Un solo "Yo" por usuario.
	return s.db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_people_one_me ON people (user_id) WHERE is_me`).Error
}

// backfillCurrencies completa los datos anteriores a las monedas. Las filas
// pendientes se reconocen por su marca vacía (currency o kind = ”), así que
// repetirlo no cambia nada.
func (s *Store) backfillCurrencies() error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		// Los depósitos se clasifican antes de tocar las cuentas: los de una
		// tarjeta eran pagos; el resto, ingresos cuyo nombre era la nota.
		if err := tx.Exec(`
UPDATE account_deposits d
SET kind = CASE WHEN a.type = 'credit' THEN 'card_payment' ELSE 'income' END,
    title = CASE WHEN a.type = 'credit' THEN 'Pago de tarjeta'
                 ELSE COALESCE(NULLIF(btrim(d.note), ''), 'Depósito') END,
    note = CASE WHEN a.type = 'credit' AND btrim(COALESCE(d.note, '')) <> 'Pago de tarjeta' THEN d.note END
FROM accounts a
WHERE a.id = d.account_id AND d.kind = ''`).Error; err != nil {
			return err
		}
		// Todo lo anterior queda en soles. Las tarjetas guardaban el cupo
		// disponible; ahora guardan la deuda inicial, que parte en 0: la deuda
		// queda en consumos − pagos ya registrados.
		return tx.Exec(`
UPDATE accounts
SET currency = 'PEN',
    initial_balance_cents = CASE WHEN type = 'credit' THEN 0 ELSE initial_balance_cents END
WHERE currency = ''`).Error
	})
}

func (s *Store) Ping(ctx context.Context) error {
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

func (s *Store) Close() error {
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

type txKey struct{}

func (s *Store) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	// Si ya hay una transacción en curso, se suma a ella.
	if _, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
		return fn(ctx)
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(context.WithValue(ctx, txKey{}, tx))
	})
}

// conn devuelve la transacción del contexto o la conexión normal.
func (s *Store) conn(ctx context.Context) *gorm.DB {
	if tx, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
		return tx
	}
	return s.db.WithContext(ctx)
}

func notFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.ErrNotFound
	}
	return err
}

// deleted convierte "0 filas afectadas" en ErrNotFound.
func deleted(res *gorm.DB) error {
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}
