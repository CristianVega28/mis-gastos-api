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
	ID                     int64       `json:"id"`
	Name                   string      `json:"name"`
	Type                   AccountType `json:"type"`
	Color                  string      `json:"color"`
	Currency               Currency    `json:"currency"`
	InitialBalanceCents    int64       `json:"initialBalanceCents"`
	InitialBalanceUsdCents int64       `json:"initialBalanceUsdCents"`
	// Saldo actual en la moneda de la cuenta. En tarjetas de crédito es la
	// deuda en soles, en negativo.
	Balance int64 `json:"balance"`
	// Solo tarjetas de crédito: deuda en dólares, en negativo.
	BalanceUsd int64 `json:"balanceUsd"`
	// Gastado desde la cuenta en el mes consultado (en tarjetas, en soles).
	MonthSpent int64 `json:"monthSpent"`
	// Solo tarjetas de crédito: gastado en dólares en el mes consultado.
	MonthSpentUsd int64 `json:"monthSpentUsd"`
	// Último gasto cargado a la cuenta, para sugerirla por defecto.
	LastExpenseID *int64 `json:"lastExpenseId"`
	// Dinero guardado para pagos que aún no salen: está en el saldo pero no disponible.
	Reserved int64 `json:"reserved"`
	// Con movimientos ya no se puede cambiar la moneda de la cuenta.
	HasMovements bool `json:"hasMovements"`
}

// DepositView es un ingreso o pago de tarjeta con sus cuentas.
type DepositView struct {
	AccountDeposit
	Account     *Account `json:"account"`
	FromAccount *Account `json:"fromAccount"`
}

type AccountDetail struct {
	Account  AccountSummary `json:"account"`
	Expenses []ExpenseView  `json:"expenses"`
	// Dinero que entró a la cuenta: ingresos y pagos recibidos (tarjetas).
	Deposits []DepositView `json:"deposits"`
	// Pagos de tarjeta que salieron de esta cuenta.
	Outgoing []DepositView `json:"outgoing"`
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
	// Partes de gastos en soles asignadas y no pagadas (te deben).
	PendingSplits int64 `json:"pendingSplits"`
	// Lo mismo para gastos en dólares.
	PendingSplitsUsd int64 `json:"pendingSplitsUsd"`
	// Deudas "me debe" pendientes.
	OwesMe int64 `json:"owesMe"`
	// Deudas "le debo" pendientes.
	IOwe int64 `json:"iOwe"`
}

type PersonSplitRow struct {
	ID            int64    `json:"id"`
	AmountCents   int64    `json:"amountCents"`
	Paid          bool     `json:"paid"`
	ExpenseID     int64    `json:"expenseId"`
	Title         string   `json:"title"`
	Currency      Currency `json:"currency"`
	Date          string   `json:"date"`
	TotalCents    int64    `json:"totalCents"`
	CategoryIcon  *string  `json:"categoryIcon"`
	CategoryColor *string  `json:"categoryColor"`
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
