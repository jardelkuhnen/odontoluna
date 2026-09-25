package authhttp

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

func TestCanSignIn(t *testing.T) {
	t.Parallel()
	verified := time.Now()
	tests := []struct {
		name string
		user users.User
		want error
	}{
		{"ativo e verificado", users.User{Active: true, EmailVerifiedAt: &verified}, nil},
		{"inativo", users.User{Active: false, EmailVerifiedAt: &verified}, ErrUserInactive},
		{"sem e-mail verificado", users.User{Active: true}, ErrEmailNotVerified},
		{"inativo e sem e-mail verificado: inativo primeiro", users.User{}, ErrUserInactive},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, canSignIn(tt.user))
		})
	}
}

func TestCheckRefresh(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)
	revoked := now.Add(-time.Hour)
	tests := []struct {
		name string
		rt   refreshToken
		want error
	}{
		{"válido", refreshToken{ExpiresAt: now.Add(time.Second)}, nil},
		{"expira exatamente agora", refreshToken{ExpiresAt: now}, ErrInvalidRefreshToken},
		{"expirado", refreshToken{ExpiresAt: now.Add(-time.Second)}, ErrInvalidRefreshToken},
		{"revogado", refreshToken{ExpiresAt: now.Add(time.Hour), RevokedAt: &revoked}, errRefreshReused},
		{"revogado e expirado: reuso primeiro", refreshToken{ExpiresAt: now.Add(-time.Hour), RevokedAt: &revoked}, errRefreshReused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, checkRefresh(tt.rt, now))
		})
	}
}

func TestToSessionResponse(t *testing.T) {
	t.Parallel()
	got := toSessionResponse(Session{AccessToken: "a", RefreshToken: "r", ExpiresIn: 15 * time.Minute})

	assert.Equal(t, 900, got.ExpiresIn)
	assert.Equal(t, "a", got.AccessToken)
	assert.Equal(t, "r", got.RefreshToken)
}
