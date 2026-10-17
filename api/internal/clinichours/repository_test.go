package clinichours

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
)

func TestTimeRoundTrip(t *testing.T) {
	t.Parallel()
	pg := toTime(hm(13, 45))
	assert.Equal(t, pgtype.Time{Microseconds: 49_500_000_000, Valid: true}, pg)
	assert.Equal(t, hm(13, 45), fromTime(pg))
}
