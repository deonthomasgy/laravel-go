package foundation_test

import (
	"net/http"
	"testing"

	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/routing"
	testhelper "github.com/deonthomasgy/laravel-go/framework/testing"
)

func TestApplicationRegistersHealthRoute(t *testing.T) {
	app := foundation.New(func(router *routing.Router) {
		router.Get("/", func(*httpx.Request) *httpx.Response { return httpx.Text("welcome") })
	})

	response := testhelper.Request(t, app, http.MethodGet, "/up")
	testhelper.AssertStatus(t, response, http.StatusOK)
	testhelper.AssertJSON(t, response, "status", "ok")
}

func TestApplicationConfiguresRoutes(t *testing.T) {
	app := foundation.New(func(router *routing.Router) {
		router.Get("/hello/{name}", func(request *httpx.Request) *httpx.Response {
			return httpx.Text("Hello, " + request.Param("name"))
		})
	})

	response := testhelper.Request(t, app, http.MethodGet, "/hello/Thomas")
	testhelper.AssertStatus(t, response, http.StatusOK)
	if response.Body.String() != "Hello, Thomas" {
		t.Fatalf("unexpected body %q", response.Body.String())
	}
}
