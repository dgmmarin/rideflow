package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	payhttp "rideflow.io/payment/internal/adapters/http"
	"rideflow.io/payment/internal/domain"
)

type fakeSvc struct {
	method *domain.PaymentMethod
	err    error
}

func (f *fakeSvc) AddPaymentMethod(_ context.Context, _, _, _, _ string) (*domain.PaymentMethod, error) {
	return f.method, f.err
}

func (f *fakeSvc) ListPaymentMethods(_ context.Context, _ string) ([]*domain.PaymentMethod, error) {
	if f.method == nil {
		return nil, f.err
	}
	return []*domain.PaymentMethod{f.method}, f.err
}

func (f *fakeSvc) SetDefaultMethod(_ context.Context, _, _ string) error { return f.err }
func (f *fakeSvc) RemoveMethod(_ context.Context, _, _ string) error     { return f.err }

func (f *fakeSvc) GetLedger(_ context.Context, _ string) ([]*domain.LedgerEntry, error) {
	return nil, f.err
}

func goodMethod() *domain.PaymentMethod {
	return &domain.PaymentMethod{ID: "pm-1", Brand: "visa", Last4: "4242", IsDefault: true}
}

func TestAddMethod_ok(t *testing.T) {
	h := payhttp.NewHandler(&fakeSvc{method: goodMethod()})
	body, _ := json.Marshal(map[string]string{"token": "tok_visa", "brand": "visa", "last4": "4242"})
	req := httptest.NewRequest(http.MethodPost, "/v1/me/payment-methods", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-ID", "user-1")
	rr := httptest.NewRecorder()
	http.HandlerFunc(h.AddMethod).ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body: %s", rr.Code, rr.Body)
	}
}

func TestAddMethod_no_user_id(t *testing.T) {
	h := payhttp.NewHandler(&fakeSvc{})
	req := httptest.NewRequest(http.MethodPost, "/v1/me/payment-methods", nil)
	rr := httptest.NewRecorder()
	http.HandlerFunc(h.AddMethod).ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rr.Code)
	}
}

func TestListMethods_ok(t *testing.T) {
	h := payhttp.NewHandler(&fakeSvc{method: goodMethod()})
	req := httptest.NewRequest(http.MethodGet, "/v1/me/payment-methods", nil)
	req.Header.Set("X-User-ID", "user-1")
	rr := httptest.NewRecorder()
	http.HandlerFunc(h.ListMethods).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	// Spec returns a bare array, not a wrapped object.
	var resp []any
	_ = json.Unmarshal(rr.Body.Bytes(), &resp)
	if len(resp) == 0 {
		t.Fatal("expected at least one payment method in array response")
	}
}

func TestRemoveMethod_no_content(t *testing.T) {
	h := payhttp.NewHandler(&fakeSvc{})
	req := httptest.NewRequest(http.MethodDelete, "/v1/me/payment-methods/pm-1", nil)
	req.Header.Set("X-User-ID", "user-1")
	req.SetPathValue("id", "pm-1")
	rr := httptest.NewRecorder()
	http.HandlerFunc(h.RemoveMethod).ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rr.Code)
	}
}
