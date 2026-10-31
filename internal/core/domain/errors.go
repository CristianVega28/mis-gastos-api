package domain

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound           = errors.New("no encontrado")
	ErrEmailTaken         = errors.New("ese correo ya está registrado")
	ErrInvalidCredentials = errors.New("correo o contraseña incorrectos")
	ErrUnauthorized       = errors.New("no autorizado")
)

// ValidationError indica datos de entrada inválidos (HTTP 400).
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

func Invalid(field, message string) error {
	return &ValidationError{Field: field, Message: message}
}
