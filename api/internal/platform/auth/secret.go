package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// RefreshTTL é a validade do refresh token.
const RefreshTTL = 7 * 24 * time.Hour

// NewRefreshToken gera um refresh token opaco (32 bytes aleatórios). O texto
// vai para o cliente; no banco fica só o hash.
func NewRefreshToken() (token, hash string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand.Read nunca falha (Go 1.24+)
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashRefreshToken(token)
}

// HashRefreshToken devolve o SHA-256 em hex. O token já tem 256 bits
// aleatórios, então um hash rápido basta (não precisa de bcrypt).
func HashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// HashPassword gera o hash bcrypt da senha. Falha com mais de 72 bytes
// (limite do bcrypt); quem cadastra senha valida o tamanho antes.
func HashPassword(password string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(h), err
}

// dummyHash é comparado quando o e-mail não existe, para o login levar o
// mesmo tempo com e sem usuário e não revelar quais e-mails têm conta.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password"), bcrypt.DefaultCost)

// CheckPassword diz se a senha confere com o hash. Com hash vazio (usuário
// inexistente) compara com um hash fictício e devolve false.
func CheckPassword(hash, password string) bool {
	if hash == "" {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
