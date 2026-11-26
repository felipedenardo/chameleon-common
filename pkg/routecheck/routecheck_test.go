package routecheck_test

import (
	"crypto/rsa"
	"strings"
	"testing"

	"github.com/felipedenardo/chameleon-common/pkg/middleware"
	"github.com/felipedenardo/chameleon-common/pkg/routecheck"
	"github.com/felipedenardo/chameleon-common/pkg/security"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func handler(c *gin.Context) {}

// tenantRoutes é a montagem certa: o grupo da unidade com o contexto, a
// plataforma em /admin, uma rota só logada fora da unidade e a rota interna.
func tenantRoutes(api *gin.RouterGroup) {
	tenant := api.Group("/:establishmentID", middleware.RequireEstablishmentContext())
	tenant.GET("/stats", middleware.RequirePermission("dashboard.read"), handler)
	tenant.PUT("/settings/*path", middleware.RequireRole("owner"), handler)
	tenant.GET("/me", handler)

	admin := api.Group("/admin", middleware.RequirePermission("platform.*"))
	admin.GET("/establishments", handler)

	api.POST("/me/forget", handler)
	api.GET("/internal/x", handler)
}

func TestProblems_MontagemCertaPassa(t *testing.T) {
	require.Empty(t, routecheck.Problems(tenantRoutes, routecheck.Options{}))
	routecheck.RequireEstablishmentScope(t, tenantRoutes, routecheck.Options{})
}

func TestProblems_AcusaARotaForaDaUnidade(t *testing.T) {
	cases := map[string]struct {
		register func(api *gin.RouterGroup)
		route    string
	}{
		"permissão sem :establishmentID": {func(api *gin.RouterGroup) {
			api.GET("/me/coisa", middleware.RequirePermission("x"), handler)
		}, "GET /api/v1/me/coisa"},
		"papel sem :establishmentID": {func(api *gin.RouterGroup) {
			api.POST("/contrato", middleware.RequireRole("owner"), handler)
		}, "POST /api/v1/contrato"},
		":establishmentID sem o RequireEstablishmentContext": {func(api *gin.RouterGroup) {
			api.GET("/:establishmentID/stats", middleware.RequirePermission("x"), handler)
		}, "GET /api/v1/:establishmentID/stats"},
		"RequireEstablishmentContext sem o :establishmentID": {func(api *gin.RouterGroup) {
			api.Group("/unidade", middleware.RequireEstablishmentContext()).GET("/stats", middleware.RequirePermission("x"), handler)
		}, "GET /api/v1/unidade/stats"},
		"outro nome de parâmetro": {func(api *gin.RouterGroup) {
			api.Group("/:id", middleware.RequireEstablishmentContext()).GET("/stats", middleware.RequirePermission("x"), handler)
		}, "GET /api/v1/:id/stats"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			problems := routecheck.Problems(tc.register, routecheck.Options{})

			require.Len(t, problems, 1)
			require.True(t, strings.HasPrefix(problems[0], tc.route+" confere permissão ou papel fora do contexto da unidade"), problems[0])
		})
	}
}

func TestProblems_Excecoes(t *testing.T) {
	register := func(api *gin.RouterGroup) {
		tenantRoutes(api)
		api.GET("/rbac/roles", middleware.RequirePermission("rbac.view.all"), handler)
	}

	t.Run("exceção listada passa", func(t *testing.T) {
		problems := routecheck.Problems(register, routecheck.Options{Exceptions: map[string]string{
			"GET /api/v1/rbac/roles": "catálogo dos papéis, igual para todas as unidades",
		}})

		require.Empty(t, problems)
	})
	t.Run("exceção que não existe ou não confere permissão é acusada", func(t *testing.T) {
		problems := routecheck.Problems(register, routecheck.Options{Exceptions: map[string]string{
			"GET /api/v1/rbac/roles":     "catálogo",
			"GET /api/v1/sumiu":          "rota apagada",
			"POST /api/v1/me/forget":     "rota só logada",
			"DELETE /api/v1/rbac/roles":  "outro método",
			"GET /api/v1/internal/x":     "rota interna",
			"GET /api/v1/admin/qualquer": "da plataforma",
		}})

		require.Len(t, problems, 5)
		for _, problem := range problems {
			require.Contains(t, problem, "está nas exceções mas não existe ou não confere permissão nem papel")
		}
		require.True(t, strings.HasPrefix(problems[0], "DELETE /api/v1/rbac/roles"), "em ordem")
	})
}

func TestProblems_PrefixoDaPlataforma(t *testing.T) {
	register := func(api *gin.RouterGroup) {
		tenantRoutes(api)
		api.GET("/plataforma/planos", middleware.RequirePermission("platform.*"), handler)
	}

	problems := routecheck.Problems(register, routecheck.Options{})
	require.Len(t, problems, 1, "fora do prefixo padrão é rota de unidade")
	require.True(t, strings.HasPrefix(problems[0], "GET /api/v1/plataforma/planos "), problems[0])

	problems = routecheck.Problems(register, routecheck.Options{PlatformPrefix: "/api/v1/plataforma/"})
	require.Len(t, problems, 1, "com o prefixo próprio, /admin deixa de ser da plataforma")
	require.True(t, strings.HasPrefix(problems[0], "GET /api/v1/admin/establishments "), problems[0])
}

// Sem nenhuma rota com permissão ou papel, a conferência não conferiu nada: a
// montagem não chegou às rotas, ou os nomes dos middlewares mudaram.
func TestProblems_SemNenhumaRotaComPermissaoEProblema(t *testing.T) {
	problems := routecheck.Problems(func(api *gin.RouterGroup) {
		api.GET("/me", handler)
	}, routecheck.Options{})

	require.Len(t, problems, 1)
	require.Contains(t, problems[0], "nenhuma rota confere permissão ou papel")
}

// A cadeia de verdade de um serviço: AuthMiddleware no grupo, guardas do plano,
// rota interna com o token de serviço e a do comprovante de exclusão. As
// dependências vêm vazias do FillNilDeps.
func TestProblems_ComOsMiddlewaresDeVerdade(t *testing.T) {
	type apiDeps struct {
		UserTokenKey *rsa.PublicKey
		TrustedKeys  map[string]*rsa.PublicKey
		Revocation   *security.RedisRevocationChecker
	}
	var deps apiDeps
	routecheck.FillNilDeps(&deps)

	register := func(api *gin.RouterGroup) {
		auth := middleware.AuthMiddleware(deps.UserTokenKey, deps.Revocation, deps.Revocation)
		tenant := api.Group("/:establishmentID", auth, middleware.RequireEstablishmentContext(), middleware.RequireActivePlan())
		tenant.GET("/products", middleware.RequireModule("inventory"), middleware.RequirePermission("inventory.read"), handler)
		tenant.POST("/me/forget", middleware.RequireAccountDeletionProof(deps.UserTokenKey), handler)
		api.Group("/internal", middleware.ServiceTokenMiddleware("chameleon-inventory-api", deps.TrustedKeys)).GET("/x", handler)
	}

	require.Empty(t, routecheck.Problems(register, routecheck.Options{}))
}

func TestFillNilDeps(t *testing.T) {
	type handlerDeps struct{ name string }
	type apiDeps struct {
		Handler  *handlerDeps
		Keys     map[string]*rsa.PublicKey
		Checker  security.TokenVersionChecker
		Name     string
		private  *handlerDeps
		Existing *handlerDeps
	}
	existing := &handlerDeps{name: "já tinha"}
	deps := apiDeps{Existing: existing}

	routecheck.FillNilDeps(&deps)

	require.NotNil(t, deps.Handler)
	require.NotNil(t, deps.Keys)
	require.Nil(t, deps.Checker, "interface nula fica nula")
	require.Nil(t, deps.private, "campo não exportado fica como está")
	require.Same(t, existing, deps.Existing, "o que já veio preenchido fica")
	require.Panics(t, func() { routecheck.FillNilDeps(deps) })
}
