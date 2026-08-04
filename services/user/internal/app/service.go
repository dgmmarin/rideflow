// Package app contains the user-service use-cases.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"rideflow.io/user/internal/domain"
	"rideflow.io/user/internal/ports"
)

// Deps collects all port dependencies.
type Deps struct {
	Profiles  ports.ProfileRepository
	Drivers   ports.DriverRepository
	Documents ports.DocumentRepository
	Events    ports.EventPublisher
	IDs       ports.IDGen
	Clock     ports.Clock
}

// UserService provides the user/profile use-cases.
type UserService struct{ d Deps }

func NewUserService(d Deps) *UserService { return &UserService{d: d} }

// GetProfile returns the caller's profile.
func (s *UserService) GetProfile(ctx context.Context, userID string) (*domain.Profile, error) {
	p, err := s.d.Profiles.FindByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get profile: %w", err)
	}
	return p, nil
}

// UpdateProfile patches the mutable fields of the caller's profile.
func (s *UserService) UpdateProfile(ctx context.Context, userID, displayName string) (*domain.Profile, error) {
	p, err := s.d.Profiles.FindByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get profile: %w", err)
	}
	p.DisplayName = displayName
	if err := s.d.Profiles.Update(ctx, p); err != nil {
		return nil, fmt.Errorf("update profile: %w", err)
	}
	return p, nil
}

// RegisterAsDriver creates a driver profile in PENDING state.
func (s *UserService) RegisterAsDriver(ctx context.Context, userID string) (*domain.DriverProfile, error) {
	// Idempotency: if driver profile already exists, return a clear error.
	if _, err := s.d.Drivers.FindByProfileID(ctx, userID); err == nil {
		return nil, domain.ErrDriverProfileExists
	}

	dp := &domain.DriverProfile{
		ProfileID: userID,
		Status:    domain.DriverStatusPending,
	}
	if err := s.d.Drivers.CreateDriver(ctx, dp); err != nil {
		return nil, fmt.Errorf("create driver profile: %w", err)
	}
	return dp, nil
}

// GetDriverPublicProfile returns the public info for matching/display.
func (s *UserService) GetDriverPublicProfile(ctx context.Context, driverID string) (*DriverPublicProfile, error) {
	p, err := s.d.Profiles.FindByID(ctx, driverID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get profile: %w", err)
	}

	dp, err := s.d.Drivers.FindByProfileID(ctx, driverID)
	if err != nil {
		return nil, fmt.Errorf("get driver profile: %w", err)
	}

	vehicles, err := s.d.Drivers.FindVehiclesByDriver(ctx, driverID)
	if err != nil {
		return nil, fmt.Errorf("get vehicles: %w", err)
	}

	var primaryVehicle *domain.Vehicle
	if len(vehicles) > 0 {
		primaryVehicle = vehicles[0]
	}

	return &DriverPublicProfile{
		Profile: p,
		Driver:  dp,
		Vehicle: primaryVehicle,
	}, nil
}

// AddVehicle attaches a new vehicle to the caller's driver profile.
func (s *UserService) AddVehicle(ctx context.Context, driverID, plate string, pt domain.ProductType) (*domain.Vehicle, error) {
	// Caller must have a driver profile.
	if _, err := s.d.Drivers.FindByProfileID(ctx, driverID); err != nil {
		return nil, fmt.Errorf("driver profile required: %w", err)
	}
	v := &domain.Vehicle{
		ID:          s.d.IDs.New(),
		DriverID:    driverID,
		Plate:       plate,
		ProductType: pt,
	}
	if err := s.d.Drivers.CreateVehicle(ctx, v); err != nil {
		return nil, fmt.Errorf("create vehicle: %w", err)
	}
	return v, nil
}

// UpdateVehicle replaces the mutable fields of a vehicle owned by driverID.
func (s *UserService) UpdateVehicle(ctx context.Context, driverID, vehicleID, plate string, pt domain.ProductType) (*domain.Vehicle, error) {
	v, err := s.d.Drivers.FindVehicleByID(ctx, vehicleID)
	if err != nil {
		return nil, fmt.Errorf("get vehicle: %w", err)
	}
	if v.DriverID != driverID {
		return nil, domain.ErrForbidden
	}
	v.Plate = plate
	v.ProductType = pt
	if err := s.d.Drivers.UpdateVehicle(ctx, v); err != nil {
		return nil, fmt.Errorf("update vehicle: %w", err)
	}
	return v, nil
}

// DriverPublicProfile is a read-model combining profile + driver + vehicle.
type DriverPublicProfile struct {
	Profile *domain.Profile
	Driver  *domain.DriverProfile
	Vehicle *domain.Vehicle // primary vehicle; nil if none
}

// UploadDocument stores a driver's compliance document (US-039).
func (s *UserService) UploadDocument(ctx context.Context, driverID, docType, fileURL string, expiresAt *time.Time) (*domain.Document, error) {
	if _, err := s.d.Drivers.FindByProfileID(ctx, driverID); err != nil {
		return nil, fmt.Errorf("driver profile required: %w", err)
	}
	doc := &domain.Document{
		ID:        s.d.IDs.New(),
		DriverID:  driverID,
		Type:      docType,
		FileURL:   fileURL,
		Status:    domain.DocumentPending,
		ExpiresAt: expiresAt,
		CreatedAt: s.d.Clock.Now(),
	}
	if err := s.d.Documents.Upsert(ctx, doc); err != nil {
		return nil, fmt.Errorf("upsert document: %w", err)
	}
	return doc, nil
}

// ReviewDocument approves or rejects a document (US-040).
func (s *UserService) ReviewDocument(ctx context.Context, docID, reviewerID string, approve bool) (*domain.Document, error) {
	doc, err := s.d.Documents.FindByID(ctx, docID)
	if err != nil {
		return nil, err
	}
	status := domain.DocumentApproved
	if !approve {
		status = domain.DocumentRejected
	}
	now := s.d.Clock.Now()
	if err := s.d.Documents.UpdateStatus(ctx, docID, status, reviewerID, now); err != nil {
		return nil, fmt.Errorf("update status: %w", err)
	}
	doc.Status = status
	doc.ReviewedBy = reviewerID
	doc.ReviewedAt = &now

	if approve && s.d.Events != nil {
		s.checkAndEmitDriverApproved(ctx, doc.DriverID)
	}
	return doc, nil
}

// checkAndEmitDriverApproved publishes DriverApproved if all required docs are approved (US-041).
func (s *UserService) checkAndEmitDriverApproved(ctx context.Context, driverID string) {
	docs, err := s.d.Documents.ListByDriver(ctx, driverID)
	if err != nil {
		return
	}
	approvedTypes := map[string]bool{}
	for _, d := range docs {
		if d.Status == domain.DocumentApproved {
			approvedTypes[d.Type] = true
		}
	}
	for _, required := range domain.RequiredDocumentTypes {
		if !approvedTypes[required] {
			return
		}
	}
	// All required docs approved — update driver status and publish event.
	dp, err := s.d.Drivers.FindByProfileID(ctx, driverID)
	if err != nil {
		return
	}
	if dp.Status == domain.DriverStatusApproved {
		return // already approved, don't re-emit
	}
	dp.Status = domain.DriverStatusApproved
	_ = s.d.Drivers.UpdateDriver(ctx, dp)
	pb, _ := json.Marshal(map[string]string{"driver_id": driverID})
	_ = s.d.Events.Publish(ctx, "user.DriverApproved", pb)
}

// SuspendOnExpiredDocs suspends drivers whose documents have passed their expiry (US-042).
func (s *UserService) SuspendDriver(ctx context.Context, driverID, reason string) error {
	dp, err := s.d.Drivers.FindByProfileID(ctx, driverID)
	if err != nil {
		return err
	}
	if dp.Status == domain.DriverStatusSuspended {
		return nil // idempotent
	}
	dp.Status = domain.DriverStatusSuspended
	return s.d.Drivers.UpdateDriver(ctx, dp)
}
