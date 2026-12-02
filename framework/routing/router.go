// Package routing provides Laravel-style HTTP routing.
package routing

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/deonthomasgy/laravel-go/framework/httpx"
)

// Handler handles an HTTP request.
type Handler func(*httpx.Request) *httpx.Response

// Middleware wraps a handler with additional behavior.
type Middleware func(Handler) Handler

// Route describes a registered HTTP route.
type Route struct {
	Method     string
	Pattern    string
	Handler    Handler
	Name       string
	Middleware []Middleware
}

// Router registers and dispatches HTTP routes.
type Router struct {
	routes     []*Route
	middleware []Middleware
	notFound   Handler
}

// New creates an empty router.
func New() *Router {
	return &Router{
		notFound: func(*httpx.Request) *httpx.Response {
			return httpx.JSONError(http.StatusNotFound, "route not found")
		},
	}
}

// Use registers global middleware. Middleware runs in registration order.
func (r *Router) Use(middleware ...Middleware) {
	r.middleware = append(r.middleware, middleware...)
}

// Handle registers a route for a method.
func (r *Router) Handle(method, pattern string, handler Handler) *Route {
	route := &Route{
		Method:  strings.ToUpper(method),
		Pattern: normalizePattern(pattern),
		Handler: handler,
	}
	r.routes = append(r.routes, route)
	return route
}

// Get registers a GET route.
func (r *Router) Get(pattern string, handler Handler) *Route {
	return r.Handle(http.MethodGet, pattern, handler)
}

// Post registers a POST route.
func (r *Router) Post(pattern string, handler Handler) *Route {
	return r.Handle(http.MethodPost, pattern, handler)
}

// Put registers a PUT route.
func (r *Router) Put(pattern string, handler Handler) *Route {
	return r.Handle(http.MethodPut, pattern, handler)
}

// Patch registers a PATCH route.
func (r *Router) Patch(pattern string, handler Handler) *Route {
	return r.Handle(http.MethodPatch, pattern, handler)
}

// Delete registers a DELETE route.
func (r *Router) Delete(pattern string, handler Handler) *Route {
	return r.Handle(http.MethodDelete, pattern, handler)
}

// Any registers a route for all common HTTP methods.
func (r *Router) Any(pattern string, handler Handler) *Route {
	route := &Route{Pattern: normalizePattern(pattern), Handler: handler}
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		copy := *route
		copy.Method = method
		r.routes = append(r.routes, &copy)
	}
	return route
}

// SetName assigns a name to a route and returns it.
func (r *Route) SetName(name string) *Route {
	r.Name = name
	return r
}

// Use assigns route middleware and returns the route.
func (r *Route) Use(middleware ...Middleware) *Route {
	r.Middleware = append(r.Middleware, middleware...)
	return r
}

// Fallback sets the handler used when no route matches.
func (r *Router) Fallback(handler Handler) {
	r.notFound = handler
}

// Routes returns all registered routes in registration order.
func (r *Router) Routes() []*Route {
	return append([]*Route(nil), r.routes...)
}

// ServeHTTP implements http.Handler.
func (r *Router) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	route, params := r.match(request.Method, request.URL.Path)
	if route == nil {
		r.notFound(httpx.NewRequest(request, params)).Write(w)
		return
	}

	wrapped := route.Handler
	for i := len(route.Middleware) - 1; i >= 0; i-- {
		wrapped = route.Middleware[i](wrapped)
	}
	for i := len(r.middleware) - 1; i >= 0; i-- {
		wrapped = r.middleware[i](wrapped)
	}

	wrapped(httpx.NewRequest(request, params)).Write(w)
}

func (r *Router) match(method, path string) (*Route, map[string]string) {
	var best *Route
	bestParams := map[string]string{}
	bestScore := -1

	for _, route := range r.routes {
		if route.Method != method && !(method == http.MethodHead && route.Method == http.MethodGet) {
			continue
		}
		params, ok := matchPattern(route.Pattern, path)
		if !ok {
			continue
		}

		// Prefer static routes over parameterized routes regardless of
		// registration order. Ties preserve registration order.
		score := len(params)
		if best == nil || score < bestScore {
			best = route
			bestParams = params
			bestScore = score
		}
	}
	return best, bestParams
}

func matchPattern(pattern, path string) (map[string]string, bool) {
	patternParts := strings.Split(strings.Trim(pattern, "/"), "/")
	pathParts := strings.Split(strings.Trim(path, "/"), "/")
	params := make(map[string]string)

	for i, patternPart := range patternParts {
		if i >= len(pathParts) {
			return nil, false
		}
		if strings.HasPrefix(patternPart, "{") && strings.HasSuffix(patternPart, "}") {
			name := strings.Trim(patternPart, "{}")
			if name == "" {
				return nil, false
			}
			params[name] = pathParts[i]
			continue
		}
		if patternPart != pathParts[i] {
			return nil, false
		}
	}

	if len(patternParts) != len(pathParts) {
		return nil, false
	}
	return params, true
}

func normalizePattern(pattern string) string {
	if pattern == "" {
		return "/"
	}
	if !strings.HasPrefix(pattern, "/") {
		pattern = "/" + pattern
	}
	if len(pattern) > 1 {
		pattern = strings.TrimRight(pattern, "/")
	}
	return pattern
}

// RouteList returns a stable, human-readable route listing.
func RouteList(routes []*Route) string {
	copy := append([]*Route(nil), routes...)
	sort.SliceStable(copy, func(i, j int) bool {
		if copy[i].Pattern == copy[j].Pattern {
			return copy[i].Method < copy[j].Method
		}
		return copy[i].Pattern < copy[j].Pattern
	})

	var output strings.Builder
	for _, route := range copy {
		name := route.Name
		if name == "" {
			name = "-"
		}
		fmt.Fprintf(&output, "%-7s %-30s %s\n", route.Method, route.Pattern, name)
	}
	return output.String()
}
