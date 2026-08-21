package device

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"
)

type Service struct {
	repo          Repository
	now           func() time.Time
	maxFutureSkew time.Duration
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo, now: time.Now, maxFutureSkew: time.Minute}
}
func (s *Service) Register(ctx context.Context, r Registration) (Device, error) {
	if err := r.NormalizeAndValidate(); err != nil {
		return Device{}, err
	}
	if r.ID == "" {
		r.ID = newID()
	}
	return s.repo.Create(ctx, r)
}
func (s *Service) Get(ctx context.Context, id string) (Device, error) {
	if id == "" {
		return Device{}, errors.New("device id is required")
	}
	return s.repo.Get(ctx, id)
}
func (s *Service) Heartbeat(ctx context.Context, id string, at time.Time) (Device, error) {
	if id == "" {
		return Device{}, errors.New("device id is required")
	}
	now := s.now().UTC()
	if at.IsZero() {
		at = now
	}
	at = at.UTC()
	if at.After(now.Add(s.maxFutureSkew)) {
		return Device{}, errors.New("synchronized_at cannot be in the future")
	}
	return s.repo.Heartbeat(ctx, id, at)
}
func (s *Service) List(ctx context.Context, f ListFilter) (Page, error) {
	if f.Limit == 0 {
		f.Limit = 50
	}
	if f.Limit < 1 || f.Limit > 200 {
		return Page{}, errors.New("limit must be between 1 and 200")
	}
	if f.Offset < 0 {
		return Page{}, errors.New("offset must not be negative")
	}
	if f.Platform != "" && f.Platform != Windows && f.Platform != MacOS && f.Platform != Linux {
		return Page{}, errors.New("invalid platform")
	}
	if f.Status != "" && f.Status != Active && f.Status != Disabled {
		return Page{}, errors.New("invalid status")
	}
	return s.repo.List(ctx, f)
}
func (s *Service) Inactive(ctx context.Context, after time.Duration, includeNever bool, limit, offset int) (Page, error) {
	if after <= 0 {
		return Page{}, errors.New("inactive_after must be positive")
	}
	if limit == 0 {
		limit = 50
	}
	if limit < 1 || limit > 200 {
		return Page{}, errors.New("limit must be between 1 and 200")
	}
	if offset < 0 {
		return Page{}, errors.New("offset must not be negative")
	}
	return s.repo.Inactive(ctx, s.now().UTC().Add(-after), includeNever, limit, offset)
}
func (s *Service) Summary(ctx context.Context, after time.Duration) (Summary, error) {
	if after <= 0 {
		return Summary{}, errors.New("inactive_after must be positive")
	}
	out, err := s.repo.Summary(ctx, s.now().UTC().Add(-after))
	if err == nil {
		out.InactiveAfter = after.String()
		out.AsOf = s.now().UTC()
	}
	return out, err
}
func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	x := hex.EncodeToString(b)
	return x[0:8] + "-" + x[8:12] + "-" + x[12:16] + "-" + x[16:20] + "-" + x[20:]
}
