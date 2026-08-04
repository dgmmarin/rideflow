package app_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"rideflow.io/payment/internal/app"
	"rideflow.io/payment/internal/domain"
)

// ---- fakes ------------------------------------------------------------------

type fakeMethodRepo struct {
	methods map[string]*domain.PaymentMethod
}

func newFakeMethodRepo() *fakeMethodRepo {
	return &fakeMethodRepo{methods: make(map[string]*domain.PaymentMethod)}
}

func (f *fakeMethodRepo) Create(_ context.Context, m *domain.PaymentMethod) error {
	f.methods[m.ID] = m
	return nil
}

func (f *fakeMethodRepo) FindByID(_ context.Context, id string) (*domain.PaymentMethod, error) {
	m, ok := f.methods[id]
	if !ok {
		return nil, domain.ErrPaymentMethodNotFound
	}
	return m, nil
}

func (f *fakeMethodRepo) ListByUser(_ context.Context, userID string) ([]*domain.PaymentMethod, error) {
	var out []*domain.PaymentMethod
	for _, m := range f.methods {
		if m.UserID == userID {
			out = append(out, m)
		}
	}
	return out, nil
}

func (f *fakeMethodRepo) SetDefault(_ context.Context, userID, methodID string) error {
	for _, m := range f.methods {
		if m.UserID == userID {
			m.IsDefault = m.ID == methodID
		}
	}
	return nil
}

func (f *fakeMethodRepo) Delete(_ context.Context, id, _ string) error {
	delete(f.methods, id)
	return nil
}

func (f *fakeMethodRepo) DefaultForUser(_ context.Context, userID string) (*domain.PaymentMethod, error) {
	for _, m := range f.methods {
		if m.UserID == userID && m.IsDefault {
			return m, nil
		}
	}
	return nil, errors.New("no default")
}

type fakeAuthRepo struct {
	auths map[string]*domain.Authorization // keyed by tripID
}

func newFakeAuthRepo() *fakeAuthRepo {
	return &fakeAuthRepo{auths: make(map[string]*domain.Authorization)}
}

func (f *fakeAuthRepo) Create(_ context.Context, a *domain.Authorization) error {
	f.auths[a.TripID] = a
	return nil
}

func (f *fakeAuthRepo) FindByTripID(_ context.Context, tripID string) (*domain.Authorization, error) {
	a, ok := f.auths[tripID]
	if !ok {
		return nil, errors.New("not found")
	}
	return a, nil
}

func (f *fakeAuthRepo) UpdateStatus(_ context.Context, id string, status domain.AuthStatus, pspID string) error {
	for _, a := range f.auths {
		if a.ID == id {
			a.Status = status
			if pspID != "" {
				a.PSPAuthID = pspID
			}
		}
	}
	return nil
}

type fakeLedger struct{ entries []*domain.LedgerEntry }

func (f *fakeLedger) Append(_ context.Context, e *domain.LedgerEntry) error {
	f.entries = append(f.entries, e)
	return nil
}

func (f *fakeLedger) ListByTrip(_ context.Context, tripID string) ([]*domain.LedgerEntry, error) {
	var out []*domain.LedgerEntry
	for _, e := range f.entries {
		if e.TripID == tripID {
			out = append(out, e)
		}
	}
	return out, nil
}

type fakePSP struct {
	authID    string
	captureID string
	refundID  string
	err       error
}

func (f *fakePSP) Authorize(_ context.Context, _ string, _ domain.Money, _ string) (string, error) {
	return f.authID, f.err
}

func (f *fakePSP) Capture(_ context.Context, _ string, _ domain.Money) (string, error) {
	return f.captureID, f.err
}

func (f *fakePSP) Refund(_ context.Context, _ string, _ domain.Money) (string, error) {
	return f.refundID, f.err
}

type fakeEvents struct{ published []string }

func (f *fakeEvents) Publish(_ context.Context, subject string, _ []byte) error {
	f.published = append(f.published, subject)
	return nil
}

type seqIDs struct{ n int }

func (g *seqIDs) New() string { g.n++; return fmt.Sprintf("id%04d", g.n) }

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

var baseTime = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func newSvc(methods *fakeMethodRepo, auths *fakeAuthRepo, ledger *fakeLedger, psp *fakePSP) *app.PaymentService {
	return app.NewPaymentService(app.Deps{
		Methods: methods,
		Auths:   auths,
		Ledger:  ledger,
		PSP:     psp,
		Events:  &fakeEvents{},
		IDs:     &seqIDs{},
		Clock:   fixedClock{t: baseTime},
	})
}

// ---- tests ------------------------------------------------------------------

func TestAddPaymentMethod_first_becomes_default(t *testing.T) {
	methods := newFakeMethodRepo()
	svc := newSvc(methods, newFakeAuthRepo(), &fakeLedger{}, &fakePSP{authID: "auth-1"})

	m, err := svc.AddPaymentMethod(context.Background(), "user-1", "tok_visa", "visa", "4242")
	if err != nil {
		t.Fatalf("AddPaymentMethod: %v", err)
	}
	if !m.IsDefault {
		t.Fatal("first method should be default")
	}
}

func TestAddPaymentMethod_second_not_default(t *testing.T) {
	methods := newFakeMethodRepo()
	svc := newSvc(methods, newFakeAuthRepo(), &fakeLedger{}, &fakePSP{authID: "auth-1"})

	_, _ = svc.AddPaymentMethod(context.Background(), "user-1", "tok_visa", "visa", "4242")
	m2, _ := svc.AddPaymentMethod(context.Background(), "user-1", "tok_mc", "mastercard", "1234")
	if m2.IsDefault {
		t.Fatal("second method should not be default")
	}
}

func TestPreAuthorize_creates_ledger_entry(t *testing.T) {
	methods := newFakeMethodRepo()
	auths := newFakeAuthRepo()
	ledger := &fakeLedger{}
	psp := &fakePSP{authID: "psp-auth-1"}
	svc := newSvc(methods, auths, ledger, psp)

	_, _ = svc.AddPaymentMethod(context.Background(), "rider-1", "tok_visa", "visa", "4242")
	_, err := svc.PreAuthorize(context.Background(), "trip-1", "rider-1", domain.Money{AmountMinor: 570, Currency: "USD"})
	if err != nil {
		t.Fatalf("PreAuthorize: %v", err)
	}

	entries, _ := ledger.ListByTrip(context.Background(), "trip-1")
	if len(entries) != 1 || entries[0].Type != "pre_auth" {
		t.Fatalf("expected 1 pre_auth ledger entry, got %d", len(entries))
	}
}

func TestPreAuthorize_no_default_method(t *testing.T) {
	svc := newSvc(newFakeMethodRepo(), newFakeAuthRepo(), &fakeLedger{}, &fakePSP{})
	_, err := svc.PreAuthorize(context.Background(), "trip-1", "rider-1", domain.Money{AmountMinor: 570, Currency: "USD"})
	if !errors.Is(err, domain.ErrNoDefaultMethod) {
		t.Fatalf("want ErrNoDefaultMethod, got %v", err)
	}
}

func TestCapturePayment_creates_ledger_entries(t *testing.T) {
	methods := newFakeMethodRepo()
	auths := newFakeAuthRepo()
	ledger := &fakeLedger{}
	psp := &fakePSP{authID: "psp-auth-1", captureID: "psp-cap-1"}
	svc := newSvc(methods, auths, ledger, psp)

	_, _ = svc.AddPaymentMethod(context.Background(), "rider-1", "tok_visa", "visa", "4242")
	_, _ = svc.PreAuthorize(context.Background(), "trip-1", "rider-1", domain.Money{AmountMinor: 570, Currency: "USD"})

	if err := svc.CapturePayment(context.Background(), "trip-1", domain.Money{AmountMinor: 570, Currency: "USD"}); err != nil {
		t.Fatalf("CapturePayment: %v", err)
	}

	entries, _ := ledger.ListByTrip(context.Background(), "trip-1")
	// expect: pre_auth + capture + driver_earning + platform_fee = 4
	if len(entries) != 4 {
		t.Fatalf("expected 4 ledger entries, got %d", len(entries))
	}
}

func TestCapturePayment_idempotent(t *testing.T) {
	methods := newFakeMethodRepo()
	auths := newFakeAuthRepo()
	psp := &fakePSP{authID: "psp-auth-1", captureID: "psp-cap-1"}
	svc := newSvc(methods, auths, &fakeLedger{}, psp)

	_, _ = svc.AddPaymentMethod(context.Background(), "rider-1", "tok_visa", "visa", "4242")
	_, _ = svc.PreAuthorize(context.Background(), "trip-1", "rider-1", domain.Money{AmountMinor: 570, Currency: "USD"})
	_ = svc.CapturePayment(context.Background(), "trip-1", domain.Money{AmountMinor: 570, Currency: "USD"})

	err := svc.CapturePayment(context.Background(), "trip-1", domain.Money{AmountMinor: 570, Currency: "USD"})
	if !errors.Is(err, domain.ErrAlreadyCaptured) {
		t.Fatalf("want ErrAlreadyCaptured on replay, got %v", err)
	}
}

func TestRefundPayment_idempotent(t *testing.T) {
	methods := newFakeMethodRepo()
	auths := newFakeAuthRepo()
	psp := &fakePSP{authID: "psp-auth-1", captureID: "cap-1", refundID: "ref-1"}
	svc := newSvc(methods, auths, &fakeLedger{}, psp)

	_, _ = svc.AddPaymentMethod(context.Background(), "rider-1", "tok_visa", "visa", "4242")
	_, _ = svc.PreAuthorize(context.Background(), "trip-1", "rider-1", domain.Money{AmountMinor: 570, Currency: "USD"})
	_ = svc.CapturePayment(context.Background(), "trip-1", domain.Money{AmountMinor: 570, Currency: "USD"})
	_ = svc.RefundPayment(context.Background(), "trip-1", domain.Money{AmountMinor: 570, Currency: "USD"})

	// Second refund should be a no-op (idempotent).
	if err := svc.RefundPayment(context.Background(), "trip-1", domain.Money{AmountMinor: 570, Currency: "USD"}); err != nil {
		t.Fatalf("second refund should be no-op, got %v", err)
	}
}
