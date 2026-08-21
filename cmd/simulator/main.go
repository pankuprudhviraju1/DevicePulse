package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"time"
)

type registration struct {
	ID        string `json:"id"`
	Hostname  string `json:"hostname"`
	Platform  string `json:"platform"`
	OSVersion string `json:"os_version"`
	Owner     string `json:"owner"`
}

func main() {
	var base string
	var count, workers int
	var inactive, never float64
	var timeout time.Duration
	flag.StringVar(&base, "api", "http://localhost:8080", "API base URL")
	flag.IntVar(&count, "devices", 100, "number of devices")
	flag.IntVar(&workers, "concurrency", 20, "maximum concurrent clients")
	flag.Float64Var(&inactive, "inactive-ratio", 0.2, "fraction with old heartbeat")
	flag.Float64Var(&never, "never-ratio", 0.1, "fraction with no heartbeat")
	flag.DurationVar(&timeout, "timeout", 10*time.Second, "per-request timeout")
	flag.Parse()
	if count < 1 || workers < 1 || inactive < 0 || never < 0 || inactive+never > 1 {
		fmt.Fprintln(os.Stderr, "invalid arguments")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	client := &http.Client{Timeout: timeout}
	jobs := make(chan int)
	var ok, failed atomic.Int64
	var wg sync.WaitGroup
	for range min(workers, count) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				if err := simulate(ctx, client, base, i, inactive, never); err != nil {
					failed.Add(1)
					fmt.Fprintf(os.Stderr, "device %d: %v\n", i, err)
				} else {
					ok.Add(1)
				}
			}
		}()
	}
	for i := 0; i < count; i++ {
		select {
		case jobs <- i:
		case <-ctx.Done():
			break
		}
	}
	close(jobs)
	wg.Wait()
	fmt.Printf("simulation complete: successful=%d failed=%d\n", ok.Load(), failed.Load())
	if failed.Load() > 0 {
		os.Exit(1)
	}
}
func simulate(ctx context.Context, c *http.Client, base string, i int, inactive, never float64) error {
	platforms := []string{"windows", "macos", "linux"}
	id := fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1)
	in := registration{id, fmt.Sprintf("sim-%03d", i+1), platforms[i%3], []string{"11 24H2", "15.3", "24.04"}[i%3], fmt.Sprintf("user-%03d@example.test", i+1)}
	code, body, err := send(ctx, c, "POST", base+"/v1/devices", in)
	if err != nil {
		return err
	}
	if code != 201 && code != 409 {
		return fmt.Errorf("register status %d: %s", code, body)
	}
	x := rand.Float64()
	if x < never {
		return nil
	}
	at := time.Now().UTC()
	if x < never+inactive {
		at = at.Add(-90 * 24 * time.Hour)
	}
	code, body, err = send(ctx, c, "POST", base+"/v1/devices/"+id+"/heartbeats", map[string]any{"synchronized_at": at})
	if err != nil {
		return err
	}
	if code != 200 {
		return fmt.Errorf("heartbeat status %d: %s", code, body)
	}
	return nil
}
func send(ctx context.Context, c *http.Client, method, url string, v any) (int, string, error) {
	b, _ := json.Marshal(v)
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(b))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return resp.StatusCode, string(out), nil
}
