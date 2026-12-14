package notify

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SubsonicAPIVersion is the protocol version sent to Navidrome.
const SubsonicAPIVersion = "1.16.1"

// Navidrome starts a library scan through the Subsonic API. Navidrome has no
// per-folder refresh, so this is one startScan call with token auth: the
// password never leaves Cuearr, only md5(password+salt) with a fresh salt.
type Navidrome struct {
	Client *http.Client
	Log    *slog.Logger
	// Salt is for tests. Nil uses 16 random hex characters per request.
	Salt func() string
}

func (n Navidrome) StartScan(ctx context.Context, baseURL, username, password string) error {
	start := time.Now()
	if err := ValidateServerURL(baseURL); err != nil {
		return errors.New("navidrome url: " + err.Error())
	}
	if username == "" || password == "" {
		return errors.New("navidrome username and password are required")
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	err := withRetry(ctx, func() error { return n.call(ctx, base, "startScan", username, password) })
	if err != nil {
		n.log().Error("navidrome scan failed", "duration_ms", time.Since(start).Milliseconds(), "error", err.Error())
		return err
	}
	n.log().Info("navidrome scan requested", "duration_ms", time.Since(start).Milliseconds())
	return nil
}

// Ping checks the URL and credentials with one Subsonic /rest/ping call. It
// never retries, so a Settings Test click gives a quick, honest answer.
func (n Navidrome) Ping(ctx context.Context, baseURL, username, password string) error {
	if err := ValidateServerURL(baseURL); err != nil {
		return errors.New("navidrome url: " + err.Error())
	}
	if username == "" || password == "" {
		return errors.New("navidrome username and password are required")
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	return unwrapPermanent(n.call(ctx, base, "ping", username, password))
}

func (n Navidrome) call(ctx context.Context, base, method, username, password string) error {
	salt := n.salt()
	sum := md5.Sum([]byte(password + salt))
	query := url.Values{}
	query.Set("u", username)
	query.Set("t", hex.EncodeToString(sum[:]))
	query.Set("s", salt)
	query.Set("v", SubsonicAPIVersion)
	query.Set("c", "cuearr")
	query.Set("f", "json")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/rest/"+method+"?"+query.Encode(), nil)
	if err != nil {
		return errPermanent{errors.New("navidrome: build request")}
	}
	req.Header.Set("Accept", "application/json")
	body, err := doRequest(n.Client, req, "navidrome")
	if err != nil {
		return err
	}
	var decoded struct {
		Response struct {
			Status string `json:"status"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		} `json:"subsonic-response"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return errPermanent{errors.New("navidrome: response is not Subsonic JSON")}
	}
	if decoded.Response.Status != "ok" {
		code := 0
		if decoded.Response.Error != nil {
			code = decoded.Response.Error.Code
		}
		// Subsonic codes 40/41 are auth failures; never echo the message, which
		// can repeat the username.
		return errPermanent{fmt.Errorf("navidrome %s failed: subsonic error %d", method, code)}
	}
	return nil
}

func (n Navidrome) salt() string {
	if n.Salt != nil {
		return n.Salt()
	}
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func (n Navidrome) log() *slog.Logger {
	if n.Log != nil {
		return n.Log
	}
	return slog.Default()
}
