package services

import (
	"context"

	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
)

type PeopleService struct {
	people   ports.PersonRepository
	expenses ports.ExpenseRepository
	reports  ports.ReportRepository
}

var _ ports.PeopleService = (*PeopleService)(nil)

func NewPeopleService(people ports.PersonRepository, expenses ports.ExpenseRepository, reports ports.ReportRepository) *PeopleService {
	return &PeopleService{people: people, expenses: expenses, reports: reports}
}

func (s *PeopleService) List(ctx context.Context, userID int64) ([]domain.Person, error) {
	return s.people.List(ctx, userID)
}

func (s *PeopleService) Balances(ctx context.Context, userID int64) ([]domain.PersonBalance, error) {
	people, err := s.people.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	pending, err := s.reports.PendingSplitsByPerson(ctx, userID)
	if err != nil {
		return nil, err
	}
	debts, err := s.reports.DebtRemainingByPerson(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.PersonBalance, len(people))
	for i, p := range people {
		b := domain.PersonBalance{
			ID: p.ID, Name: p.Name, Color: p.Color, Phone: p.Phone, IsMe: p.IsMe,
			OwesMe: debts[p.ID][domain.OwedToMe],
			IOwe:   debts[p.ID][domain.IOwe],
		}
		// Lo que "Yo" tengo asignado no es una deuda con nadie.
		if !p.IsMe {
			b.PendingSplits = pending[p.ID][domain.CurrencyPEN]
			b.PendingSplitsUsd = pending[p.ID][domain.CurrencyUSD]
		}
		out[i] = b
	}
	return out, nil
}

func (s *PeopleService) Detail(ctx context.Context, userID, id int64) (*domain.PersonDetail, error) {
	person, err := s.people.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	splits, err := s.reports.PersonSplits(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	debts, err := s.reports.Debts(ctx, userID, &id)
	if err != nil {
		return nil, err
	}
	rows := make([]domain.DebtRow, len(debts))
	for i, d := range debts {
		rows[i] = d.DebtRow
	}
	return &domain.PersonDetail{Person: *person, Splits: splits, Debts: rows}, nil
}

func (s *PeopleService) Save(ctx context.Context, userID int64, id *int64, in ports.PersonInput) (int64, error) {
	name, err := requireText("name", in.Name, "escribe un nombre")
	if err != nil {
		return 0, err
	}
	p := &domain.Person{UserID: userID}
	if id != nil {
		if p, err = s.people.Get(ctx, userID, *id); err != nil {
			return 0, err
		}
	}
	p.Name, p.Color, p.Phone = name, in.Color, domain.CleanNote(in.Phone)
	if err := s.people.Save(ctx, p); err != nil {
		return 0, err
	}
	return p.ID, nil
}

func (s *PeopleService) Delete(ctx context.Context, userID, id int64) error {
	p, err := s.people.Get(ctx, userID, id)
	if err != nil {
		return err
	}
	if p.IsMe {
		return domain.Invalid("id", "no se puede eliminar a \"Yo\"")
	}
	return s.people.Delete(ctx, userID, id)
}

func (s *PeopleService) SetSplitPaid(ctx context.Context, userID, splitID int64, paid bool, date string) error {
	var paidAt *string
	if paid {
		if err := domain.ValidateDate("date", date); err != nil {
			return err
		}
		paidAt = &date
	}
	return s.expenses.SetSplitPaid(ctx, userID, splitID, paid, paidAt)
}

func (s *PeopleService) MarkAllSplitsPaid(ctx context.Context, userID, personID int64, date string) error {
	if err := domain.ValidateDate("date", date); err != nil {
		return err
	}
	if _, err := s.people.Get(ctx, userID, personID); err != nil {
		return err
	}
	return s.expenses.MarkAllSplitsPaid(ctx, userID, personID, date)
}
