package security

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

// newChecker liga o verificador a um Redis em memória. O nome do serviço é
// único por teste para a métrica de degradação não somar entre testes.
func newChecker(t *testing.T) (*RedisRevocationChecker, *miniredis.Miniredis) {
	t.Helper()
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return NewRedisRevocationChecker(client, t.Name()), server
}

func degradedCount(t *testing.T, check string) float64 {
	t.Helper()
	return testutil.ToFloat64(revocationDegraded.WithLabelValues(t.Name(), check))
}

// As chaves são as que o auth-api grava: mudar o prefixo aqui sem mudar lá
// desliga a revogação em silêncio.
func TestIsTokenBlacklisted_LeAChaveDoAuth(t *testing.T) {
	checker, server := newChecker(t)
	require.NoError(t, server.Set("auth:blacklist:jti-deslogado", "1"))

	revoked, err := checker.IsTokenBlacklisted(context.Background(), "jti-deslogado")
	require.NoError(t, err)
	require.True(t, revoked)

	revoked, err = checker.IsTokenBlacklisted(context.Background(), "jti-valido")
	require.NoError(t, err)
	require.False(t, revoked)
	require.Zero(t, degradedCount(t, "blacklist"), "chave ausente não é falha")
}

func TestGetUserTokenVersion_LeAVersaoDoAuth(t *testing.T) {
	checker, server := newChecker(t)
	require.NoError(t, server.Set("auth:token_version:user-1", "3"))

	version, err := checker.GetUserTokenVersion(context.Background(), "user-1")

	require.NoError(t, err)
	require.Equal(t, 3, version)
}

// O auth garante a chave a cada token que emite: sem ela, com o Redis
// respondendo, a versão é desconhecida e o token não pode valer "nunca
// revogado". Não é degradação: o Redis respondeu.
func TestGetUserTokenVersion_SemChaveEDesconhecida(t *testing.T) {
	checker, _ := newChecker(t)

	_, err := checker.GetUserTokenVersion(context.Background(), "user-sem-chave")

	require.ErrorIs(t, err, ErrTokenVersionUnknown)
	require.Zero(t, degradedCount(t, "token_version"))
}

// A chave que o auth apagou (não conseguiu publicar uma revogação) ou que
// venceu volta a ser desconhecida, mesmo que já tenha existido.
func TestGetUserTokenVersion_ChaveApagadaOuVencidaEDesconhecida(t *testing.T) {
	checker, server := newChecker(t)
	require.NoError(t, server.Set("auth:token_version:apagada", "2"))
	require.NoError(t, server.Set("auth:token_version:vencida", "2"))
	server.SetTTL("auth:token_version:vencida", time.Second)

	server.Del("auth:token_version:apagada")
	server.FastForward(2 * time.Second)

	for _, userID := range []string{"apagada", "vencida"} {
		_, err := checker.GetUserTokenVersion(context.Background(), userID)
		require.ErrorIs(t, err, ErrTokenVersionUnknown, userID)
	}
}

// A versão zero gravada pelo auth (quem nunca teve sessão revogada) é versão
// conhecida: não se confunde com a chave ausente.
func TestGetUserTokenVersion_VersaoZeroGravadaVale(t *testing.T) {
	checker, server := newChecker(t)
	require.NoError(t, server.Set("auth:token_version:user-novo", "0"))

	version, err := checker.GetUserTokenVersion(context.Background(), "user-novo")

	require.NoError(t, err)
	require.Zero(t, version)
}

// Valor que não é inteiro é falha de leitura, não ausência: libera e conta.
func TestGetUserTokenVersion_ValorInvalidoDegrada(t *testing.T) {
	checker, server := newChecker(t)
	require.NoError(t, server.Set("auth:token_version:user-1", "abc"))

	version, err := checker.GetUserTokenVersion(context.Background(), "user-1")

	require.NoError(t, err)
	require.Zero(t, version)
	require.Equal(t, float64(1), degradedCount(t, "token_version"))
}

// Redis fora libera a requisição (o middleware recusaria com erro) e conta na
// métrica que dispara o alerta, para a liberação não virar permanente.
func TestRevocation_RedisForaLiberaEConta(t *testing.T) {
	checker, server := newChecker(t)
	server.SetError("ERR fora do ar")

	revoked, err := checker.IsTokenBlacklisted(context.Background(), "jti-1")
	require.NoError(t, err)
	require.False(t, revoked)

	version, err := checker.GetUserTokenVersion(context.Background(), "user-1")
	require.NoError(t, err)
	require.Zero(t, version)

	require.Equal(t, float64(1), degradedCount(t, "blacklist"))
	require.Equal(t, float64(1), degradedCount(t, "token_version"))
}
