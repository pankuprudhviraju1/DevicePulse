package device

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

type memoryRepo struct {
	mu      sync.Mutex
	devices map[string]Device
	now     time.Time
}

func newMemoryRepo(now time.Time) *memoryRepo {
	return &memoryRepo{devices: map[string]Device{}, now: now}
}
func (m *memoryRepo) Create(_ context.Context, r Registration) (Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.devices[r.ID]; ok {
		return Device{}, ErrConflict
	}
	d := Device{ID: r.ID, Hostname: r.Hostname, Platform: r.Platform, OSVersion: r.OSVersion, Owner: r.Owner, Status: Active, CreatedAt: m.now, UpdatedAt: m.now}
	m.devices[d.ID] = d
	return d, nil
}
func (m *memoryRepo) Get(_ context.Context, id string) (Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devices[id]
	if !ok {
		return Device{}, ErrNotFound
	}
	return d, nil
}
func (m *memoryRepo) Heartbeat(_ context.Context, id string, at time.Time) (Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devices[id]
	if !ok {
		return Device{}, ErrNotFound
	}
	if d.LastSyncAt == nil || at.After(*d.LastSyncAt) {
		d.LastSyncAt = &at
	}
	m.devices[id] = d
	return d, nil
}
func (m *memoryRepo) List(_ context.Context, f ListFilter) (Page, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var all []Device
	for _, d := range m.devices {
		if f.Platform != "" && d.Platform != f.Platform {
			continue
		}
		if f.Status != "" && d.Status != f.Status {
			continue
		}
		if f.Search != "" && !strings.Contains(d.Hostname, f.Search) && !strings.Contains(d.Owner, f.Search) {
			continue
		}
		all = append(all, d)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	total := len(all)
	end := min(f.Offset+f.Limit, total)
	if f.Offset >= total {
		all = []Device{}
	} else {
		all = all[f.Offset:end]
	}
	return Page{all, total, f.Limit, f.Offset}, nil
}
func (m *memoryRepo) Inactive(_ context.Context, cutoff time.Time, includeNever bool, limit, offset int) (Page, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var all []Device
	for _, d := range m.devices {
		if d.LastSyncAt == nil && includeNever || d.LastSyncAt != nil && d.LastSyncAt.Before(cutoff) {
			all = append(all, d)
		}
	}
	return Page{Devices: all, Total: len(all), Limit: limit, Offset: offset}, nil
}
func (m *memoryRepo) Summary(_ context.Context, cutoff time.Time) (Summary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := Summary{ByPlatform: map[Platform]int{}}
	for _, d := range m.devices {
		s.Total++
		s.ByPlatform[d.Platform]++
		if d.LastSyncAt == nil {
			s.NeverSynced++
		} else if d.LastSyncAt.Before(cutoff) {
			s.Inactive++
		} else {
			s.Healthy++
		}
	}
	return s, nil
}

func serviceAt(t time.Time) (*Service, *memoryRepo) {
	r := newMemoryRepo(t)
	s := NewService(r)
	s.now = func() time.Time { return t }
	return s, r
}
func validRegistration(id string) Registration {
	return Registration{ID: id, Hostname: "workstation-1", Platform: Linux, OSVersion: "24.04", Owner: "dev@example.test"}
}

func TestRegisterValidationAndDuplicate(t *testing.T) {
	s, _ := serviceAt(time.Now())
	if _, err := s.Register(context.Background(), Registration{Hostname: "x", Platform: "plan9", OSVersion: "1", Owner: "a"}); err == nil {
		t.Fatal("expected unsupported platform error")
	}
	in := validRegistration("one")
	if _, err := s.Register(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Register(context.Background(), in); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
}
func TestHeartbeatRejectsFutureAndNeverMovesBackward(t *testing.T) {
	now := time.Date(2026, 8, 21, 10, 0, 0, 0, time.UTC)
	s, _ := serviceAt(now)
	if _, err := s.Register(context.Background(), validRegistration("one")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Heartbeat(context.Background(), "one", now.Add(2*time.Minute)); err == nil {
		t.Fatal("expected future timestamp error")
	}
	newest := now.Add(-time.Minute)
	if _, err := s.Heartbeat(context.Background(), "one", newest); err != nil {
		t.Fatal(err)
	}
	d, err := s.Heartbeat(context.Background(), "one", now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !d.LastSyncAt.Equal(newest) {
		t.Fatalf("stale heartbeat moved timestamp backward: %v", d.LastSyncAt)
	}
}
func TestConcurrentHeartbeatsKeepNewestTimestamp(t *testing.T) {
	now := time.Date(2026, 8, 21, 10, 0, 0, 0, time.UTC)
	s, _ := serviceAt(now)
	_, _ = s.Register(context.Background(), validRegistration("one"))
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _ = s.Heartbeat(context.Background(), "one", now.Add(-time.Duration(i)*time.Second))
		}(i)
	}
	wg.Wait()
	d, _ := s.Get(context.Background(), "one")
	if !d.LastSyncAt.Equal(now) {
		t.Fatalf("got %v, want %v", d.LastSyncAt, now)
	}
}
func TestInactiveIncludesNeverSyncedDeliberately(t *testing.T) {
	now := time.Date(2026, 8, 21, 10, 0, 0, 0, time.UTC)
	s, _ := serviceAt(now)
	_, _ = s.Register(context.Background(), validRegistration("never"))
	_, _ = s.Register(context.Background(), validRegistration("old"))
	_, _ = s.Heartbeat(context.Background(), "old", now.Add(-90*24*time.Hour))
	page, err := s.Inactive(context.Background(), 60*24*time.Hour, true, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 {
		t.Fatalf("got %d inactive devices, want 2", page.Total)
	}
	page, err = s.Inactive(context.Background(), 60*24*time.Hour, false, 50, 0)
	if err != nil || page.Total != 1 {
		t.Fatalf("exclude-never got total=%d err=%v", page.Total, err)
	}
}
func TestNotFound(t *testing.T) {
	s, _ := serviceAt(time.Now())
	if _, err := s.Get(context.Background(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
	if _, err := s.Heartbeat(context.Background(), "missing", time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}
