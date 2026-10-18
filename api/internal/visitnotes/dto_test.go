package visitnotes

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestToResponses(t *testing.T) {
	t.Parallel()
	sp := time.FixedZone("BRT", -3*60*60)
	author := "Dra. Ana"
	n := Note{
		ID: uuid.New(), ClinicID: uuid.New(), AppointmentID: uuid.New(), PatientID: uuid.New(),
		AppointmentStartsAt: time.Date(2030, 3, 4, 9, 0, 0, 0, sp),
		AuthorID:            uuid.New(), AuthorName: &author, Body: "Profilaxia.",
		CreatedAt: time.Date(2030, 3, 4, 10, 0, 0, 0, sp),
		UpdatedAt: time.Date(2030, 3, 4, 11, 0, 0, 0, sp),
	}

	got := toResponses([]Note{n})

	assert.Equal(t, []noteResponse{{
		ID: n.ID, AppointmentID: n.AppointmentID, PatientID: n.PatientID,
		AppointmentStartsAt: time.Date(2030, 3, 4, 12, 0, 0, 0, time.UTC),
		AuthorID:            n.AuthorID, AuthorName: &author, Body: "Profilaxia.",
		CreatedAt: time.Date(2030, 3, 4, 13, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2030, 3, 4, 14, 0, 0, 0, time.UTC),
	}}, got, "instantes em UTC")
	assert.Empty(t, toResponses(nil))
}
