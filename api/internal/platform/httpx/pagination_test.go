package httpx

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParsePagination(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		query string
		want  Pagination
	}{
		{"padrão", "", Pagination{Page: 1, PageSize: 20}},
		{"informado", "?page=3&page_size=50", Pagination{Page: 3, PageSize: 50}},
		{"limites mínimos", "?page=1&page_size=1", Pagination{Page: 1, PageSize: 1}},
		{"limites máximos", "?page=21474836&page_size=100", Pagination{Page: 21474836, PageSize: 100}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParsePagination(httptest.NewRequest("GET", "/x"+tt.query, nil))

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParsePaginationInvalid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		query      string
		wantFields map[string]string
	}{
		{"page zero", "?page=0", map[string]string{"page": "Página inválida"}},
		{"page negativa", "?page=-1", map[string]string{"page": "Página inválida"}},
		{"page acima do máximo", "?page=21474837", map[string]string{"page": "Página inválida"}},
		{"page não numérica", "?page=abc", map[string]string{"page": "Página inválida"}},
		{"page_size zero", "?page_size=0", map[string]string{"page_size": "Deve ser um número entre 1 e 100"}},
		{"page_size acima de 100", "?page_size=101", map[string]string{"page_size": "Deve ser um número entre 1 e 100"}},
		{"os dois", "?page=x&page_size=x", map[string]string{
			"page":      "Página inválida",
			"page_size": "Deve ser um número entre 1 e 100",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParsePagination(httptest.NewRequest("GET", "/x"+tt.query, nil))

			var e *Error
			require.ErrorAs(t, err, &e)
			assert.Equal(t, 422, e.Status)
			assert.Equal(t, "validation_error", e.Code)
			assert.Equal(t, tt.wantFields, e.Fields)
		})
	}
}

func TestPaginationLimitOffset(t *testing.T) {
	t.Parallel()
	tests := []struct {
		p                     Pagination
		wantLimit, wantOffset int32
	}{
		{Pagination{Page: 1, PageSize: 20}, 20, 0},
		{Pagination{Page: 3, PageSize: 20}, 20, 40},
		{Pagination{Page: 21474836, PageSize: 100}, 100, 2147483500},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.wantLimit, tt.p.Limit())
		assert.Equal(t, tt.wantOffset, tt.p.Offset())
	}
}
