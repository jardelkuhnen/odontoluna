package assistantsettings

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResponseOmitsCredentials(t *testing.T) {
	t.Parallel()
	body, err := json.Marshal(toResponse(Selection{Provider: ProviderClaude, Model: "claude-sonnet-4-5"}, StateMissingCredentials))
	require.NoError(t, err)
	assert.JSONEq(t, `{"provider":"claude","model":"claude-sonnet-4-5","integration":{"state":"missing_credentials","channel_active":false}}`, string(body))
	for _, typ := range []reflect.Type{reflect.TypeOf(settingsRequest{}), reflect.TypeOf(settingsResponse{})} {
		for i := 0; i < typ.NumField(); i++ {
			tag := strings.ToLower(typ.Field(i).Tag.Get("json"))
			assert.NotContains(t, tag, "key")
			assert.NotContains(t, tag, "secret")
			assert.NotContains(t, tag, "token")
		}
	}
}
