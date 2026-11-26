// Package routecheck confere, em teste, a montagem das rotas de um serviço: a
// rota que confere permissão (middleware.RequirePermission) ou papel
// (middleware.RequireRole) precisa ter o :establishmentID no caminho e o
// middleware.RequireEstablishmentContext na cadeia, salvo as da plataforma e as
// exceções que o serviço lista com o motivo.
//
// O motivo da regra: o token de conta do dono (sem unidade) carrega as
// permissões de dono, e quem barra esse token numa rota de negócio é o
// RequireEstablishmentContext com o :establishmentID da rota. Sem o parâmetro
// no caminho, o RequireEstablishmentContext deixa passar direto.
//
// Uso no internal/bootstrap/routes_test.go de cada serviço:
//
//	func TestRotaComPermissaoFicaNaUnidade(t *testing.T) {
//		var deps apiDeps
//		routecheck.FillNilDeps(&deps)
//		routecheck.RequireEstablishmentScope(t, func(api *gin.RouterGroup) { registerRoutes(api, deps) },
//			routecheck.Options{Exceptions: rotasForaDaUnidade})
//	}
package routecheck

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/felipedenardo/chameleon-common/pkg/middleware"
	"github.com/gin-gonic/gin"
)

// BasePath é o grupo em que as rotas são montadas, o mesmo /api/v1 que o
// httpserver.New entrega ao callback do serviço (sem o prefixo do serviço). As
// chaves das exceções usam este caminho: "GET /api/v1/admin/rbac/roles".
const BasePath = "/api/v1"

// DefaultPlatformPrefix é onde ficam as rotas da equipe da plataforma, que
// conferem platform.*: essas não são de unidade nenhuma.
const DefaultPlatformPrefix = BasePath + "/admin/"

const establishmentParam = "/:establishmentID/"

// Options ajusta a conferência.
type Options struct {
	// Exceptions são as rotas que conferem permissão ou papel fora da unidade,
	// cada uma com o motivo: "MÉTODO /api/v1/caminho" → motivo. Uma exceção
	// que não existe mais (ou não confere permissão nem papel) é acusada, para
	// a lista não envelhecer.
	Exceptions map[string]string
	// PlatformPrefix é o prefixo das rotas da plataforma; vazio vale
	// DefaultPlatformPrefix.
	PlatformPrefix string
}

// RequireEstablishmentScope monta as rotas e falha o teste com cada problema
// que Problems encontrar.
func RequireEstablishmentScope(t testing.TB, register func(api *gin.RouterGroup), opts Options) {
	t.Helper()
	for _, problem := range Problems(register, opts) {
		t.Error(problem)
	}
}

// Problems monta as rotas num roteador cujo primeiro middleware anota a cadeia
// de handlers de cada rota e para a requisição ali (nenhum handler roda), faz
// uma chamada de exemplo a cada rota registrada e devolve os problemas
// encontrados, em ordem. Vazio quer dizer em ordem.
//
// Também é problema não enxergar nenhuma rota com permissão ou papel: ou o
// serviço não tem nenhuma (e não precisa do teste), ou a montagem não chegou
// ao register.
func Problems(register func(api *gin.RouterGroup), opts Options) []string {
	platformPrefix := opts.PlatformPrefix
	if platformPrefix == "" {
		platformPrefix = DefaultPlatformPrefix
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	chains := map[string][]string{}
	r.Use(func(c *gin.Context) {
		chains[c.Request.Method+" "+c.FullPath()] = c.HandlerNames()
		c.AbortWithStatus(http.StatusNoContent)
	})
	register(r.Group(BasePath))

	routes := r.Routes()
	sort.Slice(routes, func(i, j int) bool {
		return routes[i].Path+" "+routes[i].Method < routes[j].Path+" "+routes[j].Method
	})

	var problems []string
	used := map[string]bool{}
	checked := 0
	for _, route := range routes {
		key := route.Method + " " + route.Path
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(route.Method, examplePath(route.Path), nil))
		chain, ok := chains[key]
		if !ok {
			problems = append(problems, fmt.Sprintf("%s: a chamada de exemplo caiu em outra rota, e a rota não foi conferida", key))
			continue
		}
		if !hasHandler(chain, requirePermission, requireRole) {
			continue
		}
		checked++
		if _, ok := opts.Exceptions[key]; ok {
			used[key] = true
			continue
		}
		if strings.HasPrefix(route.Path, platformPrefix) {
			continue
		}
		if !strings.Contains(route.Path+"/", establishmentParam) || !hasHandler(chain, requireEstablishmentContext) {
			problems = append(problems, fmt.Sprintf("%s confere permissão ou papel fora do contexto da unidade: ponha a rota sob /:establishmentID com o RequireEstablishmentContext ou justifique nas exceções", key))
		}
	}
	if checked == 0 {
		problems = append(problems, "nenhuma rota confere permissão ou papel: a montagem não chegou às rotas do serviço, ou o teste não enxerga os middlewares do common")
	}

	stale := make([]string, 0, len(opts.Exceptions))
	for key := range opts.Exceptions {
		if !used[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		problems = append(problems, fmt.Sprintf("%s está nas exceções mas não existe ou não confere permissão nem papel: tire da lista", key))
	}
	return problems
}

// Nomes que o gin guarda para os middlewares do common: o fechamento devolvido
// por RequirePermission se chama RequirePermission.func1. Saem da própria
// função, então renomear o middleware não cega a conferência.
var (
	requirePermission           = funcName(middleware.RequirePermission)
	requireRole                 = funcName(middleware.RequireRole)
	requireEstablishmentContext = funcName(middleware.RequireEstablishmentContext)
)

func funcName(fn any) string {
	return runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name()
}

func hasHandler(chain []string, names ...string) bool {
	for _, handler := range chain {
		for _, name := range names {
			if strings.HasPrefix(handler, name+".") {
				return true
			}
		}
	}
	return false
}

// examplePath troca cada parâmetro da rota por um valor que casa com ela e com
// nenhuma rota fixa vizinha.
func examplePath(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		if strings.HasPrefix(part, ":") || strings.HasPrefix(part, "*") {
			parts[i] = "00000000-0000-0000-0000-000000000001"
		}
	}
	return strings.Join(parts, "/")
}

// FillNilDeps dá valor vazio a cada ponteiro e mapa nulo da struct apontada por
// deps (o apiDeps do serviço): montar as rotas só guarda os handlers, não chama
// nenhum deles. Interface nula fica nula: quem a usa na montagem (o
// AuthMiddleware recusa verificador nulo) recebe do teste um valor, ex.:
// struct{ security.TokenVersionChecker }{}.
func FillNilDeps(deps any) {
	v := reflect.ValueOf(deps)
	if v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
		panic("routecheck.FillNilDeps: deps precisa ser ponteiro para struct")
	}
	v = v.Elem()
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		if !field.CanSet() {
			continue
		}
		switch field.Kind() {
		case reflect.Pointer:
			if field.IsNil() {
				field.Set(reflect.New(field.Type().Elem()))
			}
		case reflect.Map:
			if field.IsNil() {
				field.Set(reflect.MakeMap(field.Type()))
			}
		}
	}
}
