package domain

import (
	"strings"
	"time"
)

// Montos en centavos. Las etiquetas json definen el contrato con la app.

type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"createdAt"`
}

type Person struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"-"`
	Name      string    `json:"name"`
	Color     string    `json:"color"`
	Phone     *string   `json:"phone"`
	IsMe      bool      `json:"isMe"`
	CreatedAt time.Time `json:"createdAt"`
}

type Category struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"-"`
	Name      string    `json:"name"`
	Icon      string    `json:"icon"`
	Color     string    `json:"color"`
	CreatedAt time.Time `json:"createdAt"`
}

type AccountType string

const (
	AccountCash    AccountType = "cash"
	AccountDebit   AccountType = "debit"
	AccountCredit  AccountType = "credit"
	AccountSavings AccountType = "savings"
)

func (t AccountType) Valid() bool {
	switch t {
	case AccountCash, AccountDebit, AccountCredit, AccountSavings:
		return true
	}
	return false
}

// Currency es la moneda de una cuenta o de un movimiento.
type Currency string

const (
	CurrencyPEN Currency = "PEN"
	CurrencyUSD Currency = "USD"
)

func (c Currency) Valid() bool { return c == CurrencyPEN || c == CurrencyUSD }

type Account struct {
	ID     int64       `json:"id"`
	UserID int64       `json:"-"`
	Name   string      `json:"name"`
	Type   AccountType `json:"type"`
	Color  string      `json:"color"`
	// Moneda de la cuenta. Las tarjetas de crédito llevan dos saldos (soles y
	// dólares) y aquí guardan siempre PEN.
	Currency Currency `json:"currency"`
	// Saldo con el que parte la cuenta. En tarjetas de crédito es la deuda
	// inicial en soles, en negativo.
	InitialBalanceCents int64 `json:"initialBalanceCents"`
	// Solo tarjetas de crédito: deuda inicial en dólares, en negativo.
	InitialBalanceUsdCents int64     `json:"initialBalanceUsdCents"`
	CreatedAt              time.Time `json:"createdAt"`
}

func (a Account) IsCredit() bool { return a.Type == AccountCredit }

// CurrencyFor devuelve la moneda de un movimiento en la cuenta: la de la
// cuenta, salvo en tarjetas de crédito, que aceptan soles y dólares.
func (a Account) CurrencyFor(requested Currency) (Currency, error) {
	if !a.IsCredit() {
		return a.Currency, nil
	}
	if requested == "" {
		return CurrencyPEN, nil
	}
	if !requested.Valid() {
		return "", Invalid("currency", "moneda inválida")
	}
	return requested, nil
}

type DepositKind string

const (
	// DepositIncome es un ingreso (sueldo, venta, reembolso…).
	DepositIncome DepositKind = "income"
	// DepositCardPayment es un pago a una tarjeta de crédito.
	DepositCardPayment DepositKind = "card_payment"
)

func (k DepositKind) Valid() bool { return k == DepositIncome || k == DepositCardPayment }

// IncomeSources son los tipos de ingreso; cualquier otro valor se guarda como "other".
var IncomeSources = []string{"salary", "freelance", "sale", "refund", "other"}

// ReserveStatus indica si un ingreso está guardado para un pago futuro.
type ReserveStatus string

const (
	// ReserveNone: ingreso normal.
	ReserveNone ReserveStatus = ""
	// ReservePending: el dinero está guardado hasta ReserveDueDate; no cuenta como disponible.
	ReservePending ReserveStatus = "pending"
	// ReserveUsed: llegó el día y ya se registró (o ya existía) el gasto.
	ReserveUsed ReserveStatus = "used"
)

func (s ReserveStatus) Valid() bool {
	return s == ReserveNone || s == ReservePending || s == ReserveUsed
}

// AccountDeposit es dinero que entra a una cuenta: un ingreso o un pago de tarjeta.
type AccountDeposit struct {
	ID          int64       `json:"id"`
	UserID      int64       `json:"-"`
	AccountID   int64       `json:"accountId"`
	Kind        DepositKind `json:"kind"`
	Title       string      `json:"title"`
	Source      string      `json:"source"`
	AmountCents int64       `json:"amountCents"`
	Currency    Currency    `json:"currency"`
	Date        string      `json:"date"`
	Note        *string     `json:"note"`
	// Pago de tarjeta: cuenta de la que salió el dinero y cuánto bajó, en la
	// moneda de esa cuenta (puede diferir de AmountCents si las monedas no coinciden).
	FromAccountID   *int64 `json:"fromAccountId"`
	FromAmountCents *int64 `json:"fromAmountCents"`

	// Ingreso guardado para un pago: el día ReserveDueDate se registra solo
	// como gasto desde la cuenta (con ReserveCategoryID y, si corresponde,
	// como pago del cronograma ReserveScheduledPaymentID).
	ReserveStatus             ReserveStatus `json:"reserveStatus"`
	ReserveDueDate            *string       `json:"reserveDueDate"`
	ReserveCategoryID         *int64        `json:"reserveCategoryId"`
	ReserveScheduledPaymentID *int64        `json:"reserveScheduledPaymentId"`
	// Gasto que se creó al usar el guardado.
	ReserveExpenseID *int64 `json:"reserveExpenseId"`
}

type Expense struct {
	ID          int64    `json:"id"`
	UserID      int64    `json:"-"`
	Title       string   `json:"title"`
	AmountCents int64    `json:"amountCents"`
	Currency    Currency `json:"currency"`
	Date        string   `json:"date"`
	CategoryID  *int64   `json:"categoryId"`
	AccountID   *int64   `json:"accountId"`
	Note        *string  `json:"note"`
	IsRecurring bool     `json:"isRecurring"`
	// Pago del cronograma que este gasto deja pagado en su mes.
	ScheduledPaymentID *int64 `json:"scheduledPaymentId"`
	// Pagado con dinero que estaba guardado para este pago (ver AccountDeposit).
	FromReserve bool           `json:"fromReserve"`
	CreatedAt   time.Time      `json:"createdAt"`
	Splits      []ExpenseSplit `json:"-"`
}

type ExpenseSplit struct {
	ID          int64   `json:"id"`
	UserID      int64   `json:"-"`
	ExpenseID   int64   `json:"expenseId"`
	PersonID    int64   `json:"personId"`
	AmountCents int64   `json:"amountCents"`
	Paid        bool    `json:"paid"`
	PaidAt      *string `json:"paidAt"`
}

type DebtDirection string

const (
	OwedToMe DebtDirection = "owed_to_me"
	IOwe     DebtDirection = "i_owe"
)

func (d DebtDirection) Valid() bool { return d == OwedToMe || d == IOwe }

type Debt struct {
	ID          int64         `json:"id"`
	UserID      int64         `json:"-"`
	PersonID    int64         `json:"personId"`
	Direction   DebtDirection `json:"direction"`
	Description string        `json:"description"`
	AmountCents int64         `json:"amountCents"`
	Date        string        `json:"date"`
	DueDate     *string       `json:"dueDate"`
	CreatedAt   time.Time     `json:"createdAt"`
}

type DebtPayment struct {
	ID          int64   `json:"id"`
	UserID      int64   `json:"-"`
	DebtID      int64   `json:"debtId"`
	AmountCents int64   `json:"amountCents"`
	Date        string  `json:"date"`
	Note        *string `json:"note"`
}

// ScheduledPayment se repite cada mes en un día fijo (arriendo, internet, tarjeta…).
type ScheduledPayment struct {
	ID          int64  `json:"id"`
	UserID      int64  `json:"-"`
	Title       string `json:"title"`
	AmountCents int64  `json:"amountCents"`
	// 1–31. Si el mes no tiene ese día, vence el último día del mes.
	DayOfMonth int       `json:"dayOfMonth"`
	CategoryID *int64    `json:"categoryId"`
	AccountID  *int64    `json:"accountId"`
	Note       *string   `json:"note"`
	CreatedAt  time.Time `json:"createdAt"`
}

// CleanNote recorta la nota y la deja en nil si queda vacía.
func CleanNote(note *string) *string {
	if note == nil {
		return nil
	}
	s := strings.TrimSpace(*note)
	if s == "" {
		return nil
	}
	return &s
}
