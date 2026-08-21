package postgres

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pankuprudhviraju1/nuvriq-uem/internal/device"
	"time"
)

type Store struct{ pool *pgxpool.Pool }

func Open(ctx context.Context, dsn string, max int32) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = max
	cfg.MinConns = 2
	cfg.MaxConnLifetime = time.Hour
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	c, e := context.WithTimeout(ctx, 5*time.Second)
	defer e()
	if err = p.Ping(c); err != nil {
		p.Close()
		return nil, err
	}
	return &Store{p}, nil
}
func (s *Store) Close() { s.pool.Close() }

const cols = `id,hostname,platform,os_version,owner,status,last_sync_at,created_at,updated_at`

func scan(row pgx.Row) (d device.Device, err error) {
	err = row.Scan(&d.ID, &d.Hostname, &d.Platform, &d.OSVersion, &d.Owner, &d.Status, &d.LastSyncAt, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		err = device.ErrNotFound
	}
	return
}
func (s *Store) Create(ctx context.Context, r device.Registration) (device.Device, error) {
	d, err := scan(s.pool.QueryRow(ctx, `INSERT INTO devices(id,hostname,platform,os_version,owner) VALUES($1,$2,$3,$4,$5) RETURNING `+cols, r.ID, r.Hostname, r.Platform, r.OSVersion, r.Owner))
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return device.Device{}, device.ErrConflict
	}
	return d, err
}
func (s *Store) Get(ctx context.Context, id string) (device.Device, error) {
	return scan(s.pool.QueryRow(ctx, `SELECT `+cols+` FROM devices WHERE id=$1`, id))
}
func (s *Store) Heartbeat(ctx context.Context, id string, at time.Time) (device.Device, error) {
	return scan(s.pool.QueryRow(ctx, `UPDATE devices SET last_sync_at=GREATEST(COALESCE(last_sync_at,'-infinity'::timestamptz),$2),updated_at=now() WHERE id=$1 AND status='active' RETURNING `+cols, id, at))
}
func (s *Store) List(ctx context.Context, f device.ListFilter) (device.Page, error) {
	return s.list(ctx, `($1='' OR platform=$1) AND ($2='' OR status=$2) AND ($3='' OR hostname ILIKE '%'||$3||'%' OR owner ILIKE '%'||$3||'%')`, []any{f.Platform, f.Status, f.Search}, f.Limit, f.Offset)
}
func (s *Store) Inactive(ctx context.Context, cutoff time.Time, includeNever bool, limit, offset int) (device.Page, error) {
	return s.list(ctx, `(last_sync_at < $1 OR ($2 AND last_sync_at IS NULL))`, []any{cutoff, includeNever}, limit, offset)
}
func (s *Store) list(ctx context.Context, where string, args []any, limit, offset int) (device.Page, error) {
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM devices WHERE `+where, args...).Scan(&total); err != nil {
		return device.Page{}, err
	}
	qargs := append(append([]any{}, args...), limit, offset)
	rows, err := s.pool.Query(ctx, `SELECT `+cols+` FROM devices WHERE `+where+` ORDER BY created_at DESC,id LIMIT $`+itoa(len(args)+1)+` OFFSET $`+itoa(len(args)+2), qargs...)
	if err != nil {
		return device.Page{}, err
	}
	defer rows.Close()
	ds := make([]device.Device, 0)
	for rows.Next() {
		d, e := scan(rows)
		if e != nil {
			return device.Page{}, e
		}
		ds = append(ds, d)
	}
	return device.Page{Devices: ds, Total: total, Limit: limit, Offset: offset}, rows.Err()
}
func (s *Store) Summary(ctx context.Context, cutoff time.Time) (out device.Summary, err error) {
	out.ByPlatform = map[device.Platform]int{}
	err = s.pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE last_sync_at >= $1),count(*) FILTER(WHERE last_sync_at < $1),count(*) FILTER(WHERE last_sync_at IS NULL) FROM devices`, cutoff).Scan(&out.Total, &out.Healthy, &out.Inactive, &out.NeverSynced)
	if err != nil {
		return
	}
	rows, e := s.pool.Query(ctx, `SELECT platform,count(*) FROM devices GROUP BY platform`)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var p device.Platform
		var n int
		if e = rows.Scan(&p, &n); e != nil {
			return out, e
		}
		out.ByPlatform[p] = n
	}
	return out, rows.Err()
}
func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return "10"
}
