package presenter

import (
	"math"

	"go-api/internal/domain/paginate"
)

// PageQuery is the query string of a paginated listing. It has no validate
// tags on purpose: out-of-range values are clamped by paginate.Query.Normalize
// (the API always behaved that way) and sortBy is checked against a whitelist
// by the repository.
type PageQuery struct {
	Page    int    `query:"page"`
	Limit   int    `query:"limit"`
	SortBy  string `query:"sortBy"`
	OrderBy string `query:"orderBy"`
	Search  string `query:"search"`
}

// Domain converts the HTTP query to the domain page request.
func (q PageQuery) Domain() paginate.Query {
	return paginate.Query{Page: q.Page, Limit: q.Limit, SortBy: q.SortBy, OrderBy: q.OrderBy, Search: q.Search}
}

// Page is a page of items. The JSON key of the items stays "members".
type Page[T any] struct {
	Total      int `json:"total"`
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	TotalPages int `json:"totalPages"`
	Members    []T `json:"members"`
}

// NewPage builds a page from the items of a normalized query.
func NewPage[T any](members []T, total int, q paginate.Query) Page[T] {
	totalPages := 0
	if q.Limit > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(q.Limit)))
	}
	if members == nil {
		members = []T{}
	}
	return Page[T]{Members: members, Total: total, Page: q.Page, Limit: q.Limit, TotalPages: totalPages}
}
