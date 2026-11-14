// Package ports define los contratos entre el núcleo y el exterior.
// Puertos de salida (driven): lo que el núcleo necesita de la infraestructura.
package ports

import (
	"context"
	"time"

	"github.com/misgastos/backend/internal/core/domain"
)

// Todas las operaciones reciben el userID: cada usuario solo ve sus datos.
// Get/Delete devuelven domain.ErrNotFound si el registro no existe o es de otro usuario.

// TxManager ejecuta fn en una transacción. Los repositorios usados con el
// ctx que recibe fn participan en ella.
type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type UserRepository interface {
	// Create devuelve domain.ErrEmailTaken si el correo ya existe.
	Create(ctx context.Context, user *domain.User) error
	FindByEmail(ctx context.Context, email string) (*domain.User, error)
	FindByID(ctx context.Context, id int64) (*domain.User, error)
}

type PersonRepository interface {
	List(ctx context.Context, userID int64) ([]domain.Person, error)
	Get(ctx context.Context, userID, id int64) (*domain.Person, error)
	GetMe(ctx context.Context, userID int64) (*domain.Person, error)
	// Save crea si ID == 0, si no actualiza.
	Save(ctx context.Context, p *domain.Person) error
	Delete(ctx context.Context, userID, id int64) error
}

type CategoryRepository interface {
	List(ctx context.Context, userID int64) ([]domain.Category, error)
	Get(ctx context.Context, userID, id int64) (*domain.Category, error)
	Save(ctx context.Context, c *domain.Category) error
	Delete(ctx context.Context, userID, id int64) error
}

type AccountRepository interface {
	List(ctx context.Context, userID int64) ([]domain.Account, error)
	Get(ctx context.Context, userID, id int64) (*domain.Account, error)
	Save(ctx context.Context, a *domain.Account) error
	// Delete elimina la cuenta y sus ingresos; sus gastos quedan sin cuenta.
	Delete(ctx context.Context, userID, id int64) error

	// UsersWithDueReserves devuelve los usuarios con ingresos guardados
	// pendientes que vencen hasta date (inclusive).
	UsersWithDueReserves(ctx context.Context, date string) ([]int64, error)
	// HasMovements indica si la cuenta tiene gastos, ingresos o pagos.
	HasMovements(ctx context.Context, userID, id int64) (bool, error)

	GetDeposit(ctx context.Context, userID, id int64) (*domain.AccountDeposit, error)
	// SaveDeposit crea si ID == 0, si no actualiza.
	SaveDeposit(ctx context.Context, d *domain.AccountDeposit) error
	DeleteDeposit(ctx context.Context, userID, id int64) error
	// FindDeposits devuelve ingresos y pagos, del más nuevo al más antiguo.
	FindDeposits(ctx context.Context, userID int64, filter DepositFilter) ([]domain.AccountDeposit, error)
}

type DepositFilter struct {
	// Cuenta que recibió el dinero.
	AccountID *int64
	// Cuenta de la que salió un pago de tarjeta.
	FromAccountID *int64
	// Vacío = todos.
	Kind domain.DepositKind
	// Rango de fechas inclusivo (YYYY-MM-DD); vacío = sin límite.
	From, To string
	// Solo ingresos guardados pendientes que vencen hasta esta fecha (inclusive).
	ReserveDueBy string
}

type ExpenseRepository interface {
	// Get incluye los repartos.
	Get(ctx context.Context, userID, id int64) (*domain.Expense, error)
	// Save guarda el gasto y reemplaza sus repartos por e.Splits.
	Save(ctx context.Context, e *domain.Expense) error
	Delete(ctx context.Context, userID, id int64) error
	// Find devuelve gastos con sus repartos, del más nuevo al más antiguo.
	Find(ctx context.Context, userID int64, filter ExpenseFilter) ([]domain.Expense, error)

	SetSplitPaid(ctx context.Context, userID, splitID int64, paid bool, paidAt *string) error
	MarkAllSplitsPaid(ctx context.Context, userID, personID int64, paidAt string) error
}

type ExpenseFilter struct {
	// Rango de fechas inclusivo (YYYY-MM-DD); vacío = sin límite.
	From, To      string
	AccountID     *int64
	OnlyRecurring bool
	OnlyScheduled bool
}

type DebtRepository interface {
	Get(ctx context.Context, userID, id int64) (*domain.Debt, error)
	Save(ctx context.Context, d *domain.Debt) error
	Delete(ctx context.Context, userID, id int64) error

	ListPayments(ctx context.Context, userID, debtID int64) ([]domain.DebtPayment, error)
	AddPayment(ctx context.Context, p *domain.DebtPayment) error
	DeletePayment(ctx context.Context, userID, id int64) error
}

type ScheduleRepository interface {
	List(ctx context.Context, userID int64) ([]domain.ScheduledPayment, error)
	Get(ctx context.Context, userID, id int64) (*domain.ScheduledPayment, error)
	Save(ctx context.Context, s *domain.ScheduledPayment) error
	// Delete elimina el pago; los gastos ya registrados se conservan sin enlace.
	Delete(ctx context.Context, userID, id int64) error
}

// ReportRepository son consultas de solo lectura con agregados (saldos, totales).
type ReportRepository interface {
	AccountSummaries(ctx context.Context, userID int64, monthFrom, monthTo string, accountID *int64) ([]domain.AccountSummary, error)
	MonthlyTotals(ctx context.Context, userID int64, from, to string, currency domain.Currency) ([]domain.MonthTotal, error)
	CategoryBreakdown(ctx context.Context, userID int64, from, to string, currency domain.Currency) ([]domain.CategoryTotal, error)
	PeopleMonthSummary(ctx context.Context, userID int64, from, to string, currency domain.Currency) ([]domain.PersonMonthSummary, error)
	// PendingSplitsByPerson: partes no pagadas por persona y moneda.
	PendingSplitsByPerson(ctx context.Context, userID int64) (map[int64]map[domain.Currency]int64, error)
	// DebtRemainingByPerson: saldo pendiente de deudas por persona y dirección.
	DebtRemainingByPerson(ctx context.Context, userID int64) (map[int64]map[domain.DebtDirection]int64, error)
	PersonSplits(ctx context.Context, userID, personID int64) ([]domain.PersonSplitRow, error)
	// Debts con lo abonado. personID nil = todas.
	Debts(ctx context.Context, userID int64, personID *int64) ([]domain.DebtWithPerson, error)
}

type BackupRepository interface {
	// DeleteAllData borra todos los datos del usuario (no la cuenta de usuario).
	DeleteAllData(ctx context.Context, userID int64) error
	Export(ctx context.Context, userID int64) (*domain.Backup, error)
}

type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) bool
}

type TokenIssuer interface {
	Issue(userID int64) (token string, expiresAt time.Time, err error)
	// Verify devuelve el userID del token o domain.ErrUnauthorized.
	Verify(token string) (int64, error)
}
