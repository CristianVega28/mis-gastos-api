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
	Name  string
	Type  domain.AccountType
	Color string
	// Vacía al editar = se conserva la de la cuenta. Las tarjetas siempre guardan PEN.
	Currency            domain.Currency
	InitialBalanceCents int64
	// Solo tarjetas de crédito.
	InitialBalanceUsdCents int64
}

type IncomeInput struct {
	AccountID   int64
	Title       string
	Source      string
	AmountCents int64
	// Solo se usa si la cuenta es una tarjeta de crédito: qué deuda baja.
	Currency domain.Currency
	Date     string
	Note     *string
	// Guardar para un pago (solo cuentas de ahorro): el día ReserveDueDate se
	// registra solo como gasto desde la cuenta.
	Reserve                   bool
	ReserveDueDate            *string
	ReserveCategoryID         *int64
	ReserveScheduledPaymentID *int64
}

type CardPaymentInput struct {
	AmountCents int64
	// Qué deuda de la tarjeta se salda.
	Currency domain.Currency
	Date     string
	Note     *string
	// Cuenta de la que sale el dinero (opcional).
	FromAccountID *int64
	// Cuánto baja la cuenta origen, en su moneda. Obligatorio solo si su
	// moneda es distinta a la de la deuda.
	FromAmountCents *int64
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

	// Incomes son los ingresos del mes, del más nuevo al más antiguo.
	Incomes(ctx context.Context, userID int64, month string) ([]domain.DepositView, error)
	GetIncome(ctx context.Context, userID, id int64) (*domain.DepositView, error)
	SaveIncome(ctx context.Context, userID int64, id *int64, in IncomeInput) (int64, error)
	// SettleReserves registra como gasto los ingresos guardados cuya fecha ya
	// llegó (hasta date inclusive). Devuelve cuántos liquidó; repetirlo no duplica.
	SettleReserves(ctx context.Context, userID int64, date string) (int, error)
	// SettleAllReserves hace lo mismo para todos los usuarios (tarea programada
	// del servidor). Si falla un usuario sigue con los demás y devuelve el error.
	SettleAllReserves(ctx context.Context, date string) (int, error)
	// PayCard registra un pago a la tarjeta y, si se indica, lo descuenta de la cuenta origen.
	PayCard(ctx context.Context, userID, cardID int64, in CardPaymentInput) (int64, error)
	// AddDeposit es la entrada antigua: un ingreso, o un pago en soles si la cuenta es tarjeta.
	AddDeposit(ctx context.Context, userID, accountID int64, in DepositInput) (int64, error)
	// DeleteDeposit elimina un ingreso o un pago de tarjeta.
	DeleteDeposit(ctx context.Context, userID, id int64) error
}

type SplitInput struct {
	PersonID    int64
	AmountCents int64
}

type ExpenseInput struct {
	Title       string
	AmountCents int64
	// Solo se usa sin cuenta o con tarjeta de crédito; si no, manda la moneda de la cuenta.
	Currency    domain.Currency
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
	// Los totales nunca mezclan monedas: currency vacía = soles.
	MonthlyTotals(ctx context.Context, userID int64, month string, count int, currency domain.Currency) ([]domain.MonthTotal, error)
	Categories(ctx context.Context, userID int64, month string, currency domain.Currency) ([]domain.CategoryTotal, error)
	People(ctx context.Context, userID int64, month string, currency domain.Currency) ([]domain.PersonMonthSummary, error)
}

type BackupService interface {
	Export(ctx context.Context, userID int64) (*domain.Backup, error)
	// Import reemplaza TODOS los datos del usuario por los del respaldo.
	Import(ctx context.Context, userID int64, b *domain.Backup) error
}
