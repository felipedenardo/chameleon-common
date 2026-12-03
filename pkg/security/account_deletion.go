package security

import (
	"crypto/rsa"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// AccountDeletionProofTTL é a vida do comprovante de exclusão: o bastante para
// o web apagar o dado em todos os serviços depois que o auth conferiu o código
// mandado ao celular da conta, curto para não servir de licença guardada.
const AccountDeletionProofTTL = 10 * time.Minute

// accountDeletionType separa o comprovante dos tokens de sessão, assinados com
// a mesma chave: o AuthMiddleware só aceita typ=access, e quem confere o
// comprovante só aceita typ=deletion.
const accountDeletionType = "deletion"

// ErrInvalidAccountDeletionProof é o comprovante que não vale: assinatura de
// outra chave, vencido, sem validade, de outro tipo ou sem a pessoa.
var ErrInvalidAccountDeletionProof = errors.New("invalid account deletion proof")

// SignAccountDeletionProof emite o comprovante de que a pessoa confirmou a
// exclusão da própria conta (o código mandado ao celular dela): JWT RS256 com
// typ=deletion, o id dela no sub e vida de AccountDeletionProofTTL. Assinado
// com a chave PRIVADA do token de usuário, que só o auth-api tem; os serviços
// conferem com a pública que já carregam (VerifyAccountDeletionProof).
func SignAccountDeletionProof(userTokenPrivateKey *rsa.PrivateKey, userID string) (string, error) {
	if userTokenPrivateKey == nil {
		return "", errors.New("sign account deletion proof: private key not loaded")
	}
	if strings.TrimSpace(userID) == "" {
		return "", errors.New("sign account deletion proof: user id is required")
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"typ": accountDeletionType,
		"sub": userID,
		"iat": now.Unix(),
		"exp": now.Add(AccountDeletionProofTTL).Unix(),
	}
	return jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(userTokenPrivateKey)
}

// VerifyAccountDeletionProof confere o comprovante e devolve de quem ele é.
// Quem chama compara o resultado com o sub da sessão.
func VerifyAccountDeletionProof(userTokenPublicKey *rsa.PublicKey, raw string) (string, error) {
	if userTokenPublicKey == nil {
		return "", errors.New("verify account deletion proof: public key not loaded")
	}
	parser := jwt.NewParser(jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}), jwt.WithExpirationRequired())
	claims := jwt.MapClaims{}
	if _, err := parser.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) {
		return userTokenPublicKey, nil
	}); err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidAccountDeletionProof, err)
	}
	if typ, _ := claims["typ"].(string); typ != accountDeletionType {
		return "", fmt.Errorf("%w: typ %q", ErrInvalidAccountDeletionProof, typ)
	}
	subject, _ := claims["sub"].(string)
	if strings.TrimSpace(subject) == "" {
		return "", fmt.Errorf("%w: no subject", ErrInvalidAccountDeletionProof)
	}
	return subject, nil
}
