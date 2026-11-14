package services

import (
	"context"

	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
)

// catalog carga categorías, cuentas y personas del usuario para armar vistas.
// Son pocas filas por usuario, así que se unen en memoria.
type catalog struct {
	categories map[int64]*domain.Category
	accounts   map[int64]*domain.Account
	people     map[int64]*domain.Person
}

type catalogLoader struct {
	categories ports.CategoryRepository
	accounts   ports.AccountRepository
	people     ports.PersonRepository
}

func (l catalogLoader) load(ctx context.Context, userID int64) (*catalog, error) {
	cats, err := l.categories.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	accs, err := l.accounts.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	ppl, err := l.people.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &catalog{
		categories: byID(cats, func(c domain.Category) int64 { return c.ID }),
		accounts:   byID(accs, func(a domain.Account) int64 { return a.ID }),
		people:     byID(ppl, func(p domain.Person) int64 { return p.ID }),
	}, nil
}

func (c *catalog) expenseView(e domain.Expense) domain.ExpenseView {
	splits := make([]domain.SplitView, 0, len(e.Splits))
	for _, s := range e.Splits {
		p := c.people[s.PersonID]
		if p == nil {
			continue
		}
		splits = append(splits, domain.SplitView{ExpenseSplit: s, Person: *p})
	}
	return domain.ExpenseView{
		Expense:  e,
		Category: lookup(c.categories, e.CategoryID),
		Account:  lookup(c.accounts, e.AccountID),
		Splits:   splits,
	}
}

func (c *catalog) depositView(d domain.AccountDeposit) domain.DepositView {
	return domain.DepositView{
		AccountDeposit: d,
		Account:        c.accounts[d.AccountID],
		FromAccount:    lookup(c.accounts, d.FromAccountID),
	}
}

func (c *catalog) depositViews(list []domain.AccountDeposit) []domain.DepositView {
	out := make([]domain.DepositView, len(list))
	for i, d := range list {
		out[i] = c.depositView(d)
	}
	return out
}

func (c *catalog) expenseViews(list []domain.Expense) []domain.ExpenseView {
	out := make([]domain.ExpenseView, len(list))
	for i, e := range list {
		out[i] = c.expenseView(e)
	}
	return out
}
