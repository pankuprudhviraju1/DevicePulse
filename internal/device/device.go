package device

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type Platform string

const (
	Windows Platform = "windows"
	MacOS   Platform = "macos"
	Linux   Platform = "linux"
)

type Status string

const (
	Active   Status = "active"
	Disabled Status = "disabled"
)

type Device struct {
	ID         string     `json:"id"`
	Hostname   string     `json:"hostname"`
	Platform   Platform   `json:"platform"`
	OSVersion  string     `json:"os_version"`
	Owner      string     `json:"owner"`
	Status     Status     `json:"status"`
	LastSyncAt *time.Time `json:"last_sync_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

type Registration struct {
	ID        string   `json:"id,omitempty"`
	Hostname  string   `json:"hostname"`
	Platform  Platform `json:"platform"`
	OSVersion string   `json:"os_version"`
	Owner     string   `json:"owner"`
}

type Heartbeat struct {
	SynchronizedAt time.Time `json:"synchronized_at"`
}

func (r *Registration) NormalizeAndValidate() error {
	r.ID, r.Hostname, r.OSVersion, r.Owner = strings.TrimSpace(r.ID), strings.TrimSpace(r.Hostname), strings.TrimSpace(r.OSVersion), strings.TrimSpace(r.Owner)
	r.Platform = Platform(strings.ToLower(strings.TrimSpace(string(r.Platform))))
	if r.Hostname == "" || len(r.Hostname) > 255 {
		return errors.New("hostname is required and must be at most 255 characters")
	}
	if r.OSVersion == "" || len(r.OSVersion) > 100 {
		return errors.New("os_version is required and must be at most 100 characters")
	}
	if r.Owner == "" || len(r.Owner) > 255 {
		return errors.New("owner is required and must be at most 255 characters")
	}
	if r.Platform != Windows && r.Platform != MacOS && r.Platform != Linux {
		return fmt.Errorf("unsupported platform %q", r.Platform)
	}
	return nil
}

type ListFilter struct {
	Platform      Platform
	Status        Status
	Search        string
	Limit, Offset int
}
type Page struct {
	Devices []Device `json:"devices"`
	Total   int      `json:"total"`
	Limit   int      `json:"limit"`
	Offset  int      `json:"offset"`
}
type Summary struct {
	Total         int              `json:"total"`
	Healthy       int              `json:"healthy"`
	Inactive      int              `json:"inactive"`
	NeverSynced   int              `json:"never_synced"`
	ByPlatform    map[Platform]int `json:"by_platform"`
	InactiveAfter string           `json:"inactive_after"`
	AsOf          time.Time        `json:"as_of"`
}

var ErrNotFound = errors.New("device not found")
var ErrConflict = errors.New("device already exists")
