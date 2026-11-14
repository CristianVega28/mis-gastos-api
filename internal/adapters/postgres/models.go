package postgres

import (
	"time"

	"github.com/misgastos/backend/internal/core/domain"
)

// Modelos de GORM. Los campos de asociación (User, Category…) existen solo para
// que AutoMigrate cree las claves foráneas; nunca se cargan ni se guardan.

type User struct {
	ID           int64  `gorm:"primaryKey"`
	Email        string `gorm:"not null;uniqueIndex"`
	Name         string `gorm:"not null;default:''"`
	PasswordHash string `gorm:"not null"`
	CreatedAt    time.Time
}

type Person struct {
	ID        int64  `gorm:"primaryKey"`
	UserID    int64  `gorm:"not null;index"`
	User      *User  `gorm:"constraint:OnDelete:CASCADE"`
	Name      string `gorm:"not null"`
	Color     string `gorm:"not null"`
	Phone     *string
	IsMe      bool `gorm:"not null;default:false"`
	CreatedAt time.Time
}

type Category struct {
	ID        int64  `gorm:"primaryKey"`
	UserID    int64  `gorm:"not null;index"`
	User      *User  `gorm:"constraint:OnDelete:CASCADE"`
	Name      string `gorm:"not null"`
	Icon      string `gorm:"not null"`
	Color     string `gorm:"not null"`
	CreatedAt time.Time
}

type Account struct {
	ID                  int64  `gorm:"primaryKey"`
	UserID              int64  `gorm:"not null;index"`
	User                *User  `gorm:"constraint:OnDelete:CASCADE"`
	Name                string `gorm:"not null"`
	Type                string `gorm:"not null;default:debit"`
	Color               string `gorm:"not null"`
	InitialBalanceCents int64  `gorm:"not null;default:0"`
	// Vacía solo en filas anteriores a las monedas: Migrate las completa.
	Currency               string `gorm:"not null;default:''"`
	InitialBalanceUsdCents int64  `gorm:"not null;default:0"`
	CreatedAt              time.Time
}

type AccountDeposit struct {
	ID          int64     `gorm:"primaryKey"`
	UserID      int64     `gorm:"not null;index"`
	User        *User     `gorm:"constraint:OnDelete:CASCADE"`
	AccountID   int64     `gorm:"not null;index"`
	Account     *Account  `gorm:"foreignKey:AccountID;constraint:OnDelete:CASCADE"`
	AmountCents int64     `gorm:"not null"`
	Date        time.Time `gorm:"type:date;not null"`
	Note        *string
	// Vacío solo en filas anteriores a los ingresos con tipo: Migrate las completa.
	Kind            string   `gorm:"not null;default:''"`
	Title           string   `gorm:"not null;default:''"`
	Source          string   `gorm:"not null;default:other"`
	Currency        string   `gorm:"not null;default:PEN"`
	FromAccountID   *int64   `gorm:"index"`
	FromAccount     *Account `gorm:"foreignKey:FromAccountID;constraint:OnDelete:SET NULL"`
	FromAmountCents *int64

	ReserveStatus             string            `gorm:"not null;default:'';index"`
	ReserveDueDate            *time.Time        `gorm:"type:date"`
	ReserveCategoryID         *int64            `gorm:"index"`
	ReserveCategory           *Category         `gorm:"foreignKey:ReserveCategoryID;constraint:OnDelete:SET NULL"`
	ReserveScheduledPaymentID *int64            `gorm:"index"`
	ReserveScheduledPayment   *ScheduledPayment `gorm:"foreignKey:ReserveScheduledPaymentID;constraint:OnDelete:SET NULL"`
	ReserveExpenseID          *int64            `gorm:"index"`
	ReserveExpense            *Expense          `gorm:"foreignKey:ReserveExpenseID;constraint:OnDelete:SET NULL"`
}

type ScheduledPayment struct {
	ID          int64     `gorm:"primaryKey"`
	UserID      int64     `gorm:"not null;index"`
	User        *User     `gorm:"constraint:OnDelete:CASCADE"`
	Title       string    `gorm:"not null"`
	AmountCents int64     `gorm:"not null"`
	DayOfMonth  int       `gorm:"not null"`
	CategoryID  *int64    `gorm:"index"`
	Category    *Category `gorm:"constraint:OnDelete:SET NULL"`
	AccountID   *int64    `gorm:"index"`
	Account     *Account  `gorm:"constraint:OnDelete:SET NULL"`
	Note        *string
	CreatedAt   time.Time
}

type Expense struct {
	ID                 int64     `gorm:"primaryKey"`
	UserID             int64     `gorm:"not null;index:idx_expenses_user_date,priority:1"`
	User               *User     `gorm:"constraint:OnDelete:CASCADE"`
	Title              string    `gorm:"not null"`
	AmountCents        int64     `gorm:"not null"`
	Date               time.Time `gorm:"type:date;not null;index:idx_expenses_user_date,priority:2"`
	CategoryID         *int64    `gorm:"index"`
	Category           *Category `gorm:"constraint:OnDelete:SET NULL"`
	AccountID          *int64    `gorm:"index"`
	Account            *Account  `gorm:"constraint:OnDelete:SET NULL"`
	Note               *string
	IsRecurring        bool              `gorm:"not null;default:false"`
	ScheduledPaymentID *int64            `gorm:"index"`
	ScheduledPayment   *ScheduledPayment `gorm:"constraint:OnDelete:SET NULL"`
	Currency           string            `gorm:"not null;default:PEN"`
	FromReserve        bool              `gorm:"not null;default:false"`
	CreatedAt          time.Time
}

type ExpenseSplit struct {
	ID          int64      `gorm:"primaryKey"`
	UserID      int64      `gorm:"not null;index"`
	User        *User      `gorm:"constraint:OnDelete:CASCADE"`
	ExpenseID   int64      `gorm:"not null;index"`
	Expense     *Expense   `gorm:"constraint:OnDelete:CASCADE"`
	PersonID    int64      `gorm:"not null;index"`
	Person      *Person    `gorm:"constraint:OnDelete:CASCADE"`
	AmountCents int64      `gorm:"not null"`
	Paid        bool       `gorm:"not null;default:false"`
	PaidAt      *time.Time `gorm:"type:date"`
}

type Debt struct {
	ID          int64      `gorm:"primaryKey"`
	UserID      int64      `gorm:"not null;index"`
	User        *User      `gorm:"constraint:OnDelete:CASCADE"`
	PersonID    int64      `gorm:"not null;index"`
	Person      *Person    `gorm:"constraint:OnDelete:CASCADE"`
	Direction   string     `gorm:"not null;default:owed_to_me"`
	Description string     `gorm:"not null"`
	AmountCents int64      `gorm:"not null"`
	Date        time.Time  `gorm:"type:date;not null"`
	DueDate     *time.Time `gorm:"type:date"`
	CreatedAt   time.Time
}

type DebtPayment struct {
	ID          int64     `gorm:"primaryKey"`
	UserID      int64     `gorm:"not null;index"`
	User        *User     `gorm:"constraint:OnDelete:CASCADE"`
	DebtID      int64     `gorm:"not null;index"`
	Debt        *Debt     `gorm:"constraint:OnDelete:CASCADE"`
	AmountCents int64     `gorm:"not null"`
	Date        time.Time `gorm:"type:date;not null"`
	Note        *string
}

// ─── Conversión de fechas ("YYYY-MM-DD" ↔ columnas date) ───────────────────

func toDate(s string) time.Time {
	t, _ := time.Parse(domain.DateLayout, s)
	return t
}

func fromDate(t time.Time) string {
	return t.Format(domain.DateLayout)
}

func toDatePtr(s *string) *time.Time {
	if s == nil {
		return nil
	}
	t := toDate(*s)
	return &t
}

func fromDatePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := fromDate(*t)
	return &s
}

// ─── Mapeo modelo ↔ dominio ────────────────────────────────────────────────

func (m User) domain() domain.User {
	return domain.User{ID: m.ID, Email: m.Email, Name: m.Name, PasswordHash: m.PasswordHash, CreatedAt: m.CreatedAt}
}

func (m Person) domain() domain.Person {
	return domain.Person{
		ID: m.ID, UserID: m.UserID, Name: m.Name, Color: m.Color, Phone: m.Phone, IsMe: m.IsMe, CreatedAt: m.CreatedAt,
	}
}

func personModel(p *domain.Person) Person {
	return Person{
		ID: p.ID, UserID: p.UserID, Name: p.Name, Color: p.Color, Phone: p.Phone, IsMe: p.IsMe, CreatedAt: p.CreatedAt,
	}
}

func (m Category) domain() domain.Category {
	return domain.Category{ID: m.ID, UserID: m.UserID, Name: m.Name, Icon: m.Icon, Color: m.Color, CreatedAt: m.CreatedAt}
}

func categoryModel(c *domain.Category) Category {
	return Category{ID: c.ID, UserID: c.UserID, Name: c.Name, Icon: c.Icon, Color: c.Color, CreatedAt: c.CreatedAt}
}

func (m Account) domain() domain.Account {
	return domain.Account{
		ID: m.ID, UserID: m.UserID, Name: m.Name, Type: domain.AccountType(m.Type), Color: m.Color,
		Currency: domain.Currency(m.Currency), InitialBalanceCents: m.InitialBalanceCents,
		InitialBalanceUsdCents: m.InitialBalanceUsdCents, CreatedAt: m.CreatedAt,
	}
}

func accountModel(a *domain.Account) Account {
	return Account{
		ID: a.ID, UserID: a.UserID, Name: a.Name, Type: string(a.Type), Color: a.Color,
		Currency: string(a.Currency), InitialBalanceCents: a.InitialBalanceCents,
		InitialBalanceUsdCents: a.InitialBalanceUsdCents, CreatedAt: a.CreatedAt,
	}
}

func (m AccountDeposit) domain() domain.AccountDeposit {
	return domain.AccountDeposit{
		ID: m.ID, UserID: m.UserID, AccountID: m.AccountID, Kind: domain.DepositKind(m.Kind),
		Title: m.Title, Source: m.Source, AmountCents: m.AmountCents, Currency: domain.Currency(m.Currency),
		Date: fromDate(m.Date), Note: m.Note, FromAccountID: m.FromAccountID, FromAmountCents: m.FromAmountCents,
		ReserveStatus: domain.ReserveStatus(m.ReserveStatus), ReserveDueDate: fromDatePtr(m.ReserveDueDate),
		ReserveCategoryID: m.ReserveCategoryID, ReserveScheduledPaymentID: m.ReserveScheduledPaymentID,
		ReserveExpenseID: m.ReserveExpenseID,
	}
}

func depositModel(d *domain.AccountDeposit) AccountDeposit {
	return AccountDeposit{
		ID: d.ID, UserID: d.UserID, AccountID: d.AccountID, Kind: string(d.Kind),
		Title: d.Title, Source: d.Source, AmountCents: d.AmountCents, Currency: string(d.Currency),
		Date: toDate(d.Date), Note: d.Note, FromAccountID: d.FromAccountID, FromAmountCents: d.FromAmountCents,
		ReserveStatus: string(d.ReserveStatus), ReserveDueDate: toDatePtr(d.ReserveDueDate),
		ReserveCategoryID: d.ReserveCategoryID, ReserveScheduledPaymentID: d.ReserveScheduledPaymentID,
		ReserveExpenseID: d.ReserveExpenseID,
	}
}

func (m ScheduledPayment) domain() domain.ScheduledPayment {
	return domain.ScheduledPayment{
		ID: m.ID, UserID: m.UserID, Title: m.Title, AmountCents: m.AmountCents, DayOfMonth: m.DayOfMonth,
		CategoryID: m.CategoryID, AccountID: m.AccountID, Note: m.Note, CreatedAt: m.CreatedAt,
	}
}

func scheduledModel(s *domain.ScheduledPayment) ScheduledPayment {
	return ScheduledPayment{
		ID: s.ID, UserID: s.UserID, Title: s.Title, AmountCents: s.AmountCents, DayOfMonth: s.DayOfMonth,
		CategoryID: s.CategoryID, AccountID: s.AccountID, Note: s.Note, CreatedAt: s.CreatedAt,
	}
}

func (m Expense) domain() domain.Expense {
	return domain.Expense{
		ID: m.ID, UserID: m.UserID, Title: m.Title, AmountCents: m.AmountCents,
		Currency: domain.Currency(m.Currency), Date: fromDate(m.Date),
		CategoryID: m.CategoryID, AccountID: m.AccountID, Note: m.Note, IsRecurring: m.IsRecurring,
		ScheduledPaymentID: m.ScheduledPaymentID, FromReserve: m.FromReserve, CreatedAt: m.CreatedAt,
	}
}

func expenseModel(e *domain.Expense) Expense {
	return Expense{
		ID: e.ID, UserID: e.UserID, Title: e.Title, AmountCents: e.AmountCents,
		Currency: string(e.Currency), Date: toDate(e.Date),
		CategoryID: e.CategoryID, AccountID: e.AccountID, Note: e.Note, IsRecurring: e.IsRecurring,
		ScheduledPaymentID: e.ScheduledPaymentID, FromReserve: e.FromReserve, CreatedAt: e.CreatedAt,
	}
}

func (m ExpenseSplit) domain() domain.ExpenseSplit {
	return domain.ExpenseSplit{
		ID: m.ID, UserID: m.UserID, ExpenseID: m.ExpenseID, PersonID: m.PersonID,
		AmountCents: m.AmountCents, Paid: m.Paid, PaidAt: fromDatePtr(m.PaidAt),
	}
}

func splitModel(s *domain.ExpenseSplit) ExpenseSplit {
	return ExpenseSplit{
		ID: s.ID, UserID: s.UserID, ExpenseID: s.ExpenseID, PersonID: s.PersonID,
		AmountCents: s.AmountCents, Paid: s.Paid, PaidAt: toDatePtr(s.PaidAt),
	}
}

func (m Debt) domain() domain.Debt {
	return domain.Debt{
		ID: m.ID, UserID: m.UserID, PersonID: m.PersonID, Direction: domain.DebtDirection(m.Direction),
		Description: m.Description, AmountCents: m.AmountCents, Date: fromDate(m.Date),
		DueDate: fromDatePtr(m.DueDate), CreatedAt: m.CreatedAt,
	}
}

func debtModel(d *domain.Debt) Debt {
	return Debt{
		ID: d.ID, UserID: d.UserID, PersonID: d.PersonID, Direction: string(d.Direction),
		Description: d.Description, AmountCents: d.AmountCents, Date: toDate(d.Date),
		DueDate: toDatePtr(d.DueDate), CreatedAt: d.CreatedAt,
	}
}

func (m DebtPayment) domain() domain.DebtPayment {
	return domain.DebtPayment{
		ID: m.ID, UserID: m.UserID, DebtID: m.DebtID, AmountCents: m.AmountCents, Date: fromDate(m.Date), Note: m.Note,
	}
}

func debtPaymentModel(p *domain.DebtPayment) DebtPayment {
	return DebtPayment{
		ID: p.ID, UserID: p.UserID, DebtID: p.DebtID, AmountCents: p.AmountCents, Date: toDate(p.Date), Note: p.Note,
	}
}

func mapAll[M any, D any](items []M, f func(M) D) []D {
	out := make([]D, len(items))
	for i, m := range items {
		out[i] = f(m)
	}
	return out
}
