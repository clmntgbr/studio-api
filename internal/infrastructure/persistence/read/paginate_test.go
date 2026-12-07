package read

import (
	"errors"
	"strings"
	"testing"

	"go-api/internal/domain/paginate"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// dryRunDB builds SQL without connecting to Postgres.
func dryRunDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN:                  "host=127.0.0.1 port=1 user=x dbname=x sslmode=disable",
		PreferSimpleProtocol: true,
	}), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func paginateSQL(t *testing.T, q paginate.PaginateQuery) (string, error) {
	t.Helper()
	scoped, _, err := Paginate(dryRunDB(t).Table("media_file"), q, mediaSortColumns, "created_at")
	if err != nil {
		return "", err
	}
	var rows []map[string]any
	return scoped.Find(&rows).Statement.SQL.String(), nil
}

func TestPaginate_RejectsUnknownSort(t *testing.T) {
	for _, sortBy := range []string{
		"(CASE WHEN (SELECT 1)=1 THEN id END)",
		"created_at; SELECT 1",
		"created_at desc, id",
		"owner_user_id",
		"CreatedAt",
	} {
		t.Run(sortBy, func(t *testing.T) {
			_, err := paginateSQL(t, paginate.PaginateQuery{Page: 1, Limit: 20, SortBy: sortBy})
			if !errors.Is(err, paginate.ErrInvalidSort) {
				t.Fatalf("err = %v, want ErrInvalidSort", err)
			}
		})
	}
}

func TestPaginate_OrderClause(t *testing.T) {
	tests := []struct {
		name    string
		q       paginate.PaginateQuery
		wantSQL string
	}{
		{"default column desc", paginate.PaginateQuery{Page: 1, Limit: 20}, `ORDER BY "created_at" DESC`},
		{"api name asc", paginate.PaginateQuery{Page: 1, Limit: 20, SortBy: "durationMs", OrderBy: paginate.OrderByAsc}, `ORDER BY "duration_ms" LIMIT`},
		{"legacy column name", paginate.PaginateQuery{Page: 1, Limit: 20, SortBy: "original_filename", OrderBy: paginate.OrderByDesc}, `ORDER BY "original_filename" DESC`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sql, err := paginateSQL(t, tt.q)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(sql, tt.wantSQL) {
				t.Fatalf("sql = %q, want it to contain %q", sql, tt.wantSQL)
			}
		})
	}
}

func TestContainsPattern(t *testing.T) {
	tests := map[string]string{
		"clip":      "%clip%",
		"100%":      `%100\%%`,
		"a_b":       `%a\_b%`,
		`back\path`: `%back\\path%`,
	}
	for in, want := range tests {
		if got := containsPattern(in); got != want {
			t.Errorf("containsPattern(%q) = %q, want %q", in, got, want)
		}
	}
}
