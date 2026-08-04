package http_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
	payhttp "rideflow.io/payment/internal/adapters/http"
	"rideflow.io/payment/internal/domain"
	"rideflow.io/pkg/oapitest"
)

func paymentSpecPath() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "../../../../../api/openapi/payment-service.yaml")
}

func newPaymentMux(svc payhttp.PaymentSvc) http.Handler {
	h := payhttp.NewHandler(svc)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/me/payment-methods", h.AddMethod)
	mux.HandleFunc("GET /v1/me/payment-methods", h.ListMethods)
	mux.HandleFunc("DELETE /v1/me/payment-methods/{id}", h.RemoveMethod)
	return mux
}

func doPaymentPost(t *testing.T, srv *httptest.Server, path, body, userID string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, srv.URL+path, bytes.NewBufferString(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if userID != "" {
		req.Header.Set("X-User-ID", userID)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func doPaymentGet(t *testing.T, srv *httptest.Server, path, userID string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
	require.NoError(t, err)
	if userID != "" {
		req.Header.Set("X-User-ID", userID)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// TestContract_AddPaymentMethod_201 verifies the 201 response matches PaymentMethod schema.
func TestContract_AddPaymentMethod_201(t *testing.T) {
	v := oapitest.New(t, paymentSpecPath())
	method := &domain.PaymentMethod{
		ID:        "pm-a1b2c3d4-0001",
		Brand:     "visa",
		Last4:     "4242",
		IsDefault: false,
	}
	srv := httptest.NewServer(newPaymentMux(&fakeSvc{method: method}))
	defer srv.Close()

	resp := doPaymentPost(t, srv, "/v1/me/payment-methods",
		`{"token":"tok_visa","brand":"visa","last4":"4242"}`, "user-1")

	specReq, _ := http.NewRequest(http.MethodPost, v.URL("/payment-methods"), nil)
	v.ValidateResponse(t, specReq, resp)
}

// TestContract_ListPaymentMethods_200 verifies the 200 list response.
func TestContract_ListPaymentMethods_200(t *testing.T) {
	v := oapitest.New(t, paymentSpecPath())
	method := &domain.PaymentMethod{
		ID:        "pm-a1b2c3d4-0001",
		Brand:     "mastercard",
		Last4:     "5555",
		IsDefault: true,
	}
	srv := httptest.NewServer(newPaymentMux(&fakeSvc{method: method}))
	defer srv.Close()

	resp := doPaymentGet(t, srv, "/v1/me/payment-methods", "user-1")

	specReq, _ := http.NewRequest(http.MethodGet, v.URL("/payment-methods"), nil)
	v.ValidateResponse(t, specReq, resp)
}
