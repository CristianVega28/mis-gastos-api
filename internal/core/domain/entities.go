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

type Account struct {
	ID     int64       `json:"id"`
	UserID int64       `json:"-"`
	Name   string      `json:"name"`
	Type   AccountType `json:"type"`
	Color  string      `json:"color"`
	// Saldo con el que parte la cuenta (en tarjetas de crédito, el cupo disponible).
	InitialBalanceCents int64     `json:"initialBalanceCents"`
	CreatedAt           time.Time `json:"createdAt"`
}

// AccountDeposit es dinero que entra a una cuenta (sueldo, depósito o pago de la tarjeta).
type AccountDeposit struct {
	ID          int64   `json:"id"`
	UserID      int64   `json:"-"`
	AccountID   int64   `json:"accountId"`
	AmountCents int64   `json:"amountCents"`
	Date        string  `json:"date"`
	Note        *string `json:"note"`
}

type Expense struct {
	ID          int64   `json:"id"`
	UserID      int64   `json:"-"`
	Title       string  `json:"title"`
	AmountCents int64   `json:"amountCents"`
	Date        string  `json:"date"`
	CategoryID  *int64  `json:"categoryId"`
	AccountID   *int64  `json:"accountId"`
	Note        *string `json:"note"`
	IsRecurring bool    `json:"isRecurring"`
	// Pago del cronograma que este gasto deja pagado en su mes.
	ScheduledPaymentID *int64         `json:"scheduledPaymentId"`
	CreatedAt          time.Time      `json:"createdAt"`
	Splits             []ExpenseSplit `json:"-"`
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
