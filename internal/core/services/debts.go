package services

import (
	"context"

	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
)

type DebtService struct {
	tx      ports.TxManager
	debts   ports.DebtRepository
	people  ports.PersonRepository
	reports ports.ReportRepository
}

var _ ports.DebtService = (*DebtService)(nil)

func NewDebtService(tx ports.TxManager, debts ports.DebtRepository, people ports.PersonRepository, reports ports.ReportRepository) *DebtService {
	return &DebtService{tx: tx, debts: debts, people: people, reports: reports}
}

func (s *DebtService) List(ctx context.Context, userID int64) ([]domain.DebtWithPerson, error) {
	return s.reports.Debts(ctx, userID, nil)
}

func (s *DebtService) Detail(ctx context.Context, userID, id int64) (*domain.DebtDetail, error) {
	d, err := s.debts.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	person, err := s.people.Get(ctx, userID, d.PersonID)
	if err != nil {
		return nil, err
	}
	payments, err := s.debts.ListPayments(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	return &domain.DebtDetail{Debt: *d, Person: *person, Payments: payments}, nil
}

func (s *DebtService) Save(ctx context.Context, userID int64, id *int64, in ports.DebtInput) (int64, error) {
	description, err := requireText("description", in.Description, "describe la deuda")
	if err != nil {
		return 0, err
	}
	if !in.Direction.Valid() {
		return 0, domain.Invalid("direction", "dirección inválida")
	}
	if err := requirePositive("amountCents", in.AmountCents); err != nil {
		return 0, err
	}
	if err := domain.ValidateDate("date", in.Date); err != nil {
		return 0, err
	}
	if err := domain.ValidateOptionalDate("dueDate", in.DueDate); err != nil {
		return 0, err
	}
	if _, err := s.people.Get(ctx, userID, in.PersonID); err != nil {
		return 0, asInvalid(err, "personId", "la persona no existe")
	}

	d := &domain.Debt{UserID: userID}
	if id != nil {
		if d, err = s.debts.Get(ctx, userID, *id); err != nil {
			return 0, err
		}
	}
	d.PersonID, d.Direction, d.Description = in.PersonID, in.Direction, description
	d.AmountCents, d.Date, d.DueDate = in.AmountCents, in.Date, in.DueDate
	if err := s.debts.Save(ctx, d); err != nil {
		return 0, err
	}
	return d.ID, nil
}

func (s *DebtService) Delete(ctx context.Context, userID, id int64) error {
	return s.debts.Delete(ctx, userID, id)
}

func (s *DebtService) AddPayment(ctx context.Context, userID, debtID int64, in ports.DepositInput) (int64, error) {
	if err := requirePositive("amountCents", in.AmountCents); err != nil {
		return 0, err
	}
	if err := domain.ValidateDate("date", in.Date); err != nil {
		return 0, err
	}
	if _, err := s.debts.Get(ctx, userID, debtID); err != nil {
		return 0, err
	}
	p := &domain.DebtPayment{
		UserID: userID, DebtID: debtID, AmountCents: in.AmountCents, Date: in.Date, Note: domain.CleanNote(in.Note),
	}
	if err := s.debts.AddPayment(ctx, p); err != nil {
		return 0, err
	}
	return p.ID, nil
}

func (s *DebtService) DeletePayment(ctx context.Context, userID, id int64) error {
	return s.debts.DeletePayment(ctx, userID, id)
}

func (s *DebtService) Settle(ctx context.Context, userID, debtID int64, date string) error {
	if err := domain.ValidateDate("date", date); err != nil {
		return err
	}
	return s.tx.WithinTx(ctx, func(ctx context.Context) error {
		d, err := s.debts.Get(ctx, userID, debtID)
		if err != nil {
			return err
		}
		payments, err := s.debts.ListPayments(ctx, userID, debtID)
		if err != nil {
			return err
		}
		remaining := d.AmountCents
		for _, p := range payments {
			remaining -= p.AmountCents
		}
		if remaining <= 0 {
			return nil
		}
		note := "Pago total"
		return s.debts.AddPayment(ctx, &domain.DebtPayment{
			UserID: userID, DebtID: debtID, AmountCents: remaining, Date: date, Note: &note,
		})
	})
}
