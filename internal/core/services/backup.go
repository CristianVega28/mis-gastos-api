package services

import (
	"context"

	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
)

type BackupService struct {
	tx         ports.TxManager
	backups    ports.BackupRepository
	people     ports.PersonRepository
	categories ports.CategoryRepository
	accounts   ports.AccountRepository
	schedule   ports.ScheduleRepository
	expenses   ports.ExpenseRepository
	debts      ports.DebtRepository
}

var _ ports.BackupService = (*BackupService)(nil)

func NewBackupService(
	tx ports.TxManager,
	backups ports.BackupRepository,
	people ports.PersonRepository,
	categories ports.CategoryRepository,
	accounts ports.AccountRepository,
	schedule ports.ScheduleRepository,
	expenses ports.ExpenseRepository,
	debts ports.DebtRepository,
) *BackupService {
	return &BackupService{
		tx: tx, backups: backups, people: people, categories: categories,
		accounts: accounts, schedule: schedule, expenses: expenses, debts: debts,
	}
}

func (s *BackupService) Export(ctx context.Context, userID int64) (*domain.Backup, error) {
	return s.backups.Export(ctx, userID)
}

// idMap traduce los IDs del respaldo a los IDs nuevos.
type idMap map[int64]int64

// ref traduce una referencia opcional; si apunta a algo que no vino en el respaldo queda en nil.
func (m idMap) ref(id *int64) *int64 {
	if id == nil {
		return nil
	}
	if v, ok := m[*id]; ok {
		return &v
	}
	return nil
}

func (s *BackupService) Import(ctx context.Context, userID int64, b *domain.Backup) error {
	return s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.backups.DeleteAllData(ctx, userID); err != nil {
			return err
		}

		people, hasMe := idMap{}, false
		for _, p := range b.People {
			old := p.ID
			p.ID, p.UserID = 0, userID
			// Solo puede haber un "Yo".
			p.IsMe = p.IsMe && !hasMe
			hasMe = hasMe || p.IsMe
			if err := s.people.Save(ctx, &p); err != nil {
				return err
			}
			people[old] = p.ID
		}
		if !hasMe {
			if err := s.people.Save(ctx, &domain.Person{UserID: userID, Name: "Yo", Color: meColor, IsMe: true}); err != nil {
				return err
			}
		}

		categories := idMap{}
		for _, c := range b.Categories {
			old := c.ID
			c.ID, c.UserID = 0, userID
			if err := s.categories.Save(ctx, &c); err != nil {
				return err
			}
			categories[old] = c.ID
		}

		accounts := idMap{}
		for _, a := range b.Accounts {
			old := a.ID
			a.ID, a.UserID = 0, userID
			if err := s.accounts.Save(ctx, &a); err != nil {
				return err
			}
			accounts[old] = a.ID
		}
		schedule := idMap{}
		for _, p := range b.ScheduledPayments {
			old := p.ID
			p.ID, p.UserID = 0, userID
			p.CategoryID, p.AccountID = categories.ref(p.CategoryID), accounts.ref(p.AccountID)
			if err := s.schedule.Save(ctx, &p); err != nil {
				return err
			}
			schedule[old] = p.ID
		}

		splitsByExpense := map[int64][]domain.ExpenseSplit{}
		for _, sp := range b.ExpenseSplits {
			personID, ok := people[sp.PersonID]
			if !ok {
				continue
			}
			sp.ID, sp.UserID, sp.PersonID = 0, userID, personID
			splitsByExpense[sp.ExpenseID] = append(splitsByExpense[sp.ExpenseID], sp)
		}
		expenseIDs := idMap{}
		for _, e := range b.Expenses {
			old := e.ID
			e.ID, e.UserID = 0, userID
			e.CategoryID, e.AccountID = categories.ref(e.CategoryID), accounts.ref(e.AccountID)
			e.ScheduledPaymentID = schedule.ref(e.ScheduledPaymentID)
			e.Splits = splitsByExpense[old]
			if err := s.expenses.Save(ctx, &e); err != nil {
				return err
			}
			expenseIDs[old] = e.ID
		}

		// Los ingresos van después de los gastos y del cronograma: un ingreso
		// guardado puede apuntar a ambos.
		for _, d := range b.AccountDeposits {
			accountID, ok := accounts[d.AccountID]
			if !ok {
				continue
			}
			d.ID, d.UserID, d.AccountID = 0, userID, accountID
			// Si la cuenta origen no vino en el respaldo, el pago queda sin origen.
			if d.FromAccountID = accounts.ref(d.FromAccountID); d.FromAccountID == nil {
				d.FromAmountCents = nil
			}
			d.ReserveCategoryID = categories.ref(d.ReserveCategoryID)
			d.ReserveScheduledPaymentID = schedule.ref(d.ReserveScheduledPaymentID)
			d.ReserveExpenseID = expenseIDs.ref(d.ReserveExpenseID)
			if err := s.accounts.SaveDeposit(ctx, &d); err != nil {
				return err
			}
		}

		debts := idMap{}
		for _, d := range b.Debts {
			personID, ok := people[d.PersonID]
			if !ok {
				continue
			}
			old := d.ID
			d.ID, d.UserID, d.PersonID = 0, userID, personID
			if err := s.debts.Save(ctx, &d); err != nil {
				return err
			}
			debts[old] = d.ID
		}
		for _, p := range b.DebtPayments {
			debtID, ok := debts[p.DebtID]
			if !ok {
				continue
			}
			p.ID, p.UserID, p.DebtID = 0, userID, debtID
			if err := s.debts.AddPayment(ctx, &p); err != nil {
				return err
			}
		}
		return nil
	})
}
