package httpapi

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/misgastos/backend/internal/core/domain"
)

// Formato del archivo de respaldo. Es el mismo que exportaba la app cuando los
// datos vivían en el dispositivo (versiones 1–3), así se pueden subir esos respaldos.

const backupVersion = 3

type backupFile struct {
	App        string     `json:"app"`
	Version    int        `json:"version"`
	ExportedAt string     `json:"exportedAt"`
	Data       backupData `json:"data"`
}

type backupData struct {
	People            []backupPerson      `json:"people"`
	Categories        []backupCategory    `json:"categories"`
	Accounts          []backupAccount     `json:"accounts"`
	AccountDeposits   []backupDated       `json:"accountDeposits"`
	ScheduledPayments []backupScheduled   `json:"scheduledPayments"`
	Expenses          []backupExpense     `json:"expenses"`
	ExpenseSplits     []backupSplit       `json:"expenseSplits"`
	Debts             []backupDebt        `json:"debts"`
	DebtPayments      []backupDebtPayment `json:"debtPayments"`
}

// flexBool acepta true/false y también 0/1 (respaldos de SQLite).
type flexBool bool

func (b *flexBool) UnmarshalJSON(data []byte) error {
	switch string(data) {
	case "true", "1":
		*b = true
	case "false", "0", "null":
		*b = false
	default:
		return fmt.Errorf("booleano inválido: %s", data)
	}
	return nil
}

// flexTime acepta RFC 3339 y el formato de SQLite ("2006-01-02 15:04:05").
type flexTime time.Time

func (t *flexTime) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil || s == "" {
		*t = flexTime(time.Time{})
		return nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05", domain.DateLayout} {
		if v, err := time.Parse(layout, s); err == nil {
			*t = flexTime(v)
			return nil
		}
	}
	return fmt.Errorf("fecha inválida: %s", s)
}

type backupPerson struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Color     string   `json:"color"`
	Phone     *string  `json:"phone"`
	IsMe      flexBool `json:"isMe"`
	CreatedAt flexTime `json:"createdAt"`
}

type backupCategory struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Icon      string   `json:"icon"`
	Color     string   `json:"color"`
	CreatedAt flexTime `json:"createdAt"`
}

type backupAccount struct {
	ID                  int64    `json:"id"`
	Name                string   `json:"name"`
	Type                string   `json:"type"`
	Color               string   `json:"color"`
	InitialBalanceCents int64    `json:"initialBalanceCents"`
	CreatedAt           flexTime `json:"createdAt"`
}

type backupDated struct {
	ID          int64   `json:"id"`
	AccountID   int64   `json:"accountId"`
	AmountCents int64   `json:"amountCents"`
	Date        string  `json:"date"`
	Note        *string `json:"note"`
}

type backupScheduled struct {
	ID          int64    `json:"id"`
	Title       string   `json:"title"`
	AmountCents int64    `json:"amountCents"`
	DayOfMonth  int      `json:"dayOfMonth"`
	CategoryID  *int64   `json:"categoryId"`
	AccountID   *int64   `json:"accountId"`
	Note        *string  `json:"note"`
	CreatedAt   flexTime `json:"createdAt"`
}

type backupExpense struct {
	ID                 int64    `json:"id"`
	Title              string   `json:"title"`
	AmountCents        int64    `json:"amountCents"`
	Date               string   `json:"date"`
	CategoryID         *int64   `json:"categoryId"`
	AccountID          *int64   `json:"accountId"`
	Note               *string  `json:"note"`
	IsRecurring        flexBool `json:"isRecurring"`
	ScheduledPaymentID *int64   `json:"scheduledPaymentId"`
	CreatedAt          flexTime `json:"createdAt"`
}

type backupSplit struct {
	ID          int64    `json:"id"`
	ExpenseID   int64    `json:"expenseId"`
	PersonID    int64    `json:"personId"`
	AmountCents int64    `json:"amountCents"`
	Paid        flexBool `json:"paid"`
	PaidAt      *string  `json:"paidAt"`
}

type backupDebt struct {
	ID          int64    `json:"id"`
	PersonID    int64    `json:"personId"`
	Direction   string   `json:"direction"`
	Description string   `json:"description"`
	AmountCents int64    `json:"amountCents"`
	Date        string   `json:"date"`
	DueDate     *string  `json:"dueDate"`
	CreatedAt   flexTime `json:"createdAt"`
}

type backupDebtPayment struct {
	ID          int64   `json:"id"`
	DebtID      int64   `json:"debtId"`
	AmountCents int64   `json:"amountCents"`
	Date        string  `json:"date"`
	Note        *string `json:"note"`
}

func invalidBackup(what string) error {
	return domain.Invalid("", "respaldo inválido: "+what)
}

// toDomain valida el archivo y lo convierte al modelo del núcleo.
func (f *backupFile) toDomain() (*domain.Backup, error) {
	if f.App != "mis-gastos" {
		return nil, invalidBackup("no es un respaldo de Mis Gastos")
	}
	d := f.Data
	b := &domain.Backup{}
	date := func(s string) error { return domain.ValidateDate("date", s) }

	for _, p := range d.People {
		b.People = append(b.People, domain.Person{
			ID: p.ID, Name: p.Name, Color: p.Color, Phone: p.Phone, IsMe: bool(p.IsMe), CreatedAt: time.Time(p.CreatedAt),
		})
	}
	for _, c := range d.Categories {
		b.Categories = append(b.Categories, domain.Category{
			ID: c.ID, Name: c.Name, Icon: c.Icon, Color: c.Color, CreatedAt: time.Time(c.CreatedAt),
		})
	}
	for _, a := range d.Accounts {
		t := domain.AccountType(a.Type)
		if !t.Valid() {
			return nil, invalidBackup("tipo de cuenta " + a.Type)
		}
		b.Accounts = append(b.Accounts, domain.Account{
			ID: a.ID, Name: a.Name, Type: t, Color: a.Color,
			InitialBalanceCents: a.InitialBalanceCents, CreatedAt: time.Time(a.CreatedAt),
		})
	}
	for _, x := range d.AccountDeposits {
		if err := date(x.Date); err != nil {
			return nil, err
		}
		b.AccountDeposits = append(b.AccountDeposits, domain.AccountDeposit{
			ID: x.ID, AccountID: x.AccountID, AmountCents: x.AmountCents, Date: x.Date, Note: x.Note,
		})
	}
	for _, s := range d.ScheduledPayments {
		if s.DayOfMonth < 1 || s.DayOfMonth > 31 {
			return nil, invalidBackup("día de pago fuera de rango")
		}
		b.ScheduledPayments = append(b.ScheduledPayments, domain.ScheduledPayment{
			ID: s.ID, Title: s.Title, AmountCents: s.AmountCents, DayOfMonth: s.DayOfMonth,
			CategoryID: s.CategoryID, AccountID: s.AccountID, Note: s.Note, CreatedAt: time.Time(s.CreatedAt),
		})
	}
	for _, e := range d.Expenses {
		if err := date(e.Date); err != nil {
			return nil, err
		}
		b.Expenses = append(b.Expenses, domain.Expense{
			ID: e.ID, Title: e.Title, AmountCents: e.AmountCents, Date: e.Date,
			CategoryID: e.CategoryID, AccountID: e.AccountID, Note: e.Note, IsRecurring: bool(e.IsRecurring),
			ScheduledPaymentID: e.ScheduledPaymentID, CreatedAt: time.Time(e.CreatedAt),
		})
	}
	for _, s := range d.ExpenseSplits {
		if err := domain.ValidateOptionalDate("paidAt", s.PaidAt); err != nil {
			return nil, err
		}
		b.ExpenseSplits = append(b.ExpenseSplits, domain.ExpenseSplit{
			ID: s.ID, ExpenseID: s.ExpenseID, PersonID: s.PersonID, AmountCents: s.AmountCents,
			Paid: bool(s.Paid), PaidAt: s.PaidAt,
		})
	}
	for _, x := range d.Debts {
		dir := domain.DebtDirection(x.Direction)
		if !dir.Valid() {
			return nil, invalidBackup("dirección de deuda " + x.Direction)
		}
		if err := date(x.Date); err != nil {
			return nil, err
		}
		if err := domain.ValidateOptionalDate("dueDate", x.DueDate); err != nil {
			return nil, err
		}
		b.Debts = append(b.Debts, domain.Debt{
			ID: x.ID, PersonID: x.PersonID, Direction: dir, Description: x.Description,
			AmountCents: x.AmountCents, Date: x.Date, DueDate: x.DueDate, CreatedAt: time.Time(x.CreatedAt),
		})
	}
	for _, p := range d.DebtPayments {
		if err := date(p.Date); err != nil {
			return nil, err
		}
		b.DebtPayments = append(b.DebtPayments, domain.DebtPayment{
			ID: p.ID, DebtID: p.DebtID, AmountCents: p.AmountCents, Date: p.Date, Note: p.Note,
		})
	}
	return b, nil
}

// backupExport usa las entidades del dominio tal cual: sus etiquetas json ya
// coinciden con el formato del archivo.
type backupExport struct {
	App        string           `json:"app"`
	Version    int              `json:"version"`
	ExportedAt time.Time        `json:"exportedAt"`
	Data       backupExportData `json:"data"`
}

type backupExportData struct {
	People            []domain.Person           `json:"people"`
	Categories        []domain.Category         `json:"categories"`
	Accounts          []domain.Account          `json:"accounts"`
	AccountDeposits   []domain.AccountDeposit   `json:"accountDeposits"`
	ScheduledPayments []domain.ScheduledPayment `json:"scheduledPayments"`
	Expenses          []domain.Expense          `json:"expenses"`
	ExpenseSplits     []domain.ExpenseSplit     `json:"expenseSplits"`
	Debts             []domain.Debt             `json:"debts"`
	DebtPayments      []domain.DebtPayment      `json:"debtPayments"`
}

func toBackupFile(b *domain.Backup) backupExport {
	return backupExport{
		App:        "mis-gastos",
		Version:    backupVersion,
		ExportedAt: time.Now().UTC(),
		Data: backupExportData{
			People: b.People, Categories: b.Categories, Accounts: b.Accounts,
			AccountDeposits: b.AccountDeposits, ScheduledPayments: b.ScheduledPayments,
			Expenses: b.Expenses, ExpenseSplits: b.ExpenseSplits, Debts: b.Debts, DebtPayments: b.DebtPayments,
		},
	}
}
