package security

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

const deletingUser = "11111111-1111-1111-1111-111111111111"

func signClaims(t *testing.T, key any, method jwt.SigningMethod, claims jwt.MapClaims) string {
	t.Helper()
	raw, err := jwt.NewWithClaims(method, claims).SignedString(key)
	require.NoError(t, err)
	return raw
}

// O comprovante é o contrato com quem confere: RS256, typ=deletion, a pessoa
// no sub e 10 minutos de vida.
func TestSignAccountDeletionProof_AssinaOContrato(t *testing.T) {
	key := newKey(t)

	raw, err := SignAccountDeletionProof(key, deletingUser)
	require.NoError(t, err)

	token, err := jwt.Parse(raw, func(*jwt.Token) (any, error) { return &key.PublicKey, nil })
	require.NoError(t, err)
	require.Equal(t, jwt.SigningMethodRS256.Alg(), token.Method.Alg())
	claims := token.Claims.(jwt.MapClaims)
	require.Equal(t, "deletion", claims["typ"])
	require.Equal(t, deletingUser, claims["sub"])
	iat, exp := int64(claims["iat"].(float64)), int64(claims["exp"].(float64))
	require.Equal(t, int64(600), exp-iat, "vida de 10 minutos")

	subject, err := VerifyAccountDeletionProof(&key.PublicKey, raw)
	require.NoError(t, err)
	require.Equal(t, deletingUser, subject)
}

func TestSignAccountDeletionProof_SemChaveOuSemPessoaEErro(t *testing.T) {
	_, err := SignAccountDeletionProof(nil, deletingUser)
	require.Error(t, err)

	_, err = SignAccountDeletionProof(newKey(t), " ")
	require.Error(t, err)
}

func TestVerifyAccountDeletionProof_Recusa(t *testing.T) {
	key, other := newKey(t), newKey(t)
	valid := time.Now().Add(time.Minute).Unix()
	proof := func(changes jwt.MapClaims) jwt.MapClaims {
		claims := jwt.MapClaims{"typ": "deletion", "sub": deletingUser, "iat": time.Now().Unix(), "exp": valid}
		for k, v := range changes {
			if v == nil {
				delete(claims, k)
			} else {
				claims[k] = v
			}
		}
		return claims
	}
	otherKeyProof, err := SignAccountDeletionProof(other, deletingUser)
	require.NoError(t, err)

	cases := map[string]string{
		"assinado com outra chave": otherKeyProof,
		"vencido":                  signClaims(t, key, jwt.SigningMethodRS256, proof(jwt.MapClaims{"exp": time.Now().Add(-time.Second).Unix()})),
		"sem validade":             signClaims(t, key, jwt.SigningMethodRS256, proof(jwt.MapClaims{"exp": nil})),
		"token de sessão":          signClaims(t, key, jwt.SigningMethodRS256, proof(jwt.MapClaims{"typ": "access"})),
		"sem typ":                  signClaims(t, key, jwt.SigningMethodRS256, proof(jwt.MapClaims{"typ": nil})),
		"sem a pessoa":             signClaims(t, key, jwt.SigningMethodRS256, proof(jwt.MapClaims{"sub": nil})),
		"alg none":                 signClaims(t, jwt.UnsafeAllowNoneSignatureType, jwt.SigningMethodNone, proof(nil)),
		"lixo":                     "nao-e-um-jwt",
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := VerifyAccountDeletionProof(&key.PublicKey, raw)

			require.ErrorIs(t, err, ErrInvalidAccountDeletionProof)
		})
	}
}

func TestVerifyAccountDeletionProof_SemChaveEErro(t *testing.T) {
	raw, err := SignAccountDeletionProof(newKey(t), deletingUser)
	require.NoError(t, err)

	_, err = VerifyAccountDeletionProof(nil, raw)

	require.Error(t, err)
}
