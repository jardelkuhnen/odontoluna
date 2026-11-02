package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// AccessTTL é a validade do access token.
const AccessTTL = 15 * time.Minute

var errInvalidToken = errors.New("auth: invalid access token")

// JWT emite e valida access tokens HS256.
type JWT struct {
	secret []byte
}

// NewJWT recebe o segredo já validado pela config (mínimo de 32 bytes).
func NewJWT(secret []byte) *JWT {
	return &JWT{secret: secret}
}

type jwtClaims struct {
	ClinicID string `json:"clinic_id"`
	Role     Role   `json:"role"`
	jwt.RegisteredClaims
}

// Issue emite um access token válido por AccessTTL a partir de now.
func (j *JWT) Issue(c Claims, now time.Time) (string, error) {
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwtClaims{
		ClinicID: c.ClinicID.String(),
		Role:     c.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.NewString(),
			Subject:   c.UserID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTTL)),
		},
	}).SignedString(j.secret)
}

// Parse valida assinatura, algoritmo e validade em now e devolve as claims.
func (j *JWT) Parse(token string, now time.Time) (Claims, error) {
	var jc jwtClaims
	_, err := jwt.ParseWithClaims(token, &jc,
		func(*jwt.Token) (any, error) { return j.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(func() time.Time { return now }),
	)
	if err != nil {
		return Claims{}, errInvalidToken
	}
	userID, err := uuid.Parse(jc.Subject)
	if err != nil {
		return Claims{}, errInvalidToken
	}
	clinicID, err := uuid.Parse(jc.ClinicID)
	if err != nil {
		return Claims{}, errInvalidToken
	}
	if !jc.Role.Valid() {
		return Claims{}, errInvalidToken
	}
	return Claims{UserID: userID, ClinicID: clinicID, Role: jc.Role, SessionID: jc.ID}, nil
}

// Valid diz se o papel é um dos três fixos.
func (r Role) Valid() bool {
	return r == Admin || r == Dentist || r == Reception
}
