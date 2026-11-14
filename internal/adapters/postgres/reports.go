package postgres

import (
	"context"

	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
)

// Consultas de lectura en SQL directo: agregados que en GORM quedarían ilegibles.
// Las fechas se devuelven con to_char para no depender de zonas horarias.

type ReportRepo struct{ *Store }

var _ ports.ReportRepository = ReportRepo{}

func (r ReportRepo) AccountSummaries(ctx context.Context, userID int64, from, to string, accountID *int64) ([]domain.AccountSummary, error) {
	q := `
SELECT a.id, a.name, a.type, a.color, a.currency, a.initial_balance_cents, a.initial_balance_usd_cents,
  -- Saldo en la moneda de la cuenta: lo que entró, menos lo gastado, menos
  -- los pagos de tarjeta que salieron de ella.
  (a.initial_balance_cents
    + COALESCE((SELECT SUM(d.amount_cents) FROM account_deposits d
                WHERE d.account_id = a.id AND d.currency = a.currency), 0)
    - COALESCE((SELECT SUM(e.amount_cents) FROM expenses e
                WHERE e.account_id = a.id AND e.currency = a.currency), 0)
    - COALESCE((SELECT SUM(d.from_amount_cents) FROM account_deposits d
                WHERE d.from_account_id = a.id), 0))::bigint AS balance,
  -- Las tarjetas (currency = PEN) llevan además un saldo en dólares.
  (CASE WHEN a.type = 'credit' THEN a.initial_balance_usd_cents
    + COALESCE((SELECT SUM(d.amount_cents) FROM account_deposits d
                WHERE d.account_id = a.id AND d.currency = 'USD'), 0)
    - COALESCE((SELECT SUM(e.amount_cents) FROM expenses e
                WHERE e.account_id = a.id AND e.currency = 'USD'), 0)
   ELSE 0 END)::bigint AS balance_usd,
  COALESCE((SELECT SUM(e.amount_cents) FROM expenses e
            WHERE e.account_id = a.id AND e.currency = a.currency
              AND e.date BETWEEN @from AND @to), 0)::bigint AS month_spent,
  (CASE WHEN a.type = 'credit' THEN
    COALESCE((SELECT SUM(e.amount_cents) FROM expenses e
              WHERE e.account_id = a.id AND e.currency = 'USD'
                AND e.date BETWEEN @from AND @to), 0)
   ELSE 0 END)::bigint AS month_spent_usd,
  -- Guardado para pagos que aún no salen: sigue en el saldo, pero no está disponible.
  COALESCE((SELECT SUM(d.amount_cents) FROM account_deposits d
            WHERE d.account_id = a.id AND d.reserve_status = 'pending'), 0)::bigint AS reserved,
  (SELECT MAX(e.id) FROM expenses e WHERE e.account_id = a.id) AS last_expense_id,
  (EXISTS (SELECT 1 FROM expenses e WHERE e.account_id = a.id)
    OR EXISTS (SELECT 1 FROM account_deposits d
               WHERE d.account_id = a.id OR d.from_account_id = a.id)) AS has_movements
FROM accounts a
WHERE a.user_id = @user AND (CAST(@account AS bigint) IS NULL OR a.id = @account)
ORDER BY a.id`
	var out []domain.AccountSummary
	err := r.conn(ctx).Raw(q, map[string]any{"user": userID, "from": from, "to": to, "account": accountID}).Scan(&out).Error
	return orEmpty(out), err
}

func (r ReportRepo) MonthlyTotals(ctx context.Context, userID int64, from, to string, currency domain.Currency) ([]domain.MonthTotal, error) {
	var out []domain.MonthTotal
	err := r.conn(ctx).Raw(`
SELECT to_char(date, 'YYYY-MM') AS month, SUM(amount_cents)::bigint AS total
FROM expenses
WHERE user_id = ? AND date BETWEEN ? AND ? AND currency = ?
GROUP BY 1`, userID, from, to, string(currency)).Scan(&out).Error
	return orEmpty(out), err
}

func (r ReportRepo) CategoryBreakdown(ctx context.Context, userID int64, from, to string, currency domain.Currency) ([]domain.CategoryTotal, error) {
	var out []domain.CategoryTotal
	err := r.conn(ctx).Raw(`
SELECT c.id, COALESCE(c.name, 'Sin categoría') AS name, COALESCE(c.color, '#64748B') AS color, c.icon,
  SUM(e.amount_cents)::bigint AS total
FROM expenses e
LEFT JOIN categories c ON c.id = e.category_id
WHERE e.user_id = ? AND e.date BETWEEN ? AND ? AND e.currency = ?
GROUP BY c.id
ORDER BY total DESC`, userID, from, to, string(currency)).Scan(&out).Error
	return orEmpty(out), err
}

func (r ReportRepo) PeopleMonthSummary(ctx context.Context, userID int64, from, to string, currency domain.Currency) ([]domain.PersonMonthSummary, error) {
	var out []domain.PersonMonthSummary
	err := r.conn(ctx).Raw(`
SELECT p.id, p.name, p.color, p.is_me,
  SUM(s.amount_cents)::bigint AS assigned,
  SUM(CASE WHEN s.paid THEN 0 ELSE s.amount_cents END)::bigint AS pending
FROM expense_splits s
JOIN expenses e ON e.id = s.expense_id
JOIN people p ON p.id = s.person_id
WHERE e.user_id = ? AND e.date BETWEEN ? AND ? AND e.currency = ?
GROUP BY p.id
ORDER BY assigned DESC`, userID, from, to, string(currency)).Scan(&out).Error
	return orEmpty(out), err
}

func (r ReportRepo) PendingSplitsByPerson(ctx context.Context, userID int64) (map[int64]map[domain.Currency]int64, error) {
	var rows []struct {
		PersonID int64
		Currency domain.Currency
		Pending  int64
	}
	err := r.conn(ctx).Raw(`
SELECT s.person_id, e.currency, SUM(s.amount_cents)::bigint AS pending
FROM expense_splits s
JOIN expenses e ON e.id = s.expense_id
WHERE s.user_id = ? AND NOT s.paid
GROUP BY s.person_id, e.currency`, userID).Scan(&rows).Error
	out := make(map[int64]map[domain.Currency]int64, len(rows))
	for _, row := range rows {
		if out[row.PersonID] == nil {
			out[row.PersonID] = map[domain.Currency]int64{}
		}
		out[row.PersonID][row.Currency] = row.Pending
	}
	return out, err
}

func (r ReportRepo) DebtRemainingByPerson(ctx context.Context, userID int64) (map[int64]map[domain.DebtDirection]int64, error) {
	var rows []struct {
		PersonID  int64
		Direction domain.DebtDirection
		Remaining int64
	}
	err := r.conn(ctx).Raw(`
SELECT d.person_id, d.direction,
  SUM(GREATEST(d.amount_cents - COALESCE(
    (SELECT SUM(p.amount_cents) FROM debt_payments p WHERE p.debt_id = d.id), 0), 0))::bigint AS remaining
FROM debts d
WHERE d.user_id = ?
GROUP BY d.person_id, d.direction`, userID).Scan(&rows).Error
	out := make(map[int64]map[domain.DebtDirection]int64)
	for _, row := range rows {
		if out[row.PersonID] == nil {
			out[row.PersonID] = map[domain.DebtDirection]int64{}
		}
		out[row.PersonID][row.Direction] = row.Remaining
	}
	return out, err
}

func (r ReportRepo) PersonSplits(ctx context.Context, userID, personID int64) ([]domain.PersonSplitRow, error) {
	var out []domain.PersonSplitRow
	err := r.conn(ctx).Raw(`
SELECT s.id, s.amount_cents, s.paid, e.id AS expense_id, e.title, e.currency, to_char(e.date, 'YYYY-MM-DD') AS date,
  e.amount_cents AS total_cents, c.icon AS category_icon, c.color AS category_color
FROM expense_splits s
JOIN expenses e ON e.id = s.expense_id
LEFT JOIN categories c ON c.id = e.category_id
WHERE s.user_id = ? AND s.person_id = ?
ORDER BY s.paid ASC, e.date DESC`, userID, personID).Scan(&out).Error
	return orEmpty(out), err
}

func (r ReportRepo) Debts(ctx context.Context, userID int64, personID *int64) ([]domain.DebtWithPerson, error) {
	var out []domain.DebtWithPerson
	err := r.conn(ctx).Raw(`
SELECT d.id, d.description, d.direction, d.amount_cents,
  to_char(d.date, 'YYYY-MM-DD') AS date, to_char(d.due_date, 'YYYY-MM-DD') AS due_date,
  COALESCE((SELECT SUM(p.amount_cents) FROM debt_payments p WHERE p.debt_id = d.id), 0)::bigint AS paid_cents,
  pe.id AS person_id, pe.name AS person_name, pe.color AS person_color
FROM debts d
JOIN people pe ON pe.id = d.person_id
WHERE d.user_id = @user AND (CAST(@person AS bigint) IS NULL OR d.person_id = @person)
ORDER BY d.due_date IS NULL, d.due_date ASC, d.date DESC`,
		map[string]any{"user": userID, "person": personID}).Scan(&out).Error
	return orEmpty(out), err
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
