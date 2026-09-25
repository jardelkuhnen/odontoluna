package httpx

import (
	"math"
	"net/http"
	"strconv"
)

const (
	DefaultPageSize = 20
	MaxPageSize     = 100
	// maxPage mantém Offset dentro de int32 com o maior page_size.
	maxPage = math.MaxInt32 / MaxPageSize
)

// Pagination vem de ?page=&page_size= (AGENTS.md §8).
type Pagination struct {
	Page     int
	PageSize int
}

// Limit e Offset já no tipo que o sqlc gera para LIMIT/OFFSET com pgx.
func (p Pagination) Limit() int32  { return int32(p.PageSize) }
func (p Pagination) Offset() int32 { return int32((p.Page - 1) * p.PageSize) }

// ParsePagination lê page (padrão 1) e page_size (padrão 20, máximo 100).
// Valor não numérico ou fora dos limites vira erro de validação (422).
func ParsePagination(r *http.Request) (Pagination, error) {
	q := r.URL.Query()
	fields := map[string]string{}

	page, ok := parseBounded(q.Get("page"), 1, 1, maxPage)
	if !ok {
		fields["page"] = "Página inválida"
	}
	size, ok := parseBounded(q.Get("page_size"), DefaultPageSize, 1, MaxPageSize)
	if !ok {
		fields["page_size"] = "Deve ser um número entre 1 e 100"
	}
	if len(fields) > 0 {
		return Pagination{}, ValidationError(fields)
	}
	return Pagination{Page: page, PageSize: size}, nil
}

// parseBounded devolve def para valor vazio e false fora de [lo, hi].
func parseBounded(s string, def, lo, hi int) (int, bool) {
	if s == "" {
		return def, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < lo || n > hi {
		return 0, false
	}
	return n, true
}
