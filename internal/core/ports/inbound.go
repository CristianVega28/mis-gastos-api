package ports

import (
	"context"
	"time"

	"github.com/misgastos/backend/internal/core/domain"
)

// Puertos de entrada (driving): los casos de uso que ofrece el núcleo.
// Los adaptadores de entrada (HTTP) solo conocen estas interfaces.

type AuthResult struct {
	Token     string      `json:"token"`
	ExpiresAt time.Time   `json:"expiresAt"`
	User      domain.User `json:"user"`
}

type AuthService interface {
	Register(ctx context.Context, email, password, name string) (*AuthResult, error)
	Login(ctx context.Context, email, password string) (*AuthResult, error)
	Me(ctx context.Context, userID int64) (*domain.User, error)
	// Authenticate valida el token y devuelve el userID.
	Authenticate(token string) (int64, error)
}

type PersonInput struct {
	Name  string
	Color string
	Phone *string
}

type PeopleService interface {
	List(ctx context.Context, userID int64) ([]domain.Person, error)
	Balances(ctx context.Context, userID int64) ([]domain.PersonBalance, error)
	Detail(ctx context.Context, userID, id int64) (*domain.PersonDetail, error)
	Save(ctx context.Context, userID int64, id *int64, in PersonInput) (int64, error)
	Delete(ctx context.Context, userID, id int64) error
	SetSplitPaid(ctx context.Context, userID, splitID int64, paid bool, date string) error
	MarkAllSplitsPaid(ctx context.Context, userID, personID int64, date string) error
}

type CategoryInput struct {
	Name  string
	Icon  string
	Color string
}

type CategoryService interface {
	List(ctx context.Context, userID int64) ([]domain.Category, error)
	Save(ctx context.Context, userID int64, id *int64, in CategoryInput) (int64, error)
	Delete(ctx context.Context, userID, id int64) error
}

type AccountInput struct {
	Name                string
	Type                domain.AccountType
	Color               string
	InitialBalanceCents int64
}

type DepositInput struct {
	AmountCents int64
	Date        string
	Note        *string
}

type AccountService interface {
	Summaries(ctx context.Context, userID int64, month string) ([]domain.AccountSummary, error)
	Detail(ctx context.Context, userID, id int64, month string) (*domain.AccountDetail, error)
	Save(ctx context.Context, userID int64, id *int64, in AccountInput) (int64, error)
	Delete(ctx context.Context, userID, id int64) error
	AddDeposit(ctx context.Context, userID, accountID int64, in DepositInput) (int64, error)
	DeleteDeposit(ctx context.Context, userID, id int64) error
}

type SplitInput struct {
	PersonID    int64
	AmountCents int64
}

type ExpenseInput struct {
	Title       string
	AmountCents int64
	Date        string
	CategoryID  *int64
	AccountID   *int64
	Note        *string
	IsRecurring bool
	Splits      []SplitInput
}

type ExpenseService interface {
	Month(ctx context.Context, userID int64, month string) ([]domain.ExpenseView, error)
	Get(ctx context.Context, userID, id int64) (*domain.ExpenseView, error)
	Save(ctx context.Context, userID int64, id *int64, in ExpenseInput) (int64, error)
	Delete(ctx context.Context, userID, id int64) error
	// CopyRecurring copia los gastos recurrentes de un mes a otro, omitiendo
	// los que ya existen (mismo título). Devuelve cuántos creó.
	CopyRecurring(ctx context.Context, userID int64, fromMonth, toMonth string) (int, error)
}

type DebtInput struct {
	PersonID    int64
	Direction   domain.DebtDirection
	Description string
	AmountCents int64
	Date        string
	DueDate     *string
}

type DebtService interface {
	List(ctx context.Context, userID int64) ([]domain.DebtWithPerson, error)
	Detail(ctx context.Context, userID, id int64) (*domain.DebtDetail, error)
	Save(ctx context.Context, userID int64, id *int64, in DebtInput) (int64, error)
	Delete(ctx context.Context, userID, id int64) error
	AddPayment(ctx context.Context, userID, debtID int64, in DepositInput) (int64, error)
	DeletePayment(ctx context.Context, userID, id int64) error
	// Settle registra un abono por el saldo restante.
	Settle(ctx context.Context, userID, debtID int64, date string) error
}

type ScheduledPaymentInput struct {
	Title       string
	AmountCents int64
	DayOfMonth  int
	CategoryID  *int64
	AccountID   *int64
	Note        *string
}

type ScheduleService interface {
	List(ctx context.Context, userID int64) ([]domain.ScheduledPayment, error)
	Month(ctx context.Context, userID int64, month string) ([]domain.ScheduleItem, error)
	Save(ctx context.Context, userID int64, id *int64, in ScheduledPaymentInput) (int64, error)
	Delete(ctx context.Context, userID, id int64) error
	// MarkPaid registra el pago como un gasto (100 % "Yo") con la fecha dada.
	MarkPaid(ctx context.Context, userID, id int64, date string) (int64, error)
}

type StatsService interface {
	MonthlyTotals(ctx context.Context, userID int64, month string, count int) ([]domain.MonthTotal, error)
	Categories(ctx context.Context, userID int64, month string) ([]domain.CategoryTotal, error)
	People(ctx context.Context, userID int64, month string) ([]domain.PersonMonthSummary, error)
}

type BackupService interface {
	Export(ctx context.Context, userID int64) (*domain.Backup, error)
	// Import reemplaza TODOS los datos del usuario por los del respaldo.
	Import(ctx context.Context, userID int64, b *domain.Backup) error
}
