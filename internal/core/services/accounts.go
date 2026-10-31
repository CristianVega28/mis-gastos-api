package services

import (
	"context"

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
	accounts ports.AccountRepository
	expenses ports.ExpenseRepository
	reports  ports.ReportRepository
	catalog  catalogLoader
}

var _ ports.AccountService = (*AccountService)(nil)

func NewAccountService(
	accounts ports.AccountRepository,
	expenses ports.ExpenseRepository,
	reports ports.ReportRepository,
	categories ports.CategoryRepository,
	people ports.PersonRepository,
) *AccountService {
	return &AccountService{
		accounts: accounts, expenses: expenses, reports: reports,
		catalog: catalogLoader{categories: categories, accounts: accounts, people: people},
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
	deposits, err := s.accounts.ListDeposits(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	cat, err := s.catalog.load(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &domain.AccountDetail{Account: summaries[0], Expenses: cat.expenseViews(expenses), Deposits: deposits}, nil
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
	a.Name, a.Type, a.Color, a.InitialBalanceCents = name, in.Type, in.Color, in.InitialBalanceCents
	if err := s.accounts.Save(ctx, a); err != nil {
		return 0, err
	}
	return a.ID, nil
}

func (s *AccountService) Delete(ctx context.Context, userID, id int64) error {
	return s.accounts.Delete(ctx, userID, id)
}

func (s *AccountService) AddDeposit(ctx context.Context, userID, accountID int64, in ports.DepositInput) (int64, error) {
	if err := requirePositive("amountCents", in.AmountCents); err != nil {
		return 0, err
	}
	if err := domain.ValidateDate("date", in.Date); err != nil {
		return 0, err
	}
	if _, err := s.accounts.Get(ctx, userID, accountID); err != nil {
		return 0, err
	}
	d := &domain.AccountDeposit{
		UserID: userID, AccountID: accountID, AmountCents: in.AmountCents, Date: in.Date, Note: domain.CleanNote(in.Note),
	}
	if err := s.accounts.AddDeposit(ctx, d); err != nil {
		return 0, err
	}
	return d.ID, nil
}

func (s *AccountService) DeleteDeposit(ctx context.Context, userID, id int64) error {
	return s.accounts.DeleteDeposit(ctx, userID, id)
}
