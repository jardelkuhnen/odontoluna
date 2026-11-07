//go:build integration

package assistantsettings_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/assistantsettings"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
)

func TestServiceGetAndUpdate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := assistantsettings.NewService(assistantsettings.NewRepository(db.New(env.Pool)), assistantsettings.NewCredentials("", ""))

	got, err := svc.Get(ctx, env.A.Clinic.ID)
	require.NoError(t, err)
	assert.Equal(t, assistantsettings.Selection{Provider: assistantsettings.ProviderSimulator}, got)

	_, err = svc.Get(ctx, uuid.Nil)
	assert.ErrorIs(t, err, httpx.ErrNotFound)

	updated, err := svc.Update(ctx, env.A.Clinic.ID, assistantsettings.Selection{
		Provider: " gemini ", Model: " gemini-2.5-flash ",
	})
	require.NoError(t, err)
	assert.Equal(t, assistantsettings.Selection{Provider: assistantsettings.ProviderGemini, Model: "gemini-2.5-flash"}, updated)

	other, err := svc.Get(ctx, env.B.Clinic.ID)
	require.NoError(t, err)
	assert.Equal(t, assistantsettings.Selection{Provider: assistantsettings.ProviderSimulator}, other)

	_, err = svc.Update(ctx, env.A.Clinic.ID, assistantsettings.Selection{Provider: assistantsettings.ProviderClaude, Model: "sk-ant-secret"})
	var he *httpx.Error
	require.ErrorAs(t, err, &he)
	assert.Equal(t, "validation_error", he.Code)
	kept, err := svc.Get(ctx, env.A.Clinic.ID)
	require.NoError(t, err)
	assert.Equal(t, updated, kept)

	b, err := svc.Update(ctx, env.B.Clinic.ID, assistantsettings.Selection{Provider: assistantsettings.ProviderClaude, Model: "claude-sonnet-4-5"})
	require.NoError(t, err)
	again, err := svc.Get(ctx, env.A.Clinic.ID)
	require.NoError(t, err)
	assert.Equal(t, updated, again)
	assert.Equal(t, assistantsettings.Selection{Provider: assistantsettings.ProviderClaude, Model: "claude-sonnet-4-5"}, b)
}

func TestServiceResolveIsPerClinicAndCarriesTheServerKey(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	repo := assistantsettings.NewRepository(db.New(env.Pool))
	svc := assistantsettings.NewService(repo, assistantsettings.NewCredentials("claude-secret", ""))

	_, err := svc.Update(ctx, env.A.Clinic.ID, assistantsettings.Selection{Provider: assistantsettings.ProviderClaude, Model: "claude-sonnet-4-5"})
	require.NoError(t, err)
	_, err = svc.Update(ctx, env.B.Clinic.ID, assistantsettings.Selection{Provider: assistantsettings.ProviderGemini, Model: "gemini-2.5-flash"})
	require.NoError(t, err)

	a, err := svc.Resolve(ctx, env.A.Clinic.ID)
	require.NoError(t, err)
	assert.Equal(t, assistantsettings.Selection{Provider: assistantsettings.ProviderClaude, Model: "claude-sonnet-4-5"}, a.Selection)
	assert.Equal(t, assistantsettings.StateCredentialsPresent, a.State)
	assert.Equal(t, "claude-secret", a.APIKey())

	b, err := svc.Resolve(ctx, env.B.Clinic.ID)
	require.NoError(t, err)
	assert.Equal(t, assistantsettings.Selection{Provider: assistantsettings.ProviderGemini, Model: "gemini-2.5-flash"}, b.Selection)
	assert.Equal(t, assistantsettings.StateMissingCredentials, b.State)
	assert.Empty(t, b.APIKey(), "a chave do Claude não serve ao Gemini")

	_, err = svc.Resolve(ctx, uuid.Nil)
	assert.ErrorIs(t, err, httpx.ErrNotFound)
}
