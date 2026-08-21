package device

import (
	"context"
	"time"
)

type Repository interface {
	Create(context.Context, Registration) (Device, error)
	Get(context.Context, string) (Device, error)
	Heartbeat(context.Context, string, time.Time) (Device, error)
	List(context.Context, ListFilter) (Page, error)
	Inactive(context.Context, time.Time, bool, int, int) (Page, error)
	Summary(context.Context, time.Time) (Summary, error)
}
