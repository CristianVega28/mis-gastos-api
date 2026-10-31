package services

import (
	"context"

	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
)

type ScheduleService struct {
	tx       ports.TxManager
	schedule ports.ScheduleRepository
	expenses ports.ExpenseRepository
	people   ports.PersonRepository
	// Para registrar el pago con las mismas reglas que un gasto normal.
	expenseService *ExpenseService
	refs           refs
	catalog        catalogLoader
}

var _ ports.ScheduleService = (*ScheduleService)(nil)

func NewScheduleService(
	tx ports.TxManager,
	schedule ports.ScheduleRepository,
	expenseService *ExpenseService,
) *ScheduleService {
	return &ScheduleService{
		tx: tx, schedule: schedule,
		expenses: expenseService.expenses, people: expenseService.people,
		expenseService: expenseService,
		refs:           expenseService.refs,
		catalog:        expenseService.catalog,
	}
}

func (s *ScheduleService) List(ctx context.Context, userID int64) ([]domain.ScheduledPayment, error) {
	return s.schedule.List(ctx, userID)
}

func (s *ScheduleService) Month(ctx context.Context, userID int64, month string) ([]domain.ScheduleItem, error) {
	from, to, err := domain.MonthRange(month)
	if err != nil {
		return nil, err
	}
	payments, err := s.schedule.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	paidExpenses, err := s.expenses.Find(ctx, userID, ports.ExpenseFilter{From: from, To: to, OnlyScheduled: true})
	if err != nil {
		return nil, err
	}
	cat, err := s.catalog.load(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Find devuelve del más nuevo al más antiguo: se queda con el primer pago del mes.
	paid := make(map[int64]*domain.SchedulePaid)
	for i := len(paidExpenses) - 1; i >= 0; i-- {
		e := paidExpenses[i]
		if _, ok := paid[*e.ScheduledPaymentID]; !ok {
			paid[*e.ScheduledPaymentID] = &domain.SchedulePaid{ExpenseID: e.ID, Date: e.Date, AmountCents: e.AmountCents}
		}
	}

	items := make([]domain.ScheduleItem, 0, len(payments))
	for _, p := range payments {
		// Un pago aparece desde el mes en que se creó (o antes, si se marcó pagado ahí).
		if paid[p.ID] == nil && p.CreatedAt.Format(domain.MonthLayout) > month {
			continue
		}
		due, err := domain.DayInMonth(p.DayOfMonth, month)
		if err != nil {
			return nil, err
		}
		items = append(items, domain.ScheduleItem{
			ScheduledPayment: p,
			Category:         lookup(cat.categories, p.CategoryID),
			Account:          lookup(cat.accounts, p.AccountID),
			DueDate:          due,
			Paid:             paid[p.ID],
		})
	}
	return items, nil
}

func (s *ScheduleService) Save(ctx context.Context, userID int64, id *int64, in ports.ScheduledPaymentInput) (int64, error) {
	title, err := requireText("title", in.Title, "ponle un nombre al pago")
	if err != nil {
		return 0, err
	}
	if err := requirePositive("amountCents", in.AmountCents); err != nil {
		return 0, err
	}
	if in.DayOfMonth < 1 || in.DayOfMonth > 31 {
		return 0, domain.Invalid("dayOfMonth", "el día debe estar entre 1 y 31")
	}
	if err := s.refs.check(ctx, userID, in.CategoryID, in.AccountID); err != nil {
		return 0, err
	}

	p := &domain.ScheduledPayment{UserID: userID}
	if id != nil {
		if p, err = s.schedule.Get(ctx, userID, *id); err != nil {
			return 0, err
		}
	}
	p.Title, p.AmountCents, p.DayOfMonth = title, in.AmountCents, in.DayOfMonth
	p.CategoryID, p.AccountID, p.Note = in.CategoryID, in.AccountID, domain.CleanNote(in.Note)
	if err := s.schedule.Save(ctx, p); err != nil {
		return 0, err
	}
	return p.ID, nil
}

func (s *ScheduleService) Delete(ctx context.Context, userID, id int64) error {
	return s.schedule.Delete(ctx, userID, id)
}

func (s *ScheduleService) MarkPaid(ctx context.Context, userID, id int64, date string) (int64, error) {
	if err := domain.ValidateDate("date", date); err != nil {
		return 0, err
	}
	var expenseID int64
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		p, err := s.schedule.Get(ctx, userID, id)
		if err != nil {
			return err
		}
		me, err := s.people.GetMe(ctx, userID)
		if err != nil {
			return err
		}
		e := &domain.Expense{UserID: userID, ScheduledPaymentID: &p.ID}
		err = s.expenseService.apply(ctx, e, ports.ExpenseInput{
			Title: p.Title, AmountCents: p.AmountCents, Date: date,
			CategoryID: p.CategoryID, AccountID: p.AccountID, Note: p.Note,
			Splits: []ports.SplitInput{{PersonID: me.ID, AmountCents: p.AmountCents}},
		})
		expenseID = e.ID
		return err
	})
	return expenseID, err
}
