package httpapi

import (
	"encoding/json"
	"errors"
	"github.com/pankuprudhviraju1/nuvriq-uem/internal/device"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type API struct {
	svc             *device.Service
	log             *slog.Logger
	defaultInactive time.Duration
}

func New(s *device.Service, l *slog.Logger, d time.Duration) http.Handler {
	a := &API{s, l, d}
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", a.health)
	m.HandleFunc("POST /v1/devices", a.register)
	m.HandleFunc("GET /v1/devices", a.list)
	m.HandleFunc("GET /v1/devices/inactive", a.inactive)
	m.HandleFunc("GET /v1/devices/{id}", a.get)
	m.HandleFunc("POST /v1/devices/{id}/heartbeats", a.heartbeat)
	m.HandleFunc("GET /v1/fleet/summary", a.summary)
	return recoverer(requestID(logRequests(m, l)))
}
func (a *API) health(w http.ResponseWriter, r *http.Request) {
	write(w, 200, map[string]string{"status": "ok"})
}
func (a *API) register(w http.ResponseWriter, r *http.Request) {
	var in device.Registration
	if err := decode(r, &in); err != nil {
		bad(w, err)
		return
	}
	d, err := a.svc.Register(r.Context(), in)
	if err != nil {
		a.problem(w, err)
		return
	}
	w.Header().Set("Location", "/v1/devices/"+d.ID)
	write(w, 201, d)
}
func (a *API) get(w http.ResponseWriter, r *http.Request) {
	d, err := a.svc.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		a.problem(w, err)
		return
	}
	write(w, 200, d)
}
func (a *API) heartbeat(w http.ResponseWriter, r *http.Request) {
	var in device.Heartbeat
	if err := decode(r, &in); err != nil {
		bad(w, err)
		return
	}
	d, err := a.svc.Heartbeat(r.Context(), r.PathValue("id"), in.SynchronizedAt)
	if err != nil {
		a.problem(w, err)
		return
	}
	write(w, 200, d)
}
func (a *API) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, err := integer(q.Get("limit"), 0)
	if err != nil {
		bad(w, errors.New("limit must be an integer"))
		return
	}
	offset, err := integer(q.Get("offset"), 0)
	if err != nil {
		bad(w, errors.New("offset must be an integer"))
		return
	}
	p, e := a.svc.List(r.Context(), device.ListFilter{Platform: device.Platform(q.Get("platform")), Status: device.Status(q.Get("status")), Search: strings.TrimSpace(q.Get("search")), Limit: limit, Offset: offset})
	if e != nil {
		a.problem(w, e)
		return
	}
	write(w, 200, p)
}
func (a *API) inactive(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	after, err := duration(q.Get("inactive_after"), a.defaultInactive)
	if err != nil {
		bad(w, errors.New("inactive_after must be a Go duration such as 1440h"))
		return
	}
	limit, _ := integer(q.Get("limit"), 0)
	offset, _ := integer(q.Get("offset"), 0)
	include := q.Get("include_never") != "false"
	p, e := a.svc.Inactive(r.Context(), after, include, limit, offset)
	if e != nil {
		a.problem(w, e)
		return
	}
	write(w, 200, p)
}
func (a *API) summary(w http.ResponseWriter, r *http.Request) {
	after, err := duration(r.URL.Query().Get("inactive_after"), a.defaultInactive)
	if err != nil {
		bad(w, errors.New("inactive_after must be a Go duration such as 1440h"))
		return
	}
	s, e := a.svc.Summary(r.Context(), after)
	if e != nil {
		a.problem(w, e)
		return
	}
	write(w, 200, s)
}
func (a *API) problem(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, device.ErrNotFound):
		problem(w, 404, "not_found", err.Error())
	case errors.Is(err, device.ErrConflict):
		problem(w, 409, "conflict", err.Error())
	default:
		if strings.Contains(err.Error(), "required") || strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "unsupported") || strings.Contains(err.Error(), "must") || strings.Contains(err.Error(), "future") {
			problem(w, 400, "validation_error", err.Error())
		} else {
			a.log.Error("request failed", "error", err)
			problem(w, 503, "service_unavailable", "database unavailable")
		}
	}
}
func decode(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return errors.New("invalid JSON body: " + err.Error())
	}
	if err := d.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain one JSON object")
	}
	return nil
}
func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func bad(w http.ResponseWriter, e error) { problem(w, 400, "bad_request", e.Error()) }
func problem(w http.ResponseWriter, status int, code, msg string) {
	write(w, status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
}
func integer(s string, d int) (int, error) {
	if s == "" {
		return d, nil
	}
	return strconv.Atoi(s)
}
func duration(s string, d time.Duration) (time.Duration, error) {
	if s == "" {
		return d, nil
	}
	return time.ParseDuration(s)
}
func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strconv.FormatInt(time.Now().UnixNano(), 36)
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r)
	})
}
func logRequests(next http.Handler, l *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		l.Info("request", "method", r.Method, "path", r.URL.Path, "duration", time.Since(start))
	})
}
func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recover() != nil {
				problem(w, 500, "internal_error", "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
