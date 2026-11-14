package postgres

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
)

// save inserta (ID 0) o actualiza el modelo sin tocar asociaciones.
func save[M any](db *gorm.DB, m *M) error {
	return db.Omit(clause.Associations).Save(m).Error
}

// ─── Usuarios ──────────────────────────────────────────────────────────────

type UserRepo struct{ *Store }

var _ ports.UserRepository = UserRepo{}

func (r UserRepo) Create(ctx context.Context, u *domain.User) error {
	m := User{Email: u.Email, Name: u.Name, PasswordHash: u.PasswordHash}
	if err := r.conn(ctx).Create(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return domain.ErrEmailTaken
		}
		return err
	}
	*u = m.domain()
	return nil
}

func (r UserRepo) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	var m User
	if err := r.conn(ctx).Where("email = ?", email).First(&m).Error; err != nil {
		return nil, notFound(err)
	}
	u := m.domain()
	return &u, nil
}

func (r UserRepo) FindByID(ctx context.Context, id int64) (*domain.User, error) {
	var m User
	if err := r.conn(ctx).First(&m, id).Error; err != nil {
		return nil, notFound(err)
	}
	u := m.domain()
	return &u, nil
}

// ─── Personas ──────────────────────────────────────────────────────────────

type PersonRepo struct{ *Store }

var _ ports.PersonRepository = PersonRepo{}

func (r PersonRepo) List(ctx context.Context, userID int64) ([]domain.Person, error) {
	var rows []Person
	err := r.conn(ctx).Where("user_id = ?", userID).Order("is_me DESC, lower(name) ASC").Find(&rows).Error
	return mapAll(rows, Person.domain), err
}

func (r PersonRepo) Get(ctx context.Context, userID, id int64) (*domain.Person, error) {
	var m Person
	if err := r.conn(ctx).Where("user_id = ? AND id = ?", userID, id).First(&m).Error; err != nil {
		return nil, notFound(err)
	}
	p := m.domain()
	return &p, nil
}

func (r PersonRepo) GetMe(ctx context.Context, userID int64) (*domain.Person, error) {
	var m Person
	if err := r.conn(ctx).Where("user_id = ? AND is_me", userID).First(&m).Error; err != nil {
		return nil, notFound(err)
	}
	p := m.domain()
	return &p, nil
}

func (r PersonRepo) Save(ctx context.Context, p *domain.Person) error {
	m := personModel(p)
	if err := save(r.conn(ctx), &m); err != nil {
		return err
	}
	*p = m.domain()
	return nil
}

func (r PersonRepo) Delete(ctx context.Context, userID, id int64) error {
	return deleted(r.conn(ctx).Where("user_id = ? AND id = ?", userID, id).Delete(&Person{}))
}

// ─── Categorías ────────────────────────────────────────────────────────────

type CategoryRepo struct{ *Store }

var _ ports.CategoryRepository = CategoryRepo{}

func (r CategoryRepo) List(ctx context.Context, userID int64) ([]domain.Category, error) {
	var rows []Category
	err := r.conn(ctx).Where("user_id = ?", userID).Order("id").Find(&rows).Error
	return mapAll(rows, Category.domain), err
}

func (r CategoryRepo) Get(ctx context.Context, userID, id int64) (*domain.Category, error) {
	var m Category
	if err := r.conn(ctx).Where("user_id = ? AND id = ?", userID, id).First(&m).Error; err != nil {
		return nil, notFound(err)
	}
	c := m.domain()
	return &c, nil
}

func (r CategoryRepo) Save(ctx context.Context, c *domain.Category) error {
	m := categoryModel(c)
	if err := save(r.conn(ctx), &m); err != nil {
		return err
	}
	*c = m.domain()
	return nil
}

func (r CategoryRepo) Delete(ctx context.Context, userID, id int64) error {
	return deleted(r.conn(ctx).Where("user_id = ? AND id = ?", userID, id).Delete(&Category{}))
}

// ─── Cuentas ───────────────────────────────────────────────────────────────

type AccountRepo struct{ *Store }

var _ ports.AccountRepository = AccountRepo{}

func (r AccountRepo) List(ctx context.Context, userID int64) ([]domain.Account, error) {
	var rows []Account
	err := r.conn(ctx).Where("user_id = ?", userID).Order("id").Find(&rows).Error
	return mapAll(rows, Account.domain), err
}

func (r AccountRepo) Get(ctx context.Context, userID, id int64) (*domain.Account, error) {
	var m Account
	if err := r.conn(ctx).Where("user_id = ? AND id = ?", userID, id).First(&m).Error; err != nil {
		return nil, notFound(err)
	}
	a := m.domain()
	return &a, nil
}

func (r AccountRepo) Save(ctx context.Context, a *domain.Account) error {
	m := accountModel(a)
	if err := save(r.conn(ctx), &m); err != nil {
		return err
	}
	*a = m.domain()
	return nil
}

// Delete: los ingresos se borran en cascada y los gastos quedan sin cuenta (ON DELETE SET NULL).
func (r AccountRepo) Delete(ctx context.Context, userID, id int64) error {
	return deleted(r.conn(ctx).Where("user_id = ? AND id = ?", userID, id).Delete(&Account{}))
}

func (r AccountRepo) UsersWithDueReserves(ctx context.Context, date string) ([]int64, error) {
	var ids []int64
	err := r.conn(ctx).Model(&AccountDeposit{}).
		Where("reserve_status = ? AND reserve_due_date <= ?", string(domain.ReservePending), date).
		Distinct().Order("user_id").Pluck("user_id", &ids).Error
	return ids, err
}

func (r AccountRepo) HasMovements(ctx context.Context, userID, id int64) (bool, error) {
	var has bool
	err := r.conn(ctx).Raw(`
SELECT EXISTS (SELECT 1 FROM expenses WHERE user_id = @user AND account_id = @id)
    OR EXISTS (SELECT 1 FROM account_deposits WHERE user_id = @user AND (account_id = @id OR from_account_id = @id))`,
		map[string]any{"user": userID, "id": id}).Scan(&has).Error
	return has, err
}

func (r AccountRepo) GetDeposit(ctx context.Context, userID, id int64) (*domain.AccountDeposit, error) {
	var m AccountDeposit
	if err := r.conn(ctx).Where("user_id = ? AND id = ?", userID, id).First(&m).Error; err != nil {
		return nil, notFound(err)
	}
	d := m.domain()
	return &d, nil
}

func (r AccountRepo) SaveDeposit(ctx context.Context, d *domain.AccountDeposit) error {
	m := depositModel(d)
	if err := save(r.conn(ctx), &m); err != nil {
		return err
	}
	*d = m.domain()
	return nil
}

func (r AccountRepo) DeleteDeposit(ctx context.Context, userID, id int64) error {
	return deleted(r.conn(ctx).Where("user_id = ? AND id = ?", userID, id).Delete(&AccountDeposit{}))
}

func (r AccountRepo) FindDeposits(ctx context.Context, userID int64, f ports.DepositFilter) ([]domain.AccountDeposit, error) {
	q := r.conn(ctx).Where("user_id = ?", userID)
	if f.AccountID != nil {
		q = q.Where("account_id = ?", *f.AccountID)
	}
	if f.FromAccountID != nil {
		q = q.Where("from_account_id = ?", *f.FromAccountID)
	}
	if f.Kind != "" {
		q = q.Where("kind = ?", string(f.Kind))
	}
	if f.From != "" {
		q = q.Where("date >= ?", f.From)
	}
	if f.To != "" {
		q = q.Where("date <= ?", f.To)
	}
	if f.ReserveDueBy != "" {
		q = q.Where("reserve_status = ? AND reserve_due_date <= ?", string(domain.ReservePending), f.ReserveDueBy)
	}
	var rows []AccountDeposit
	err := q.Order("date DESC, id DESC").Find(&rows).Error
	return mapAll(rows, AccountDeposit.domain), err
}

// ─── Gastos ────────────────────────────────────────────────────────────────

type ExpenseRepo struct{ *Store }

var _ ports.ExpenseRepository = ExpenseRepo{}

func (r ExpenseRepo) Get(ctx context.Context, userID, id int64) (*domain.Expense, error) {
	list, err := r.find(r.conn(ctx).Where("user_id = ? AND id = ?", userID, id))
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, domain.ErrNotFound
	}
	return &list[0], nil
}

func (r ExpenseRepo) Find(ctx context.Context, userID int64, f ports.ExpenseFilter) ([]domain.Expense, error) {
	q := r.conn(ctx).Where("user_id = ?", userID)
	if f.From != "" {
		q = q.Where("date >= ?", f.From)
	}
	if f.To != "" {
		q = q.Where("date <= ?", f.To)
	}
	if f.AccountID != nil {
		q = q.Where("account_id = ?", *f.AccountID)
	}
	if f.OnlyRecurring {
		q = q.Where("is_recurring")
	}
	if f.OnlyScheduled {
		q = q.Where("scheduled_payment_id IS NOT NULL")
	}
	return r.find(q)
}

// find carga los gastos de la consulta con sus repartos.
func (r ExpenseRepo) find(q *gorm.DB) ([]domain.Expense, error) {
	var rows []Expense
	if err := q.Order("date DESC, id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []domain.Expense{}, nil
	}
	ids := make([]int64, len(rows))
	for i, e := range rows {
		ids[i] = e.ID
	}
	var splits []ExpenseSplit
	if err := q.Session(&gorm.Session{NewDB: true}).Where("expense_id IN ?", ids).Order("id").Find(&splits).Error; err != nil {
		return nil, err
	}
	byExpense := make(map[int64][]domain.ExpenseSplit, len(rows))
	for _, s := range splits {
		byExpense[s.ExpenseID] = append(byExpense[s.ExpenseID], s.domain())
	}
	out := make([]domain.Expense, len(rows))
	for i, m := range rows {
		out[i] = m.domain()
		out[i].Splits = byExpense[m.ID]
	}
	return out, nil
}

func (r ExpenseRepo) Save(ctx context.Context, e *domain.Expense) error {
	return r.WithinTx(ctx, func(ctx context.Context) error {
		db := r.conn(ctx)
		m := expenseModel(e)
		if err := save(db, &m); err != nil {
			return err
		}
		if err := db.Where("expense_id = ?", m.ID).Delete(&ExpenseSplit{}).Error; err != nil {
			return err
		}
		splits := make([]domain.ExpenseSplit, len(e.Splits))
		for i, s := range e.Splits {
			sm := splitModel(&s)
			sm.ID, sm.ExpenseID, sm.UserID = 0, m.ID, m.UserID
			if err := save(db, &sm); err != nil {
				return err
			}
			splits[i] = sm.domain()
		}
		*e = m.domain()
		e.Splits = splits
		return nil
	})
}

func (r ExpenseRepo) Delete(ctx context.Context, userID, id int64) error {
	return deleted(r.conn(ctx).Where("user_id = ? AND id = ?", userID, id).Delete(&Expense{}))
}

func (r ExpenseRepo) SetSplitPaid(ctx context.Context, userID, splitID int64, paid bool, paidAt *string) error {
	res := r.conn(ctx).Model(&ExpenseSplit{}).
		Where("user_id = ? AND id = ?", userID, splitID).
		Updates(map[string]any{"paid": paid, "paid_at": toDatePtr(paidAt)})
	return deleted(res)
}

func (r ExpenseRepo) MarkAllSplitsPaid(ctx context.Context, userID, personID int64, paidAt string) error {
	return r.conn(ctx).Model(&ExpenseSplit{}).
		Where("user_id = ? AND person_id = ? AND NOT paid", userID, personID).
		Updates(map[string]any{"paid": true, "paid_at": toDate(paidAt)}).Error
}

// ─── Deudas ────────────────────────────────────────────────────────────────

type DebtRepo struct{ *Store }

var _ ports.DebtRepository = DebtRepo{}

func (r DebtRepo) Get(ctx context.Context, userID, id int64) (*domain.Debt, error) {
	var m Debt
	if err := r.conn(ctx).Where("user_id = ? AND id = ?", userID, id).First(&m).Error; err != nil {
		return nil, notFound(err)
	}
	d := m.domain()
	return &d, nil
}

func (r DebtRepo) Save(ctx context.Context, d *domain.Debt) error {
	m := debtModel(d)
	if err := save(r.conn(ctx), &m); err != nil {
		return err
	}
	*d = m.domain()
	return nil
}

func (r DebtRepo) Delete(ctx context.Context, userID, id int64) error {
	return deleted(r.conn(ctx).Where("user_id = ? AND id = ?", userID, id).Delete(&Debt{}))
}

func (r DebtRepo) ListPayments(ctx context.Context, userID, debtID int64) ([]domain.DebtPayment, error) {
	var rows []DebtPayment
	err := r.conn(ctx).
		Where("user_id = ? AND debt_id = ?", userID, debtID).
		Order("date DESC, id DESC").
		Find(&rows).Error
	return mapAll(rows, DebtPayment.domain), err
}

func (r DebtRepo) AddPayment(ctx context.Context, p *domain.DebtPayment) error {
	m := debtPaymentModel(p)
	if err := save(r.conn(ctx), &m); err != nil {
		return err
	}
	*p = m.domain()
	return nil
}

func (r DebtRepo) DeletePayment(ctx context.Context, userID, id int64) error {
	return deleted(r.conn(ctx).Where("user_id = ? AND id = ?", userID, id).Delete(&DebtPayment{}))
}

// ─── Cronograma ────────────────────────────────────────────────────────────

type ScheduleRepo struct{ *Store }

var _ ports.ScheduleRepository = ScheduleRepo{}

func (r ScheduleRepo) List(ctx context.Context, userID int64) ([]domain.ScheduledPayment, error) {
	var rows []ScheduledPayment
	err := r.conn(ctx).Where("user_id = ?", userID).Order("day_of_month, id").Find(&rows).Error
	return mapAll(rows, ScheduledPayment.domain), err
}

func (r ScheduleRepo) Get(ctx context.Context, userID, id int64) (*domain.ScheduledPayment, error) {
	var m ScheduledPayment
	if err := r.conn(ctx).Where("user_id = ? AND id = ?", userID, id).First(&m).Error; err != nil {
		return nil, notFound(err)
	}
	s := m.domain()
	return &s, nil
}

func (r ScheduleRepo) Save(ctx context.Context, s *domain.ScheduledPayment) error {
	m := scheduledModel(s)
	if err := save(r.conn(ctx), &m); err != nil {
		return err
	}
	*s = m.domain()
	return nil
}

// Delete: los gastos ligados quedan sin enlace (ON DELETE SET NULL).
func (r ScheduleRepo) Delete(ctx context.Context, userID, id int64) error {
	return deleted(r.conn(ctx).Where("user_id = ? AND id = ?", userID, id).Delete(&ScheduledPayment{}))
}
