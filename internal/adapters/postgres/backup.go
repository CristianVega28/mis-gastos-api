package postgres

import (
	"context"

	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
)

type BackupRepo struct{ *Store }

var _ ports.BackupRepository = BackupRepo{}

func (r BackupRepo) DeleteAllData(ctx context.Context, userID int64) error {
	return r.WithinTx(ctx, func(ctx context.Context) error {
		db := r.conn(ctx)
		// De hijos a padres, para no depender del orden de las cascadas.
		for _, model := range []any{
			&DebtPayment{}, &Debt{}, &ExpenseSplit{}, &Expense{}, &ScheduledPayment{},
			&AccountDeposit{}, &Account{}, &Category{}, &Person{},
		} {
			if err := db.Where("user_id = ?", userID).Delete(model).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r BackupRepo) Export(ctx context.Context, userID int64) (*domain.Backup, error) {
	b := &domain.Backup{}
	err := r.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		if b.People, err = listAll(ctx, r.Store, userID, Person.domain); err != nil {
			return err
		}
		if b.Categories, err = listAll(ctx, r.Store, userID, Category.domain); err != nil {
			return err
		}
		if b.Accounts, err = listAll(ctx, r.Store, userID, Account.domain); err != nil {
			return err
		}
		if b.AccountDeposits, err = listAll(ctx, r.Store, userID, AccountDeposit.domain); err != nil {
			return err
		}
		if b.ScheduledPayments, err = listAll(ctx, r.Store, userID, ScheduledPayment.domain); err != nil {
			return err
		}
		if b.Expenses, err = listAll(ctx, r.Store, userID, Expense.domain); err != nil {
			return err
		}
		if b.ExpenseSplits, err = listAll(ctx, r.Store, userID, ExpenseSplit.domain); err != nil {
			return err
		}
		if b.Debts, err = listAll(ctx, r.Store, userID, Debt.domain); err != nil {
			return err
		}
		b.DebtPayments, err = listAll(ctx, r.Store, userID, DebtPayment.domain)
		return err
	})
	return b, err
}

func listAll[M any, D any](ctx context.Context, s *Store, userID int64, toDomain func(M) D) ([]D, error) {
	var rows []M
	if err := s.conn(ctx).Where("user_id = ?", userID).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	return mapAll(rows, toDomain), nil
}
