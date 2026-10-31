package domain

// Modelos de lectura: lo que muestran las pantallas, ya combinado y calculado.

type SplitView struct {
	ExpenseSplit
	Person Person `json:"person"`
}

type ExpenseView struct {
	Expense
	Category *Category   `json:"category"`
	Account  *Account    `json:"account"`
	Splits   []SplitView `json:"splits"`
}

type AccountSummary struct {
	ID                  int64       `json:"id"`
	Name                string      `json:"name"`
	Type                AccountType `json:"type"`
	Color               string      `json:"color"`
	InitialBalanceCents int64       `json:"initialBalanceCents"`
	// Saldo actual. En tarjetas de crédito, el cupo disponible.
	Balance int64 `json:"balance"`
	// Gastado desde la cuenta en el mes consultado.
	MonthSpent int64 `json:"monthSpent"`
	// Último gasto cargado a la cuenta, para sugerirla por defecto.
	LastExpenseID *int64 `json:"lastExpenseId"`
}

type AccountDetail struct {
	Account  AccountSummary   `json:"account"`
	Expenses []ExpenseView    `json:"expenses"`
	Deposits []AccountDeposit `json:"deposits"`
}

type MonthTotal struct {
	Month string `json:"month"`
	Total int64  `json:"total"`
}

type CategoryTotal struct {
	ID    *int64  `json:"id"`
	Name  string  `json:"name"`
	Color string  `json:"color"`
	Icon  *string `json:"icon"`
	Total int64   `json:"total"`
}

// PersonMonthSummary es cuánto le corresponde a cada persona en el mes y cuánto le falta pagar.
type PersonMonthSummary struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	IsMe     bool   `json:"isMe"`
	Assigned int64  `json:"assigned"`
	Pending  int64  `json:"pending"`
}

type PersonBalance struct {
	ID    int64   `json:"id"`
	Name  string  `json:"name"`
	Color string  `json:"color"`
	Phone *string `json:"phone"`
	IsMe  bool    `json:"isMe"`
	// Partes de gastos asignadas y no pagadas (te deben).
	PendingSplits int64 `json:"pendingSplits"`
	// Deudas "me debe" pendientes.
	OwesMe int64 `json:"owesMe"`
	// Deudas "le debo" pendientes.
	IOwe int64 `json:"iOwe"`
}

type PersonSplitRow struct {
	ID            int64   `json:"id"`
	AmountCents   int64   `json:"amountCents"`
	Paid          bool    `json:"paid"`
	ExpenseID     int64   `json:"expenseId"`
	Title         string  `json:"title"`
	Date          string  `json:"date"`
	TotalCents    int64   `json:"totalCents"`
	CategoryIcon  *string `json:"categoryIcon"`
	CategoryColor *string `json:"categoryColor"`
}

type DebtRow struct {
	ID          int64         `json:"id"`
	Description string        `json:"description"`
	Direction   DebtDirection `json:"direction"`
	AmountCents int64         `json:"amountCents"`
	Date        string        `json:"date"`
	DueDate     *string       `json:"dueDate"`
	PaidCents   int64         `json:"paidCents"`
}

type DebtWithPerson struct {
	DebtRow
	PersonID    int64  `json:"personId"`
	PersonName  string `json:"personName"`
	PersonColor string `json:"personColor"`
}

type PersonDetail struct {
	Person Person           `json:"person"`
	Splits []PersonSplitRow `json:"splits"`
	Debts  []DebtRow        `json:"debts"`
}

type DebtDetail struct {
	Debt
	Person   Person        `json:"person"`
	Payments []DebtPayment `json:"payments"`
}

type SchedulePaid struct {
	ExpenseID   int64  `json:"expenseId"`
	Date        string `json:"date"`
	AmountCents int64  `json:"amountCents"`
}

type ScheduleItem struct {
	ScheduledPayment
	Category *Category `json:"category"`
	Account  *Account  `json:"account"`
	// Día en que vence en el mes consultado.
	DueDate string `json:"dueDate"`
	// Gasto que lo dejó pagado en el mes, si ya se pagó.
	Paid *SchedulePaid `json:"paid"`
}

// Backup es la copia completa de los datos de un usuario. Los IDs son los
// del origen: al restaurar se asignan IDs nuevos y se remapean las referencias.
type Backup struct {
	People            []Person
	Categories        []Category
	Accounts          []Account
	AccountDeposits   []AccountDeposit
	ScheduledPayments []ScheduledPayment
	Expenses          []Expense
	ExpenseSplits     []ExpenseSplit
	Debts             []Debt
	DebtPayments      []DebtPayment
}
