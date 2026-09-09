package store

import (
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

func itoa(n int) string { return strconv.Itoa(n) }

func join(parts []string, sep string) string { return strings.Join(parts, sep) }

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
