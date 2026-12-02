package httpx

import "net/http"

// NewRequest creates a framework request from a standard HTTP request.
func NewRequest(request *http.Request, params map[string]string) *Request {
	if params == nil {
		params = make(map[string]string)
	}
	return &Request{Request: request, Params: params}
}
