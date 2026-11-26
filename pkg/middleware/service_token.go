package middleware

import (
	"crypto/rsa"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// ServiceTokenMiddleware valida um token de serviço (claim typ=service, RS256)
// assinado pela chave PRIVADA do serviço chamador — protege rotas internas
// service-to-service. Emitido por security.SignServiceToken do lado que chama.
//
// self é o nome deste serviço (ex.: "chameleon-establishment-api"): o token
// precisa ter exatamente ele no aud. Sem isso, quem recebesse uma chamada
// poderia repetir o token contra outro serviço que confia no mesmo chamador.
//
// trustedKeys mapeia o subject esperado (ex.: "chameleon-auth-api") pra chave
// pública correspondente; um token cujo `sub` não estiver no mapa é rejeitado,
// mesmo que a assinatura seja válida contra outra chave qualquer.
func ServiceTokenMiddleware(self string, trustedKeys map[string]*rsa.PublicKey) gin.HandlerFunc {
	// Falha no boot: sem o próprio nome, todo token seria recusado, ou, se a
	// conferência fosse pulada, aceito de qualquer destino.
	if strings.TrimSpace(self) == "" {
		panic("middleware.ServiceTokenMiddleware: o nome do próprio serviço é obrigatório")
	}
	parser := jwt.NewParser(jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}), jwt.WithExpirationRequired())

	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if !strings.HasPrefix(authHeader, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "service token required"})
			return
		}

		tokenString := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))

		// Lê o subject sem verificar assinatura ainda — só pra escolher qual
		// chave pública usar na verificação real logo abaixo.
		unverifiedClaims := jwt.MapClaims{}
		if _, _, err := parser.ParseUnverified(tokenString, unverifiedClaims); err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "invalid service token"})
			return
		}
		subject, _ := unverifiedClaims["sub"].(string)
		publicKey, trusted := trustedKeys[subject]
		if !trusted {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "untrusted service"})
			return
		}

		claims := jwt.MapClaims{}
		token, err := parser.ParseWithClaims(tokenString, claims, func(*jwt.Token) (interface{}, error) {
			return publicKey, nil
		})
		if err != nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "invalid service token"})
			return
		}
		if typ, _ := claims["typ"].(string); typ != "service" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "not a service token"})
			return
		}
		if audience, err := claims.GetAudience(); err != nil || len(audience) != 1 || audience[0] != self {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "service token for another service"})
			return
		}

		c.Next()
	}
}
