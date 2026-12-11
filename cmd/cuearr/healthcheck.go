package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/config"
)

// runHealthcheck probes GET /api/v1/health on the local server and returns an
// error unless it answers 200 with "ok": true. It needs no curl or wget, so
// the Docker HEALTHCHECK works on the slim runtime image.
func runHealthcheck(args []string, client *http.Client) error {
	fs := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	configPath := fs.String("config", "configs/cuearr.yaml", "path to YAML config file (http_addr, CUEARR_HTTP_ADDR)")
	rawURL := fs.String("url", "", "health URL; overrides the address from --config")
	timeout := fs.Duration("timeout", 5*time.Second, "request timeout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	target := *rawURL
	if target == "" {
		cfg, err := config.Load(*configPath)
		if err != nil {
			return err
		}
		target = healthURL(cfg.HTTPAddr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("GET %s: %w", target, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return fmt.Errorf("read health response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d: %s", target, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var health struct {
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal(body, &health); err != nil {
		return fmt.Errorf("decode health response: %w", err)
	}
	if !health.OK {
		return fmt.Errorf("GET %s: ok=false: %s", target, strings.TrimSpace(string(body)))
	}
	return nil
}

// healthURL turns a listen address into a loopback URL. An empty or
// wildcard host is probed on 127.0.0.1.
func healthURL(addr string) string {
	if addr == "" {
		addr = ":8787"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		host, port = addr, "8787"
	}
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/api/v1/health"
}
