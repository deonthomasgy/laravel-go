package httpx

import (
	"encoding/json"
	"net/http"
)

// Response is a framework response that can be written to an HTTP client.
type Response struct {
	Status  int
	Headers http.Header
	Body    []byte
}

// NewResponse creates a response with the supplied status and body.
func NewResponse(status int, body []byte) *Response {
	return &Response{
		Status:  status,
		Headers: make(http.Header),
		Body:    body,
	}
}

// Text creates an HTML response.
func Text(body string) *Response {
	response := NewResponse(http.StatusOK, []byte(body))
	response.Headers.Set("Content-Type", "text/plain; charset=utf-8")
	return response
}

// HTML creates an HTML response.
func HTML(body string) *Response {
	response := NewResponse(http.StatusOK, []byte(body))
	response.Headers.Set("Content-Type", "text/html; charset=utf-8")
	return response
}

// JSON creates a JSON response by marshaling value.
func JSON(status int, value any) *Response {
	body, err := json.Marshal(value)
	if err != nil {
		return JSONError(http.StatusInternalServerError, "response could not be encoded")
	}

	response := NewResponse(status, body)
	response.Headers.Set("Content-Type", "application/json; charset=utf-8")
	return response
}

// JSONError creates a JSON error response.
func JSONError(status int, message string) *Response {
	return JSON(status, map[string]string{"error": message})
}

// Redirect creates a temporary redirect response.
func Redirect(location string) *Response {
	response := NewResponse(http.StatusFound, nil)
	response.Headers.Set("Location", location)
	return response
}

// WithHeader adds a response header and returns the response.
func (r *Response) WithHeader(name, value string) *Response {
	if r.Headers == nil {
		r.Headers = make(http.Header)
	}
	r.Headers.Set(name, value)
	return r
}

// Write writes the response to w.
func (r *Response) Write(w http.ResponseWriter) {
	if r == nil {
		http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
		return
	}

	for name, values := range r.Headers {
		for _, value := range values {
			w.Header().Add(name, value)
		}
	}

	status := r.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(r.Body)
}
