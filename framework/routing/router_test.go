package routing_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/routing"
)

func TestRouterMatchesStaticRoute(t *testing.T) {
	router := routing.New()
	router.Get("/users", func(*httpx.Request) *httpx.Response {
		return httpx.Text("users")
	})

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/users", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.Code)
	}
	if response.Body.String() != "users" {
		t.Fatalf("expected users, got %q", response.Body.String())
	}
}

func TestRouterExtractsParameters(t *testing.T) {
	router := routing.New()
	router.Get("/users/{user}/posts/{post}", func(request *httpx.Request) *httpx.Response {
		return httpx.Text(request.Param("user") + ":" + request.Param("post"))
	})

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/users/42/posts/7", nil))

	if response.Body.String() != "42:7" {
		t.Fatalf("expected 42:7, got %q", response.Body.String())
	}
}

func TestStaticRouteTakesPrecedenceOverParameterRoute(t *testing.T) {
	router := routing.New()
	router.Get("/users/{user}", func(*httpx.Request) *httpx.Response {
		return httpx.Text("dynamic")
	})
	router.Get("/users/new", func(*httpx.Request) *httpx.Response {
		return httpx.Text("static")
	})

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/users/new", nil))

	if response.Body.String() != "static" {
		t.Fatalf("expected static route, got %q", response.Body.String())
	}
}

func TestRouterReturnsNotFound(t *testing.T) {
	router := routing.New()
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/missing", nil))

	if response.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", response.Code)
	}
}

func TestGlobalMiddlewareRunsInOrder(t *testing.T) {
	router := routing.New()
	router.Use(func(next routing.Handler) routing.Handler {
		return func(request *httpx.Request) *httpx.Response {
			response := next(request)
			response.Headers.Add("X-Order", "first")
			return response
		}
	})
	router.Use(func(next routing.Handler) routing.Handler {
		return func(request *httpx.Request) *httpx.Response {
			response := next(request)
			response.Headers.Add("X-Order", "second")
			return response
		}
	})
	router.Get("/", func(*httpx.Request) *httpx.Response { return httpx.Text("ok") })

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

	values := response.Header().Values("X-Order")
	if len(values) != 2 || values[0] != "second" || values[1] != "first" {
		t.Fatalf("expected middleware unwinding order second, first; got %v", values)
	}
}
