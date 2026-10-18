package quotes

import (
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseFilter(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	st := StatusAccepted

	f, err := parseFilter(url.Values{})
	require.NoError(t, err)
	assert.Equal(t, ListFilter{}, f)

	f, err = parseFilter(url.Values{"patient_id": {id.String()}, "status": {"accepted"}})
	require.NoError(t, err)
	assert.Equal(t, ListFilter{PatientID: &id, Status: &st}, f)

	_, err = parseFilter(url.Values{"patient_id": {"x"}, "status": {"paid"}})
	assert.Equal(t, map[string]string{"patient_id": "Identificador inválido", "status": "Estado inválido"}, fieldsOf(t, err))
}

func TestQuoteRequestToData(t *testing.T) {
	t.Parallel()
	patient, dentist, proc := uuid.New(), uuid.New(), uuid.New()
	req := quoteRequest{
		PatientID: patient.String(), DentistID: dentist.String(), ValidUntil: ptr("2030-05-17"),
		DiscountCents: 500,
		Items:         []itemRequest{{ProcedureID: proc.String(), Tooth: ptr("16"), Quantity: 2, DiscountCents: 100}},
	}
	d := req.toData()
	assert.Equal(t, patient, d.PatientID)
	assert.Equal(t, dentist, d.DentistID)
	assert.Equal(t, time.Date(2030, 5, 17, 0, 0, 0, 0, time.UTC), *d.ValidUntil)
	assert.EqualValues(t, 500, d.DiscountCents)
	require.Len(t, d.Items, 1)
	assert.Equal(t, ItemData{ProcedureID: proc, Tooth: ptr("16"), Quantity: 2, DiscountCents: 100}, d.Items[0])

	req.ValidUntil = ptr("")
	assert.Nil(t, req.toData().ValidUntil)
}

func TestToResponse(t *testing.T) {
	t.Parallel()
	loc := time.FixedZone("BRT", -3*3600)
	at := time.Date(2030, 1, 2, 10, 0, 0, 0, loc)
	valid := time.Date(2030, 5, 17, 0, 0, 0, 0, time.UTC)

	res := toResponse(Quote{
		Status: StatusPresented, ValidUntil: &valid, PresentedAt: &at, CreatedAt: at,
		SubtotalCents: 1000, DiscountCents: 100, TotalCents: 900,
		Items: []Item{{Description: "Limpeza", Quantity: 1, UnitPriceCents: 1000, TotalCents: 1000}},
	})
	assert.Equal(t, "2030-05-17", *res.ValidUntil)
	assert.Equal(t, time.UTC, res.PresentedAt.Location())
	assert.Equal(t, time.UTC, res.CreatedAt.Location())
	assert.Nil(t, res.DecidedAt)
	assert.EqualValues(t, 900, res.TotalCents)
	require.Len(t, res.Items, 1)
	assert.EqualValues(t, 1000, res.Items[0].UnitPriceCents)

	assert.Nil(t, toResponse(Quote{}).Items)
	assert.Nil(t, toResponse(Quote{}).ValidUntil)
}
