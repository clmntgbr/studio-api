package read

import (
	"strings"

	"go-api/internal/domain/paginate"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Paginate counts the rows matched by db, then applies ORDER BY, LIMIT and OFFSET.
// sortable maps the accepted sortBy values to SQL column names: any other value
// returns paginate.ErrInvalidSort, so user input never reaches the ORDER BY clause.
// defaultColumn is used when q.SortBy is empty.
func Paginate(db *gorm.DB, q paginate.PaginateQuery, sortable map[string]string, defaultColumn string) (*gorm.DB, int64, error) {
	column := defaultColumn
	if q.SortBy != "" {
		c, ok := sortable[q.SortBy]
		if !ok {
			return nil, 0, paginate.ErrInvalidSort
		}
		column = c
	}

	var total int64
	if err := db.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	return db.
		Order(clause.OrderByColumn{
			Column: clause.Column{Name: column},
			Desc:   q.OrderBy != paginate.OrderByAsc,
		}).
		Limit(q.Limit).
		Offset(q.Offset()), total, nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// containsPattern builds an ILIKE "contains" pattern where the user's %, _ and \
// match literally (use with ESCAPE '\').
func containsPattern(s string) string {
	return "%" + likeEscaper.Replace(s) + "%"
}
