package middleware

import (
	"crypto/rsa"
	"net/http"
	"strings"

	httphelpers "github.com/felipedenardo/estaby-common/pkg/http"
	"github.com/felipedenardo/estaby-common/pkg/response"
	"github.com/felipedenardo/estaby-common/pkg/security"
	"github.com/gin-gonic/gin"
)

// AccountDeletionHeader é o cabeçalho que leva o comprovante de exclusão da
// conta, ao lado do Authorization com o token de sessão.
const AccountDeletionHeader = "X-Account-Deletion"

// CodeAccountDeletionUnconfirmed é o código da recusa por falta de comprovante
// válido: o web pede de novo o código mandado ao celular da conta.
const CodeAccountDeletionUnconfirmed = "account_deletion_unconfirmed"

type deletionResponse struct {
	response.Standard
	Code string `json:"code"`
}

// RequireAccountDeletionProof protege as rotas que apagam o dado da própria
// pessoa (/me/forget): além da sessão, exige o comprovante de que ela confirmou
// a exclusão da conta no auth-api (security.SignAccountDeletionProof), no
// cabeçalho X-Account-Deletion. Sem isso, qualquer sessão roubada ou um clique
// por engano apagaria o nome da pessoa e cancelaria o clube dela sem o
// código mandado ao celular da conta.
//
// Vai depois do AuthMiddleware, que põe a pessoa da sessão no contexto. O
// comprovante é conferido com a mesma chave pública do token de usuário, e
// precisa ser typ=deletion, estar no prazo e ser da mesma pessoa da sessão.
// Recusa com 403 e o código CodeAccountDeletionUnconfirmed; sem sessão, 401.
//
// Não é embutida em quem chama: ver RequireEstablishmentContext.
//
//go:noinline
func RequireAccountDeletionProof(userTokenPublicKey *rsa.PublicKey) gin.HandlerFunc {
	if userTokenPublicKey == nil {
		panic("middleware.RequireAccountDeletionProof: chave pública do token de usuário é obrigatória")
	}
	return func(c *gin.Context) {
		userID, ok := GetUserID(c)
		if !ok {
			httphelpers.RespondUnauthorized(c, "Sua sessão expirou. Entre de novo.")
			c.Abort()
			return
		}

		raw := strings.TrimSpace(c.GetHeader(AccountDeletionHeader))
		if raw == "" {
			abortDeletionUnconfirmed(c)
			return
		}
		subject, err := security.VerifyAccountDeletionProof(userTokenPublicKey, raw)
		if err != nil || subject != userID {
			abortDeletionUnconfirmed(c)
			return
		}

		c.Next()
	}
}

func abortDeletionUnconfirmed(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusForbidden, deletionResponse{
		Standard: response.Standard{Status: "error", Message: "Confirme de novo a exclusão da conta para continuar."},
		Code:     CodeAccountDeletionUnconfirmed,
	})
}
