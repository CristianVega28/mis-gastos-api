package services

import (
	"context"

	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
)

type StatsService struct {
	reports ports.ReportRepository
}

var _ ports.StatsService = (*StatsService)(nil)

func NewStatsService(reports ports.ReportRepository) *StatsService {
	return &StatsService{reports: reports}
}

// MonthlyTotals devuelve los totales de los últimos `count` meses terminando en `month`,
// incluyendo los meses sin gastos.
func (s *StatsService) MonthlyTotals(ctx context.Context, userID int64, month string, count int) ([]domain.MonthTotal, error) {
	if count < 1 || count > 24 {
		return nil, domain.Invalid("count", "debe estar entre 1 y 24")
	}
	first, err := domain.ShiftMonth(month, -(count - 1))
	if err != nil {
		return nil, err
	}
	from, _, _ := domain.MonthRange(first)
	_, to, _ := domain.MonthRange(month)
	rows, err := s.reports.MonthlyTotals(ctx, userID, from, to)
	if err != nil {
		return nil, err
	}
	totals := make(map[string]int64, len(rows))
	for _, r := range rows {
		totals[r.Month] = r.Total
	}
	out := make([]domain.MonthTotal, count)
	for i := range out {
		key, _ := domain.ShiftMonth(first, i)
		out[i] = domain.MonthTotal{Month: key, Total: totals[key]}
	}
	return out, nil
}

func (s *StatsService) Categories(ctx context.Context, userID int64, month string) ([]domain.CategoryTotal, error) {
	from, to, err := domain.MonthRange(month)
	if err != nil {
		return nil, err
	}
	return s.reports.CategoryBreakdown(ctx, userID, from, to)
}

func (s *StatsService) People(ctx context.Context, userID int64, month string) ([]domain.PersonMonthSummary, error) {
	from, to, err := domain.MonthRange(month)
	if err != nil {
		return nil, err
	}
	return s.reports.PeopleMonthSummary(ctx, userID, from, to)
}
