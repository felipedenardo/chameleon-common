package security

import (
	"crypto/rsa"
	"fmt"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ServiceTokenTTL é a vida do token de serviço.
const ServiceTokenTTL = 2 * time.Minute

// SignServiceToken minta um token curto (claim typ=service) assinado com a
// chave PRIVADA RSA do serviço chamador — a credencial pra chamada
// service-to-service. Validado por middleware.ServiceTokenMiddleware.
//
// subject (sub) é o serviço que chama: o lado que recebe escolhe por ele a
// chave pública. audience (aud) é o serviço chamado, e só ele aceita o token:
// sem o aud, quem recebesse uma chamada poderia repetir o mesmo token, nos 2
// minutos de vida dele, contra outro serviço que confia em quem chamou.
func SignServiceToken(privateKey *rsa.PrivateKey, subject, audience string) (string, error) {
	// Sem esta guarda o rsa entra em pânico com a chave nula, no meio da
	// requisição, em vez de devolver erro para quem chama.
	if privateKey == nil {
		return "", fmt.Errorf("sign service token for %s: private key not loaded", subject)
	}
	if subject == "" || audience == "" {
		return "", fmt.Errorf("sign service token: subject (%q) and audience (%q) are required", subject, audience)
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"typ": "service",
		"sub": subject,
		"aud": audience,
		"iat": now.Unix(),
		"exp": now.Add(ServiceTokenTTL).Unix(),
	}
	return jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(privateKey)
}

// ParseRSAPrivateKeyPEM decodifica uma chave privada RSA em PEM (PKCS#1 ou
// PKCS#8) pro tipo que SignServiceToken espera.
func ParseRSAPrivateKeyPEM(pemBytes []byte) (*rsa.PrivateKey, error) {
	return jwt.ParseRSAPrivateKeyFromPEM(pemBytes)
}

// ParseRSAPublicKeyPEM decodifica uma chave pública RSA em PEM — usada por
// quem recebe chamada de serviço, pra validar a assinatura.
func ParseRSAPublicKeyPEM(pemBytes []byte) (*rsa.PublicKey, error) {
	return jwt.ParseRSAPublicKeyFromPEM(pemBytes)
}

// LoadRSAPrivateKeyFile lê e decodifica a chave privada RSA de um arquivo PEM.
func LoadRSAPrivateKeyFile(path string) (*rsa.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read private key %s: %w", path, err)
	}
	return ParseRSAPrivateKeyPEM(data)
}

// LoadRSAPublicKeyFile lê e decodifica a chave pública RSA de um arquivo PEM.
func LoadRSAPublicKeyFile(path string) (*rsa.PublicKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read public key %s: %w", path, err)
	}
	return ParseRSAPublicKeyPEM(data)
}
