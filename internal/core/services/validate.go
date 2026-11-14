package services

import (
	"context"
	"errors"
	"strings"

	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
)

func requireText(field, value, message string) (string, error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return "", domain.Invalid(field, message)
	}
	return v, nil
}

func requirePositive(field string, cents int64) error {
	if cents <= 0 {
		return domain.Invalid(field, "el monto debe ser mayor a 0")
	}
	return nil
}

// refs verifica que las referencias opcionales pertenezcan al usuario,
// para que nadie pueda ligar sus datos a una categoría o cuenta ajena.
type refs struct {
	categories ports.CategoryRepository
	accounts   ports.AccountRepository
}

func (r refs) check(ctx context.Context, userID int64, categoryID, accountID *int64) error {
	_, err := r.resolve(ctx, userID, categoryID, accountID)
	return err
}

// resolve es check y además devuelve la cuenta (nil si no se indicó).
func (r refs) resolve(ctx context.Context, userID int64, categoryID, accountID *int64) (*domain.Account, error) {
	if categoryID != nil {
		if _, err := r.categories.Get(ctx, userID, *categoryID); err != nil {
			return nil, asInvalid(err, "categoryId", "la categoría no existe")
		}
	}
	if accountID == nil {
		return nil, nil
	}
	account, err := r.accounts.Get(ctx, userID, *accountID)
	if err != nil {
		return nil, asInvalid(err, "accountId", "la cuenta no existe")
	}
	return account, nil
}

// asInvalid convierte un ErrNotFound de una referencia en un error de validación.
func asInvalid(err error, field, message string) error {
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Invalid(field, message)
	}
	return err
}

func byID[T any](items []T, id func(T) int64) map[int64]*T {
	m := make(map[int64]*T, len(items))
	for i := range items {
		m[id(items[i])] = &items[i]
	}
	return m
}

func lookup[T any](m map[int64]*T, id *int64) *T {
	if id == nil {
		return nil
	}
	return m[*id]
}
