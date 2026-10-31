package domain

import (
	"fmt"
	"time"
)

// Las fechas viajan como texto en hora local del usuario: "YYYY-MM-DD" para
// días y "YYYY-MM" para meses. El servidor no decide qué día es "hoy".

const (
	DateLayout  = "2006-01-02"
	MonthLayout = "2006-01"
)

func ValidateDate(field, value string) error {
	if _, err := time.Parse(DateLayout, value); err != nil {
		return Invalid(field, "fecha inválida, se espera YYYY-MM-DD")
	}
	return nil
}

func ValidateOptionalDate(field string, value *string) error {
	if value == nil {
		return nil
	}
	return ValidateDate(field, *value)
}

func parseMonth(month string) (time.Time, error) {
	t, err := time.Parse(MonthLayout, month)
	if err != nil {
		return time.Time{}, Invalid("month", "mes inválido, se espera YYYY-MM")
	}
	return t, nil
}

// MonthRange devuelve el primer y el último día del mes.
func MonthRange(month string) (start, end string, err error) {
	t, err := parseMonth(month)
	if err != nil {
		return "", "", err
	}
	return t.Format(DateLayout), t.AddDate(0, 1, -1).Format(DateLayout), nil
}

func ShiftMonth(month string, delta int) (string, error) {
	t, err := parseMonth(month)
	if err != nil {
		return "", err
	}
	return t.AddDate(0, delta, 0).Format(MonthLayout), nil
}

// DayInMonth es la fecha del día `day` en el mes, ajustada al último día si no existe (31 → 30).
func DayInMonth(day int, month string) (string, error) {
	t, err := parseMonth(month)
	if err != nil {
		return "", err
	}
	last := t.AddDate(0, 1, -1).Day()
	return fmt.Sprintf("%s-%02d", month, min(day, last)), nil
}

func MonthOf(date string) string {
	return date[:7]
}
