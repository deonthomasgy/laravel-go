// Package testing provides helpers for testing Laravel Go applications.
package testing

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/deonthomasgy/laravel-go/framework/foundation"
)

// Request performs an in-memory HTTP request against an application.
func Request(t *testing.T, app *foundation.Application, method, target string) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequest(method, target, nil)
	recorder := httptest.NewRecorder()
	app.Handler().ServeHTTP(recorder, request)
	return recorder
}

// AssertStatus fails the test when the response status differs from expected.
func AssertStatus(t *testing.T, recorder *httptest.ResponseRecorder, expected int) {
	t.Helper()

	if recorder.Code != expected {
		t.Fatalf("expected status %d, got %d; body: %s", expected, recorder.Code, recorder.Body.String())
	}
}

// AssertJSON fails the test when the response does not contain the expected
// JSON value at the supplied top-level key.
func AssertJSON(t *testing.T, recorder *httptest.ResponseRecorder, key string, expected any) {
	t.Helper()

	if contentType := recorder.Header().Get("Content-Type"); contentType != "application/json; charset=utf-8" {
		t.Fatalf("expected JSON content type, got %q", contentType)
	}

	var payload map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode JSON response: %v", err)
	}

	actual, exists := payload[key]
	if !exists {
		t.Fatalf("expected JSON key %q", key)
	}
	if actual != expected {
		t.Fatalf("expected %q to equal %#v, got %#v", key, expected, actual)
	}
}
