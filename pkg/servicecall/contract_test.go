package servicecall_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/felipedenardo/chameleon-common/pkg/middleware"
	"github.com/felipedenardo/chameleon-common/pkg/servicecall"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// internalServer sobe uma rota interna do serviço self que confia em
// chameleon-purchase-api com a chave dada.
func internalServer(t *testing.T, self string, trusted *rsa.PublicKey) *httptest.Server {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/v1/internal/x",
		middleware.ServiceTokenMiddleware(self, map[string]*rsa.PublicKey{"chameleon-purchase-api": trusted}),
		func(c *gin.Context) { c.Status(http.StatusNoContent) })
	server := httptest.NewServer(r)
	t.Cleanup(server.Close)
	return server
}

// Os dois lados do mesmo contrato: o Caller assina com o aud do destino, e o
// middleware do destino aceita; o mesmo Caller apontado para outro serviço
// (o aud não é o dele) é recusado.
func TestCallerEServiceTokenMiddleware_MesmoContrato(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	inventory := internalServer(t, "chameleon-inventory-api", &key.PublicKey)
	sales := internalServer(t, "chameleon-sales-api", &key.PublicKey)

	toInventory := servicecall.New("inventory", "chameleon-purchase-api", "chameleon-inventory-api", inventory.URL, key, time.Second)
	status, _, err := toInventory.Do(context.Background(), http.MethodGet, "/api/v1/internal/x", nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, status)

	wrongAudience := servicecall.New("sales", "chameleon-purchase-api", "chameleon-inventory-api", sales.URL, key, time.Second)
	status, _, err = wrongAudience.Do(context.Background(), http.MethodGet, "/api/v1/internal/x", nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, status)
}

// Caller sem quem chama ou sem destino quebra o boot: todas as chamadas dele
// seriam recusadas.
func TestNew_SemSubjectOuSemAudienceQuebraOBoot(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	require.Panics(t, func() { servicecall.New("x", "", "chameleon-inventory-api", "http://x", key, time.Second) })
	require.Panics(t, func() { servicecall.New("x", "chameleon-purchase-api", " ", "http://x", key, time.Second) })
}
