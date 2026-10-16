// Package procedures é o catálogo de procedimentos (tratamentos) da clínica,
// agrupados em categorias, com preço e duração padrão.
package procedures

import (
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Category struct {
	ID        uuid.UUID
	ClinicID  uuid.UUID
	Name      string
	Position  int32
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CategoryData são os campos editáveis da categoria. Position nil na
// criação põe a categoria no fim.
type CategoryData struct {
	Name     string
	Position *int32
}

type Procedure struct {
	ID       uuid.UUID
	ClinicID uuid.UUID
	Data
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Data são os campos editáveis do procedimento. Code e Description vazios
// são nil.
type Data struct {
	CategoryID      uuid.UUID
	Code            *string // em maiúsculas
	Name            string
	Description     *string
	PriceCents      br.Cents
	DurationMinutes int32
}

// ListFilter: Query busca no nome (sem acento, termos na ordem) e no código.
type ListFilter struct {
	Query      string
	CategoryID *uuid.UUID
	Page       httpx.Pagination
}

var (
	ErrCategoryNotFound      = httpx.NotFound("Categoria não encontrada")
	ErrDuplicateCategoryName = httpx.Conflict("Já existe uma categoria com este nome")
	ErrCategoryInUse         = httpx.Conflict("A categoria tem procedimentos ativos; mova ou arquive os procedimentos antes")
	ErrProcedureNotFound     = httpx.NotFound("Procedimento não encontrado")
	ErrDuplicateCode         = httpx.Conflict("Já existe um procedimento com este código")
	// ErrInvalidCategory: category_id do corpo não é uma categoria ativa da
	// clínica (inclusive de outra clínica).
	ErrInvalidCategory = httpx.ValidationError(map[string]string{"category_id": "Categoria não encontrada"})
)

// normalizeCategory tira espaços do nome.
func normalizeCategory(d CategoryData) (CategoryData, error) {
	d.Name = strings.TrimSpace(d.Name)
	if d.Name == "" {
		return CategoryData{}, httpx.ValidationError(map[string]string{"name": "Campo obrigatório"})
	}
	return d, nil
}

// normalize tira espaços, põe o código em maiúsculas e troca texto vazio
// por nil. Limites de tamanho e de valor já foram validados no DTO.
func normalize(d Data) (Data, error) {
	d.Name = strings.TrimSpace(d.Name)
	if d.Name == "" {
		return Data{}, httpx.ValidationError(map[string]string{"name": "Campo obrigatório"})
	}
	d.Code = clean(d.Code)
	if d.Code != nil {
		c := strings.ToUpper(*d.Code)
		d.Code = &c
	}
	d.Description = clean(d.Description)
	return d, nil
}

// clean tira espaços das pontas; texto vazio vira nil.
func clean(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	return &v
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// searchPattern transforma o termo de busca no padrão LIKE da query
// ("coroa zirc" → "%coroa%zirc%"); termo vazio vira "".
func searchPattern(q string) string {
	words := strings.Fields(q)
	if len(words) == 0 {
		return ""
	}
	for i, w := range words {
		words[i] = likeEscaper.Replace(w)
	}
	return "%" + strings.Join(words, "%") + "%"
}
