// Package httpx contains the HTTP request and response types used by Laravel Go.
package httpx

import (
	"context"
	"net/http"
	"strings"
)

// Request wraps net/http requests with route parameters and convenient accessors.
type Request struct {
	*http.Request

	Params map[string]string
}

// Param returns a route parameter or an empty string when it does not exist.
func (r *Request) Param(name string) string {
	if r == nil {
		return ""
	}
	return r.Params[name]
}

// Query returns the first value of a query-string parameter.
func (r *Request) Query(name string) string {
	if r == nil || r.Request == nil {
		return ""
	}
	return r.URL.Query().Get(name)
}

// Header returns the first value of an HTTP header.
func (r *Request) Header(name string) string {
	if r == nil || r.Request == nil {
		return ""
	}
	return r.Request.Header.Get(name)
}

// IsJSON reports whether the request appears to contain a JSON payload.
func (r *Request) IsJSON() bool {
	return strings.Contains(r.Header("Content-Type"), "application/json")
}

// Context returns the request context.
func (r *Request) Context() context.Context {
	if r == nil || r.Request == nil {
		return context.Background()
	}
	return r.Request.Context()
}
