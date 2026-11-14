package services

import (
	"context"
	"strconv"
	"strings"

	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
)

type ExpenseService struct {
	tx       ports.TxManager
	expenses ports.ExpenseRepository
	people   ports.PersonRepository
	refs     refs
	catalog  catalogLoader
}

var _ ports.ExpenseService = (*ExpenseService)(nil)

func NewExpenseService(
	tx ports.TxManager,
	expenses ports.ExpenseRepository,
	people ports.PersonRepository,
	categories ports.CategoryRepository,
	accounts ports.AccountRepository,
) *ExpenseService {
	return &ExpenseService{
		tx: tx, expenses: expenses, people: people,
		refs:    refs{categories: categories, accounts: accounts},
		catalog: catalogLoader{categories: categories, accounts: accounts, people: people},
	}
}

func (s *ExpenseService) Month(ctx context.Context, userID int64, month string) ([]domain.ExpenseView, error) {
	from, to, err := domain.MonthRange(month)
	if err != nil {
		return nil, err
	}
	list, err := s.expenses.Find(ctx, userID, ports.ExpenseFilter{From: from, To: to})
	if err != nil {
		return nil, err
	}
	cat, err := s.catalog.load(ctx, userID)
	if err != nil {
		return nil, err
	}
	return cat.expenseViews(list), nil
}

func (s *ExpenseService) Get(ctx context.Context, userID, id int64) (*domain.ExpenseView, error) {
	e, err := s.expenses.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	cat, err := s.catalog.load(ctx, userID)
	if err != nil {
		return nil, err
	}
	v := cat.expenseView(*e)
	return &v, nil
}

func (s *ExpenseService) Save(ctx context.Context, userID int64, id *int64, in ports.ExpenseInput) (int64, error) {
	var saved int64
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		e := &domain.Expense{UserID: userID}
		if id != nil {
			var err error
			if e, err = s.expenses.Get(ctx, userID, *id); err != nil {
				return err
			}
		}
		if err := s.apply(ctx, e, in); err != nil {
			return err
		}
		saved = e.ID
		return nil
	})
	return saved, err
}

// apply valida la entrada, la vuelca en e (nuevo o existente) y lo guarda.
// Debe llamarse dentro de una transacción.
func (s *ExpenseService) apply(ctx context.Context, e *domain.Expense, in ports.ExpenseInput) error {
	userID := e.UserID
	title, err := requireText("title", in.Title, "ponle un nombre al gasto")
	if err != nil {
		return err
	}
	if err := requirePositive("amountCents", in.AmountCents); err != nil {
		return err
	}
	if err := domain.ValidateDate("date", in.Date); err != nil {
		return err
	}
	account, err := s.refs.resolve(ctx, userID, in.CategoryID, in.AccountID)
	if err != nil {
		return err
	}
	// La moneda la decide la cuenta; solo se elige sin cuenta o con tarjeta.
	// Si no viene (al editar, o desde una app antigua) se conserva la del gasto.
	currency := in.Currency
	if currency == "" {
		currency = e.Currency
	}
	if account != nil {
		if currency, err = account.CurrencyFor(currency); err != nil {
			return err
		}
	} else if currency == "" {
		currency = domain.CurrencyPEN
	} else if !currency.Valid() {
		return domain.Invalid("currency", "moneda inválida")
	}

	people, err := s.people.List(ctx, userID)
	if err != nil {
		return err
	}
	byPerson := byID(people, func(p domain.Person) int64 { return p.ID })

	// Conserva el estado "pagado" de quienes ya estaban en el reparto.
	previous := make(map[int64]domain.ExpenseSplit, len(e.Splits))
	for _, sp := range e.Splits {
		previous[sp.PersonID] = sp
	}

	var splits []domain.ExpenseSplit
	var sum int64
	for _, sp := range in.Splits {
		if sp.AmountCents <= 0 {
			continue
		}
		p := byPerson[sp.PersonID]
		if p == nil {
			return domain.Invalid("splits", "una de las personas no existe")
		}
		split := domain.ExpenseSplit{UserID: userID, PersonID: p.ID, AmountCents: sp.AmountCents}
		if p.IsMe {
			// Mi propia parte se considera pagada: la pagué yo.
			date := in.Date
			split.Paid, split.PaidAt = true, &date
		} else if prev, ok := previous[p.ID]; ok {
			split.Paid, split.PaidAt = prev.Paid, prev.PaidAt
		}
		splits = append(splits, split)
		sum += sp.AmountCents
	}
	if len(splits) > 0 && sum != in.AmountCents {
		return domain.Invalid("splits", "la suma de las partes debe ser igual al total")
	}

	e.Title, e.AmountCents, e.Currency, e.Date = title, in.AmountCents, currency, in.Date
	e.CategoryID, e.AccountID = in.CategoryID, in.AccountID
	e.Note, e.IsRecurring = domain.CleanNote(in.Note), in.IsRecurring
	e.Splits = splits
	return s.expenses.Save(ctx, e)
}

func (s *ExpenseService) Delete(ctx context.Context, userID, id int64) error {
	return s.expenses.Delete(ctx, userID, id)
}

func (s *ExpenseService) CopyRecurring(ctx context.Context, userID int64, fromMonth, toMonth string) (int, error) {
	fromStart, fromEnd, err := domain.MonthRange(fromMonth)
	if err != nil {
		return 0, err
	}
	toStart, toEnd, err := domain.MonthRange(toMonth)
	if err != nil {
		return 0, err
	}

	created := 0
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		source, err := s.expenses.Find(ctx, userID, ports.ExpenseFilter{From: fromStart, To: fromEnd, OnlyRecurring: true})
		if err != nil {
			return err
		}
		target, err := s.expenses.Find(ctx, userID, ports.ExpenseFilter{From: toStart, To: toEnd, OnlyRecurring: true})
		if err != nil {
			return err
		}
		existing := make(map[string]bool, len(target))
		for _, e := range target {
			existing[strings.ToLower(e.Title)] = true
		}

		for _, src := range source {
			if existing[strings.ToLower(src.Title)] {
				continue
			}
			day, _ := strconv.Atoi(src.Date[8:10])
			date, err := domain.DayInMonth(day, toMonth)
			if err != nil {
				return err
			}
			in := ports.ExpenseInput{
				Title: src.Title, AmountCents: src.AmountCents, Currency: src.Currency, Date: date,
				CategoryID: src.CategoryID, AccountID: src.AccountID, Note: src.Note, IsRecurring: true,
			}
			var sum int64
			for _, sp := range src.Splits {
				in.Splits = append(in.Splits, ports.SplitInput{PersonID: sp.PersonID, AmountCents: sp.AmountCents})
				sum += sp.AmountCents
			}
			// Si se borró a alguien del reparto ya no cuadra: se copia sin reparto.
			if sum != src.AmountCents {
				in.Splits = nil
			}
			// Los demás quedan sin pagar en el mes nuevo; "Yo" queda pagado.
			if err := s.apply(ctx, &domain.Expense{UserID: userID}, in); err != nil {
				return err
			}
			created++
		}
		return nil
	})
	return created, err
}
