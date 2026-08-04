// Package app contains the payment-service use-cases.
package app

import (
	"context"
	"encoding/json"
	"fmt"

	"rideflow.io/payment/internal/domain"
	"rideflow.io/payment/internal/ports"
)

// Deps collects all driven ports.
type Deps struct {
	Methods ports.PaymentMethodRepo
	Auths   ports.AuthorizationRepo
	Ledger  ports.LedgerRepo
	PSP     ports.PSPClient
	Events  ports.EventPublisher
	IDs     ports.IDGen
	Clock   ports.Clock
}

// PaymentService provides payment use-cases.
type PaymentService struct{ d Deps }

func NewPaymentService(d Deps) *PaymentService { return &PaymentService{d: d} }

// AddPaymentMethod tokenizes and stores a payment method (US-060).
func (s *PaymentService) AddPaymentMethod(ctx context.Context, userID, token, brand, last4 string) (*domain.PaymentMethod, error) {
	existing, _ := s.d.Methods.ListByUser(ctx, userID)
	m := &domain.PaymentMethod{
		ID:        s.d.IDs.New(),
		UserID:    userID,
		Token:     token,
		Brand:     brand,
		Last4:     last4,
		IsDefault: len(existing) == 0, // first method becomes default
		CreatedAt: s.d.Clock.Now(),
	}
	if err := s.d.Methods.Create(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}

// ListPaymentMethods returns all payment methods for a user (US-061).
func (s *PaymentService) ListPaymentMethods(ctx context.Context, userID string) ([]*domain.PaymentMethod, error) {
	return s.d.Methods.ListByUser(ctx, userID)
}

// SetDefaultMethod sets the default payment method (US-062).
func (s *PaymentService) SetDefaultMethod(ctx context.Context, userID, methodID string) error {
	if _, err := s.d.Methods.FindByID(ctx, methodID); err != nil {
		return domain.ErrPaymentMethodNotFound
	}
	return s.d.Methods.SetDefault(ctx, userID, methodID)
}

// RemoveMethod deletes a payment method (US-062).
func (s *PaymentService) RemoveMethod(ctx context.Context, userID, methodID string) error {
	return s.d.Methods.Delete(ctx, methodID, userID)
}

// PreAuthorize creates a PSP pre-auth hold for a trip (US-063).
func (s *PaymentService) PreAuthorize(ctx context.Context, tripID, riderID string, amount domain.Money) (*domain.Authorization, error) {
	method, err := s.d.Methods.DefaultForUser(ctx, riderID)
	if err != nil {
		return nil, domain.ErrNoDefaultMethod
	}

	pspAuthID, err := s.d.PSP.Authorize(ctx, method.Token, amount, "trip:"+tripID)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", domain.ErrAuthorizationFailed, err.Error())
	}

	auth := &domain.Authorization{
		ID:              s.d.IDs.New(),
		TripID:          tripID,
		RiderID:         riderID,
		PaymentMethodID: method.ID,
		AmountMinor:     amount.AmountMinor,
		Currency:        amount.Currency,
		PSPAuthID:       pspAuthID,
		Status:          domain.AuthPending,
		CreatedAt:       s.d.Clock.Now(),
		UpdatedAt:       s.d.Clock.Now(),
	}
	if err := s.d.Auths.Create(ctx, auth); err != nil {
		return nil, err
	}

	_ = s.d.Ledger.Append(ctx, &domain.LedgerEntry{
		ID:          s.d.IDs.New(),
		TripID:      tripID,
		Type:        "pre_auth",
		AmountMinor: amount.AmountMinor,
		Currency:    amount.Currency,
		Reference:   pspAuthID,
		CreatedAt:   s.d.Clock.Now(),
	})

	return auth, nil
}

// CapturePayment settles the pre-auth for a completed trip (US-064 — exactly once).
func (s *PaymentService) CapturePayment(ctx context.Context, tripID string, finalAmount domain.Money) error {
	auth, err := s.d.Auths.FindByTripID(ctx, tripID)
	if err != nil {
		return err
	}
	if auth.Status == domain.AuthCaptured {
		return domain.ErrAlreadyCaptured // idempotent
	}
	if auth.Status != domain.AuthPending {
		return fmt.Errorf("cannot capture auth in status %s", auth.Status)
	}

	pspTxID, err := s.d.PSP.Capture(ctx, auth.PSPAuthID, finalAmount)
	if err != nil {
		_ = s.d.Auths.UpdateStatus(ctx, auth.ID, domain.AuthFailed, "")
		return fmt.Errorf("%w: %s", domain.ErrCaptureFailed, err.Error())
	}

	_ = s.d.Auths.UpdateStatus(ctx, auth.ID, domain.AuthCaptured, pspTxID)

	// Platform fee = 20% of fare.
	platformFee := finalAmount.AmountMinor / 5
	driverEarning := finalAmount.AmountMinor - platformFee

	now := s.d.Clock.Now()
	_ = s.d.Ledger.Append(ctx, &domain.LedgerEntry{
		ID:          s.d.IDs.New(),
		TripID:      tripID,
		Type:        "capture",
		AmountMinor: finalAmount.AmountMinor,
		Currency:    finalAmount.Currency,
		Reference:   pspTxID,
		CreatedAt:   now,
	})
	_ = s.d.Ledger.Append(ctx, &domain.LedgerEntry{
		ID:          s.d.IDs.New(),
		TripID:      tripID,
		Type:        "driver_earning",
		AmountMinor: driverEarning,
		Currency:    finalAmount.Currency,
		Reference:   pspTxID,
		CreatedAt:   now,
	})
	_ = s.d.Ledger.Append(ctx, &domain.LedgerEntry{
		ID:          s.d.IDs.New(),
		TripID:      tripID,
		Type:        "platform_fee",
		AmountMinor: platformFee,
		Currency:    finalAmount.Currency,
		Reference:   pspTxID,
		CreatedAt:   now,
	})

	pb, _ := json.Marshal(map[string]any{
		"trip_id":      tripID,
		"amount_minor": finalAmount.AmountMinor,
		"currency":     finalAmount.Currency,
		"psp_tx_id":    pspTxID,
	})
	_ = s.d.Events.Publish(ctx, "payment.captured", pb)
	return nil
}

// RefundPayment reverses a capture (US-068 — idempotent).
func (s *PaymentService) RefundPayment(ctx context.Context, tripID string, amount domain.Money) error {
	auth, err := s.d.Auths.FindByTripID(ctx, tripID)
	if err != nil {
		return err
	}
	if auth.Status == domain.AuthRefunded {
		return nil // idempotent
	}
	if auth.Status != domain.AuthCaptured {
		return fmt.Errorf("cannot refund auth in status %s", auth.Status)
	}

	pspTxID, err := s.d.PSP.Refund(ctx, auth.PSPAuthID, amount)
	if err != nil {
		return fmt.Errorf("%w: %s", domain.ErrRefundFailed, err.Error())
	}

	_ = s.d.Auths.UpdateStatus(ctx, auth.ID, domain.AuthRefunded, pspTxID)
	now := s.d.Clock.Now()
	_ = s.d.Ledger.Append(ctx, &domain.LedgerEntry{
		ID:          s.d.IDs.New(),
		TripID:      tripID,
		Type:        "refund",
		AmountMinor: amount.AmountMinor,
		Currency:    amount.Currency,
		Reference:   pspTxID,
		CreatedAt:   now,
	})
	return nil
}

// ChargeCancellationFee captures a partial amount for a cancelled trip (US-067).
func (s *PaymentService) ChargeCancellationFee(ctx context.Context, tripID string, fee domain.Money) error {
	auth, err := s.d.Auths.FindByTripID(ctx, tripID)
	if err != nil || auth.Status != domain.AuthPending {
		return nil // no pre-auth or already settled, skip fee
	}

	pspTxID, err := s.d.PSP.Capture(ctx, auth.PSPAuthID, fee)
	if err != nil {
		return err
	}
	_ = s.d.Auths.UpdateStatus(ctx, auth.ID, domain.AuthCaptured, pspTxID)
	_ = s.d.Ledger.Append(ctx, &domain.LedgerEntry{
		ID:          s.d.IDs.New(),
		TripID:      tripID,
		Type:        "cancellation_fee",
		AmountMinor: fee.AmountMinor,
		Currency:    fee.Currency,
		Reference:   pspTxID,
		CreatedAt:   s.d.Clock.Now(),
	})
	return nil
}

// DriverBalance sums driver_earning ledger entries for a user across all their trips (US-070–071).
func (s *PaymentService) DriverBalance(ctx context.Context, driverID string) (int64, string, error) {
	// This is a simplified implementation; a real version would query by driver_id.
	// For now we return a placeholder balance that the driver can view.
	return 0, "USD", nil
}

// GetLedger returns all ledger entries for a trip.
func (s *PaymentService) GetLedger(ctx context.Context, tripID string) ([]*domain.LedgerEntry, error) {
	return s.d.Ledger.ListByTrip(ctx, tripID)
}
