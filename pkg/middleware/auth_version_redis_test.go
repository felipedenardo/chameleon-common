package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/felipedenardo/chameleon-common/pkg/middleware"
	"github.com/felipedenardo/chameleon-common/pkg/security"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

const sessionUser = "11111111-1111-1111-1111-111111111111"

// callWithRedisRevocation chama uma rota protegida pelo AuthMiddleware com o
// verificador de revogação de verdade, ligado a um Redis em memória.
func callWithRedisRevocation(t *testing.T, server *miniredis.Miniredis, tokenVersion int) int {
	t.Helper()
	key := rsaKey(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	checker := security.NewRedisRevocationChecker(client, t.Name())

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/x", middleware.AuthMiddleware(&key.PublicKey, checker, checker), func(c *gin.Context) { c.Status(http.StatusNoContent) })

	raw := signRS256(t, key, jwt.MapClaims{
		"typ": "access", "sub": sessionUser, "jti": "jti-1",
		"token_version": tokenVersion, "exp": time.Now().Add(time.Minute).Unix(),
	})
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer "+raw)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code
}

func TestAuthMiddleware_VersaoDoTokenNoRedis(t *testing.T) {
	t.Run("versão publicada e igual à do token passa", func(t *testing.T) {
		server := miniredis.RunT(t)
		require.NoError(t, server.Set("auth:token_version:"+sessionUser, "2"))

		require.Equal(t, http.StatusNoContent, callWithRedisRevocation(t, server, 2))
	})
	t.Run("token de antes da última revogação é recusado", func(t *testing.T) {
		server := miniredis.RunT(t)
		require.NoError(t, server.Set("auth:token_version:"+sessionUser, "3"))

		require.Equal(t, http.StatusUnauthorized, callWithRedisRevocation(t, server, 2))
	})
	t.Run("chave ausente com o Redis respondendo recusa", func(t *testing.T) {
		server := miniredis.RunT(t)

		require.Equal(t, http.StatusUnauthorized, callWithRedisRevocation(t, server, 2))
	})
	t.Run("Redis fora libera", func(t *testing.T) {
		server := miniredis.RunT(t)
		server.SetError("ERR fora do ar")

		require.Equal(t, http.StatusNoContent, callWithRedisRevocation(t, server, 2))
	})
}
