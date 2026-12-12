package lidarr_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/marcatos/cuearr/internal/adapters/lidarr"
)

func TestClientVersion(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		{"reported", `{"appName":"Lidarr","version":"3.1.6.5079"}`, "3.1.6.5079"},
		{"missing", `{}`, ""},
		{"not json", `ok`, ""},
		{"unsafe characters dropped", `{"version":"<script>"}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/v1/system/status" || r.Header.Get("X-Api-Key") != "k" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			got, err := lidarr.Client{BaseURL: server.URL, APIKey: "k", HTTPClient: server.Client()}.Version(context.Background())
			if err != nil || got != tc.want {
				t.Fatalf("Version() = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestClientVersionUnauthorized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	if _, err := (lidarr.Client{BaseURL: server.URL, APIKey: "secret-lidarr-key", HTTPClient: server.Client()}).Version(context.Background()); err == nil {
		t.Fatal("expected an error on HTTP 401")
	}
}
