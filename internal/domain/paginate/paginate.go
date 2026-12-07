// Package paginate describes a page request on a listing.
package paginate

import "errors"

const (
	OrderByAsc   = "asc"
	OrderByDesc  = "desc"
	DefaultLimit = 20
	MaxLimit     = 200
)

// ErrInvalidSort is returned when sortBy is not one of the fields a listing allows.
var ErrInvalidSort = errors.New("invalid sort field")

// Query is a page request: 1-based page, page size, optional sort and search.
type Query struct {
	Page    int
	Limit   int
	SortBy  string
	OrderBy string
	Search  string
}

// Normalize applies defaults and bounds.
func (p *Query) Normalize() {
	if p.Page <= 0 {
		p.Page = 1
	}
	if p.Limit <= 0 {
		p.Limit = DefaultLimit
	}
	if p.Limit > MaxLimit {
		p.Limit = MaxLimit
	}
	if p.OrderBy != OrderByAsc && p.OrderBy != OrderByDesc {
		p.OrderBy = OrderByAsc
	}
}

// Offset is the number of rows to skip.
func (p *Query) Offset() int {
	return (p.Page - 1) * p.Limit
}
