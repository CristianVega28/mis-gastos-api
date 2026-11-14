package services

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
)

type CategoryService struct {
	categories ports.CategoryRepository
}

var _ ports.CategoryService = (*CategoryService)(nil)

func NewCategoryService(categories ports.CategoryRepository) *CategoryService {
	return &CategoryService{categories: categories}
}

func (s *CategoryService) List(ctx context.Context, userID int64) ([]domain.Category, error) {
	return s.categories.List(ctx, userID)
}

func (s *CategoryService) Save(ctx context.Context, userID int64, id *int64, in ports.CategoryInput) (int64, error) {
	name, err := requireText("name", in.Name, "escribe un nombre")
	if err != nil {
		return 0, err
	}
	c := &domain.Category{UserID: userID}
	if id != nil {
		if c, err = s.categories.Get(ctx, userID, *id); err != nil {
			return 0, err
		}
	}
	c.Name, c.Icon, c.Color = name, in.Icon, in.Color
	if err := s.categories.Save(ctx, c); err != nil {
		return 0, err
	}
	return c.ID, nil
}

func (s *CategoryService) Delete(ctx context.Context, userID, id int64) error {
	return s.categories.Delete(ctx, userID, id)
}

type AccountService struct {
	tx       ports.TxManager
	accounts ports.AccountRepository
	expenses ports.ExpenseRepository
	reports  ports.ReportRepository
	schedule ports.ScheduleRepository
	people   ports.PersonRepository
	// Para registrar el gasto de un ingreso guardado con las reglas de un gasto normal.
	expenseService *ExpenseService
	refs           refs
	catalog        catalogLoader
}

var _ ports.AccountService = (*AccountService)(nil)

func NewAccountService(
	tx ports.TxManager,
	accounts ports.AccountRepository,
	reports ports.ReportRepository,
	schedule ports.ScheduleRepository,
	expenseService *ExpenseService,
) *AccountService {
	return &AccountService{
		tx: tx, accounts: accounts, reports: reports, schedule: schedule,
		expenses: expenseService.expenses, people: expenseService.people,
		expenseService: expenseService,
		refs:           expenseService.refs,
		catalog:        expenseService.catalog,
	}
}

func (s *AccountService) Summaries(ctx context.Context, userID int64, month string) ([]domain.AccountSummary, error) {
	from, to, err := domain.MonthRange(month)
	if err != nil {
		return nil, err
	}
	return s.reports.AccountSummaries(ctx, userID, from, to, nil)
}

func (s *AccountService) Detail(ctx context.Context, userID, id int64, month string) (*domain.AccountDetail, error) {
	from, to, err := domain.MonthRange(month)
	if err != nil {
		return nil, err
	}
	summaries, err := s.reports.AccountSummaries(ctx, userID, from, to, &id)
	if err != nil {
		return nil, err
	}
	if len(summaries) == 0 {
		return nil, domain.ErrNotFound
	}
	expenses, err := s.expenses.Find(ctx, userID, ports.ExpenseFilter{AccountID: &id})
	if err != nil {
		return nil, err
	}
	deposits, err := s.accounts.FindDeposits(ctx, userID, ports.DepositFilter{AccountID: &id})
	if err != nil {
		return nil, err
	}
	outgoing, err := s.accounts.FindDeposits(ctx, userID, ports.DepositFilter{FromAccountID: &id})
	if err != nil {
		return nil, err
	}
	cat, err := s.catalog.load(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &domain.AccountDetail{
		Account:  summaries[0],
		Expenses: cat.expenseViews(expenses),
		Deposits: cat.depositViews(deposits),
		Outgoing: cat.depositViews(outgoing),
	}, nil
}

func (s *AccountService) Save(ctx context.Context, userID int64, id *int64, in ports.AccountInput) (int64, error) {
	name, err := requireText("name", in.Name, "escribe un nombre")
	if err != nil {
		return 0, err
	}
	if !in.Type.Valid() {
		return 0, domain.Invalid("type", "tipo de cuenta inválido")
	}
	a := &domain.Account{UserID: userID}
	if id != nil {
		if a, err = s.accounts.Get(ctx, userID, *id); err != nil {
			return 0, err
		}
	}

	// Las tarjetas llevan soles y dólares a la vez; el resto, una sola moneda.
	currency, usdCents := in.Currency, int64(0)
	switch {
	case in.Type == domain.AccountCredit:
		currency, usdCents = domain.CurrencyPEN, in.InitialBalanceUsdCents
	case currency == "" && id != nil && !a.IsCredit():
		currency = a.Currency
	case currency == "":
		currency = domain.CurrencyPEN
	}
	if !currency.Valid() {
		return 0, domain.Invalid("currency", "moneda inválida")
	}
	// Con movimientos, cambiar de moneda (o entre tarjeta y cuenta) dejaría
	// montos registrados en una moneda que la cuenta ya no tiene.
	if id != nil && (a.Currency != currency || a.IsCredit() != (in.Type == domain.AccountCredit)) {
		has, err := s.accounts.HasMovements(ctx, userID, *id)
		if err != nil {
			return 0, err
		}
		if has {
			if a.IsCredit() != (in.Type == domain.AccountCredit) {
				return 0, domain.Invalid("type", "no se puede convertir entre tarjeta y cuenta cuando ya hay movimientos")
			}
			return 0, domain.Invalid("currency", "no se puede cambiar la moneda de una cuenta con movimientos")
		}
	}

	a.Name, a.Type, a.Color, a.Currency = name, in.Type, in.Color, currency
	a.InitialBalanceCents, a.InitialBalanceUsdCents = in.InitialBalanceCents, usdCents
	if err := s.accounts.Save(ctx, a); err != nil {
		return 0, err
	}
	return a.ID, nil
}

func (s *AccountService) Delete(ctx context.Context, userID, id int64) error {
	return s.accounts.Delete(ctx, userID, id)
}

// ─── Ingresos y pagos de tarjeta ───────────────────────────────────────────

func (s *AccountService) Incomes(ctx context.Context, userID int64, month string) ([]domain.DepositView, error) {
	from, to, err := domain.MonthRange(month)
	if err != nil {
		return nil, err
	}
	list, err := s.accounts.FindDeposits(ctx, userID, ports.DepositFilter{Kind: domain.DepositIncome, From: from, To: to})
	if err != nil {
		return nil, err
	}
	cat, err := s.catalog.load(ctx, userID)
	if err != nil {
		return nil, err
	}
	return cat.depositViews(list), nil
}

func (s *AccountService) GetIncome(ctx context.Context, userID, id int64) (*domain.DepositView, error) {
	d, err := s.getIncome(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	cat, err := s.catalog.load(ctx, userID)
	if err != nil {
		return nil, err
	}
	v := cat.depositView(*d)
	return &v, nil
}

// getIncome no devuelve pagos de tarjeta: se editan por otra vía.
func (s *AccountService) getIncome(ctx context.Context, userID, id int64) (*domain.AccountDeposit, error) {
	d, err := s.accounts.GetDeposit(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if d.Kind != domain.DepositIncome {
		return nil, domain.ErrNotFound
	}
	return d, nil
}

func (s *AccountService) SaveIncome(ctx context.Context, userID int64, id *int64, in ports.IncomeInput) (int64, error) {
	title, err := requireText("title", in.Title, "ponle un nombre al ingreso")
	if err != nil {
		return 0, err
	}
	if err := requirePositive("amountCents", in.AmountCents); err != nil {
		return 0, err
	}
	if err := domain.ValidateDate("date", in.Date); err != nil {
		return 0, err
	}
	account, err := s.accounts.Get(ctx, userID, in.AccountID)
	if err != nil {
		return 0, asInvalid(err, "accountId", "elige a qué cuenta entra el dinero")
	}
	d := &domain.AccountDeposit{UserID: userID, Kind: domain.DepositIncome}
	if id != nil {
		if d, err = s.getIncome(ctx, userID, *id); err != nil {
			return 0, err
		}
	}
	// Al editar sin moneda se conserva la que tenía (solo importa en tarjetas).
	requested := in.Currency
	if requested == "" {
		requested = d.Currency
	}
	currency, err := account.CurrencyFor(requested)
	if err != nil {
		return 0, err
	}
	source := in.Source
	if !slices.Contains(domain.IncomeSources, source) {
		source = "other"
	}
	if err := s.applyReserve(ctx, d, account, in); err != nil {
		return 0, err
	}

	d.AccountID, d.Title, d.Source = account.ID, title, source
	d.AmountCents, d.Currency, d.Date, d.Note = in.AmountCents, currency, in.Date, domain.CleanNote(in.Note)
	if err := s.accounts.SaveDeposit(ctx, d); err != nil {
		return 0, err
	}
	return d.ID, nil
}

// applyReserve deja en d los datos de "guardar para un pago" que pide in.
func (s *AccountService) applyReserve(ctx context.Context, d *domain.AccountDeposit, account *domain.Account, in ports.IncomeInput) error {
	// Ya se usó: el gasto está registrado, así que el guardado queda como está.
	if d.ReserveStatus == domain.ReserveUsed {
		if in.AmountCents != d.AmountCents || account.ID != d.AccountID {
			return domain.Invalid("reserve", "este dinero guardado ya se usó: no se puede cambiar su monto ni su cuenta")
		}
		return nil
	}
	if !in.Reserve {
		d.ReserveStatus, d.ReserveDueDate = domain.ReserveNone, nil
		d.ReserveCategoryID, d.ReserveScheduledPaymentID = nil, nil
		return nil
	}
	if account.Type != domain.AccountSavings {
		return domain.Invalid("reserve", "solo se puede guardar para un pago en una cuenta de ahorro")
	}
	if in.ReserveDueDate == nil || *in.ReserveDueDate == "" {
		return domain.Invalid("reserveDueDate", "indica qué día se va el dinero")
	}
	if err := domain.ValidateDate("reserveDueDate", *in.ReserveDueDate); err != nil {
		return err
	}
	if *in.ReserveDueDate < in.Date {
		return domain.Invalid("reserveDueDate", "el día en que se va no puede ser anterior al ingreso")
	}
	if _, err := s.refs.resolve(ctx, d.UserID, in.ReserveCategoryID, nil); err != nil {
		return err
	}
	if in.ReserveScheduledPaymentID != nil {
		if _, err := s.schedule.Get(ctx, d.UserID, *in.ReserveScheduledPaymentID); err != nil {
			return asInvalid(err, "reserveScheduledPaymentId", "el pago del cronograma no existe")
		}
	}
	due := *in.ReserveDueDate
	d.ReserveStatus, d.ReserveDueDate = domain.ReservePending, &due
	d.ReserveCategoryID, d.ReserveScheduledPaymentID = in.ReserveCategoryID, in.ReserveScheduledPaymentID
	return nil
}

func (s *AccountService) SettleReserves(ctx context.Context, userID int64, date string) (int, error) {
	if err := domain.ValidateDate("date", date); err != nil {
		return 0, err
	}
	settled := 0
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		due, err := s.accounts.FindDeposits(ctx, userID, ports.DepositFilter{ReserveDueBy: date})
		if err != nil || len(due) == 0 {
			return err
		}
		me, err := s.people.GetMe(ctx, userID)
		if err != nil {
			return err
		}
		// Del más antiguo al más nuevo, para que los gastos queden en orden.
		for i := len(due) - 1; i >= 0; i-- {
			d := due[i]
			paid, err := s.scheduledAlreadyPaid(ctx, userID, d)
			if err != nil {
				return err
			}
			// Si el pago del cronograma ya se marcó pagado ese mes, el gasto ya
			// existe: el guardado solo deja de estar pendiente.
			if !paid {
				e := &domain.Expense{UserID: userID, ScheduledPaymentID: d.ReserveScheduledPaymentID, FromReserve: true}
				accountID := d.AccountID
				err := s.expenseService.apply(ctx, e, ports.ExpenseInput{
					Title: d.Title, AmountCents: d.AmountCents, Currency: d.Currency, Date: *d.ReserveDueDate,
					CategoryID: d.ReserveCategoryID, AccountID: &accountID, Note: d.Note,
					Splits: []ports.SplitInput{{PersonID: me.ID, AmountCents: d.AmountCents}},
				})
				if err != nil {
					return err
				}
				d.ReserveExpenseID = &e.ID
			}
			d.ReserveStatus = domain.ReserveUsed
			if err := s.accounts.SaveDeposit(ctx, &d); err != nil {
				return err
			}
			settled++
		}
		return nil
	})
	return settled, err
}

func (s *AccountService) SettleAllReserves(ctx context.Context, date string) (int, error) {
	if err := domain.ValidateDate("date", date); err != nil {
		return 0, err
	}
	users, err := s.accounts.UsersWithDueReserves(ctx, date)
	if err != nil {
		return 0, err
	}
	total := 0
	var failed []error
	for _, userID := range users {
		// Cada usuario va en su propia transacción: un fallo no frena a los demás.
		n, err := s.SettleReserves(ctx, userID, date)
		if err != nil {
			failed = append(failed, fmt.Errorf("usuario %d: %w", userID, err))
			continue
		}
		total += n
	}
	return total, errors.Join(failed...)
}

// scheduledAlreadyPaid indica si el pago del cronograma ligado al guardado
// ya tiene un gasto en el mes en que vence.
func (s *AccountService) scheduledAlreadyPaid(ctx context.Context, userID int64, d domain.AccountDeposit) (bool, error) {
	if d.ReserveScheduledPaymentID == nil {
		return false, nil
	}
	from, to, err := domain.MonthRange((*d.ReserveDueDate)[:7])
	if err != nil {
		return false, err
	}
	paid, err := s.expenses.Find(ctx, userID, ports.ExpenseFilter{From: from, To: to, OnlyScheduled: true})
	if err != nil {
		return false, err
	}
	for _, e := range paid {
		if *e.ScheduledPaymentID == *d.ReserveScheduledPaymentID {
			return true, nil
		}
	}
	return false, nil
}

func (s *AccountService) PayCard(ctx context.Context, userID, cardID int64, in ports.CardPaymentInput) (int64, error) {
	if err := requirePositive("amountCents", in.AmountCents); err != nil {
		return 0, err
	}
	if err := domain.ValidateDate("date", in.Date); err != nil {
		return 0, err
	}
	card, err := s.accounts.Get(ctx, userID, cardID)
	if err != nil {
		return 0, err
	}
	if !card.IsCredit() {
		return 0, domain.Invalid("accountId", "solo se pueden pagar tarjetas de crédito")
	}
	currency, err := card.CurrencyFor(in.Currency)
	if err != nil {
		return 0, err
	}

	d := &domain.AccountDeposit{
		UserID: userID, AccountID: card.ID, Kind: domain.DepositCardPayment,
		Title: "Pago de tarjeta", Source: "other",
		AmountCents: in.AmountCents, Currency: currency, Date: in.Date, Note: domain.CleanNote(in.Note),
	}
	if in.FromAccountID != nil {
		from, err := s.accounts.Get(ctx, userID, *in.FromAccountID)
		if err != nil {
			return 0, asInvalid(err, "fromAccountId", "la cuenta de origen no existe")
		}
		if from.IsCredit() {
			return 0, domain.Invalid("fromAccountId", "elige una cuenta que no sea tarjeta de crédito")
		}
		// La cuenta baja en su propia moneda: si coincide con la de la deuda
		// es el mismo monto; si no, hay que decir cuánto salió.
		out := in.AmountCents
		if from.Currency != currency {
			if in.FromAmountCents == nil || *in.FromAmountCents <= 0 {
				return 0, domain.Invalid("fromAmountCents", "indica cuánto salió de la cuenta")
			}
			out = *in.FromAmountCents
		}
		d.FromAccountID, d.FromAmountCents = &from.ID, &out
	}
	if err := s.accounts.SaveDeposit(ctx, d); err != nil {
		return 0, err
	}
	return d.ID, nil
}

func (s *AccountService) AddDeposit(ctx context.Context, userID, accountID int64, in ports.DepositInput) (int64, error) {
	account, err := s.accounts.Get(ctx, userID, accountID)
	if err != nil {
		return 0, err
	}
	if account.IsCredit() {
		return s.PayCard(ctx, userID, accountID, ports.CardPaymentInput{
			AmountCents: in.AmountCents, Date: in.Date, Note: in.Note,
		})
	}
	// La versión anterior de la app solo enviaba una nota: pasa a ser el nombre.
	title := "Depósito"
	if note := domain.CleanNote(in.Note); note != nil {
		title = *note
	}
	return s.SaveIncome(ctx, userID, nil, ports.IncomeInput{
		AccountID: accountID, Title: title, Source: "other", AmountCents: in.AmountCents, Date: in.Date,
	})
}

func (s *AccountService) DeleteDeposit(ctx context.Context, userID, id int64) error {
	return s.accounts.DeleteDeposit(ctx, userID, id)
}
