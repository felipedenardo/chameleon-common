package middleware_test

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/felipedenardo/chameleon-common/pkg/middleware"
	"github.com/felipedenardo/chameleon-common/pkg/security"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

const otherPerson = "22222222-2222-2222-2222-222222222222"

// noRevocation é a revogação de quem nunca foi deslogado: o teste aqui é o do
// comprovante.
type noRevocation struct{}

func (noRevocation) IsTokenBlacklisted(context.Context, string) (bool, error) { return false, nil }
func (noRevocation) GetUserTokenVersion(context.Context, string) (int, error) { return 0, nil }

func sessionToken(t *testing.T, key *rsa.PrivateKey, userID string) string {
	t.Helper()
	return signRS256(t, key, jwt.MapClaims{
		"typ": "access", "sub": userID, "jti": "jti-" + userID, "token_version": 0,
		"exp": time.Now().Add(time.Minute).Unix(),
	})
}

// callForget chama uma rota /me/forget montada como nos serviços: sessão
// (AuthMiddleware) e o comprovante, os dois com a chave do token de usuário.
func callForget(t *testing.T, userKey *rsa.PrivateKey, authorization, proof string) (int, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/me/forget",
		middleware.AuthMiddleware(&userKey.PublicKey, noRevocation{}, noRevocation{}),
		middleware.RequireAccountDeletionProof(&userKey.PublicKey),
		func(c *gin.Context) { c.Status(http.StatusNoContent) })

	req := httptest.NewRequest(http.MethodPost, "/me/forget", nil)
	if authorization != "" {
		req.Header.Set("Authorization", "Bearer "+authorization)
	}
	if proof != "" {
		req.Header.Set(middleware.AccountDeletionHeader, proof)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var body struct {
		Code string `json:"code"`
	}
	if w.Code != http.StatusNoContent {
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	}
	return w.Code, body.Code
}

func TestRequireAccountDeletionProof_AceitaOComprovanteDaPessoaDaSessao(t *testing.T) {
	key := rsaKey(t)
	proof, err := security.SignAccountDeletionProof(key, sessionUser)
	require.NoError(t, err)

	status, _ := callForget(t, key, sessionToken(t, key, sessionUser), proof)

	require.Equal(t, http.StatusNoContent, status)
}

func TestRequireAccountDeletionProof_Recusa(t *testing.T) {
	key, other := rsaKey(t), rsaKey(t)
	session := sessionToken(t, key, sessionUser)
	fromOtherPerson, err := security.SignAccountDeletionProof(key, otherPerson)
	require.NoError(t, err)
	fromOtherKey, err := security.SignAccountDeletionProof(other, sessionUser)
	require.NoError(t, err)
	expired := signRS256(t, key, jwt.MapClaims{
		"typ": "deletion", "sub": sessionUser,
		"iat": time.Now().Add(-11 * time.Minute).Unix(), "exp": time.Now().Add(-time.Minute).Unix(),
	})
	refreshType := signRS256(t, key, jwt.MapClaims{
		"typ": "refresh", "sub": sessionUser, "exp": time.Now().Add(time.Minute).Unix(),
	})

	cases := []struct {
		name  string
		proof string
	}{
		{"sem comprovante", ""},
		{"vencido", expired},
		{"de outra pessoa", fromOtherPerson},
		{"typ errado", refreshType},
		{"assinado com outra chave", fromOtherKey},
		{"token de sessão no lugar do comprovante", session},
		{"lixo", "nao-e-um-jwt"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, code := callForget(t, key, session, tc.proof)

			require.Equal(t, http.StatusForbidden, status)
			require.Equal(t, middleware.CodeAccountDeletionUnconfirmed, code)
		})
	}
}

// O comprovante não serve como sessão: no Authorization, o AuthMiddleware o
// recusa pelo typ, mesmo assinado pela chave certa.
func TestRequireAccountDeletionProof_ComprovanteNaoServeDeSessao(t *testing.T) {
	key := rsaKey(t)
	proof, err := security.SignAccountDeletionProof(key, sessionUser)
	require.NoError(t, err)

	status, _ := callForget(t, key, proof, proof)

	require.Equal(t, http.StatusUnauthorized, status)
}

// Fora da cadeia com o AuthMiddleware não há pessoa da sessão para comparar:
// recusa como sessão vencida.
func TestRequireAccountDeletionProof_SemSessaoE401(t *testing.T) {
	key := rsaKey(t)
	proof, err := security.SignAccountDeletionProof(key, sessionUser)
	require.NoError(t, err)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/me/forget", middleware.RequireAccountDeletionProof(&key.PublicKey), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	req := httptest.NewRequest(http.MethodPost, "/me/forget", nil)
	req.Header.Set(middleware.AccountDeletionHeader, proof)
	w := httptest.NewRecorder()

	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestRequireAccountDeletionProof_SemChaveQuebraOBoot(t *testing.T) {
	require.Panics(t, func() { middleware.RequireAccountDeletionProof(nil) })
}
