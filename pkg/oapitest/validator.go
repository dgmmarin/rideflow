// Package oapitest provides contract-test helpers for validating HTTP responses
// against OpenAPI 3.x spec files.
package oapitest

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
)

// Validator checks responses against a loaded OpenAPI spec.
// Use New to construct one, then call ValidateResponse for each test case.
//
// The canonical spec request URL has the form:
//
//	http://localhost<server-path-prefix><operation-path>
//
// e.g. for auth-service.yaml (server: https://api.rideflow.local/v1, path: /auth/otp)
// → http://localhost/v1/auth/otp
type Validator struct {
	router     routers.Router
	serverBase string // e.g. "http://localhost/v1"
}

// New loads an OpenAPI spec from specPath and returns a Validator.
// Fails the test immediately if the spec cannot be loaded or is invalid.
func New(t *testing.T, specPath string) *Validator {
	t.Helper()
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = true
	doc, err := loader.LoadFromFile(specPath)
	if err != nil {
		t.Fatalf("oapitest: load spec %s: %v", specPath, err)
	}

	// Normalize server URLs to http://localhost[/path] so the router matches
	// requests constructed with that origin. Preserves the path prefix so callers
	// can use URL("<server-base><operation-path>") without stripping /v1 etc.
	serverBase := "http://localhost"
	for _, s := range doc.Servers {
		p := extractPath(s.URL)
		s.URL = "http://localhost" + p
		serverBase = "http://localhost" + p
		break // only the first server matters for tests
	}
	if len(doc.Servers) == 0 {
		doc.Servers = openapi3.Servers{{URL: "http://localhost"}}
	}

	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("oapitest: spec validation: %v", err)
	}
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatalf("oapitest: build router: %v", err)
	}
	return &Validator{router: router, serverBase: serverBase}
}

// URL returns the canonical spec URL for the given operation path.
// path should be the path exactly as written in the spec, e.g. "/auth/otp".
// Use this to build the specReq passed to ValidateResponse.
func (v *Validator) URL(path string) string {
	return v.serverBase + path
}

// ValidateResponse asserts that resp conforms to the OpenAPI spec for the
// corresponding request. req must use a URL returned by v.URL(path).
// It buffers and restores resp.Body so callers can still decode it afterwards.
func (v *Validator) ValidateResponse(t *testing.T, req *http.Request, resp *http.Response) {
	t.Helper()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("oapitest: read body: %v", err)
	}
	resp.Body = io.NopCloser(bytes.NewReader(bodyBytes))

	route, pathParams, err := v.router.FindRoute(req)
	if err != nil {
		t.Errorf("oapitest: route not found for %s %s: %v", req.Method, req.URL, err)
		return
	}

	input := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{
			Request:    req,
			PathParams: pathParams,
			Route:      route,
		},
		Status: resp.StatusCode,
		Header: resp.Header,
		Body:   io.NopCloser(bytes.NewReader(bodyBytes)),
		Options: &openapi3filter.Options{
			IncludeResponseStatus: true,
		},
	}

	if err := openapi3filter.ValidateResponse(context.Background(), input); err != nil {
		t.Errorf("oapitest: response does not conform to spec: %v", err)
	}

	// Restore body for the caller.
	resp.Body = io.NopCloser(bytes.NewReader(bodyBytes))
}

// extractPath returns the URL path component, e.g. "/v1" from
// "https://api.rideflow.local/v1", or "" if the URL has no path.
func extractPath(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	p := u.Path
	if p == "/" {
		return ""
	}
	return p
}
