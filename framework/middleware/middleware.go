// Package middleware contains reusable HTTP middleware.
package middleware

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/routing"
)

// RequestID adds an X-Request-ID header to every response.
func RequestID() routing.Middleware {
	return func(next routing.Handler) routing.Handler {
		return func(request *httpx.Request) *httpx.Response {
			requestID := request.Header("X-Request-ID")
			if requestID == "" {
				requestID = time.Now().UTC().Format("20060102150405.000000000")
			}
			response := next(request)
			return response.WithHeader("X-Request-ID", requestID)
		}
	}
}

// Recover turns a panic into a 500 response and logs it.
func Recover(logger *slog.Logger) routing.Middleware {
	if logger == nil {
		logger = slog.Default()
	}

	return func(next routing.Handler) routing.Handler {
		return func(request *httpx.Request) (response *httpx.Response) {
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.Error("panic recovered", "panic", recovered, "method", request.Method, "path", request.URL.Path)
					response = httpx.JSONError(http.StatusInternalServerError, "internal server error")
				}
			}()
			return next(request)
		}
	}
}
