package sber

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"speech-app/internal/errs"
	"speech-app/internal/ports"
)

type OAuth struct {
	HTTP *http.Client
}

var _ ports.OAuthClient = (*OAuth)(nil)

func (o *OAuth) FetchAccessToken(ctx context.Context, oauthURL, authorizationBasic, scope string) (string, int, error) {
	form := url.Values{"scope": []string{scope}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, oauthURL, strings.NewReader(form))
	if err != nil {
		slog.Error("oauth", "step", "new_request", "url", oauthURL, "err", err)
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("RqUID", uuid.NewString())
	req.Header.Set("Authorization", "Basic "+strings.TrimSpace(authorizationBasic))
	res, err := o.HTTP.Do(req)
	if err != nil {
		slog.Error("oauth", "step", "http_do", "url", oauthURL, "scope", scope, "err", err)
		return "", 0, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		slog.Error("oauth", "step", "read_body", "url", oauthURL, "err", err)
		return "", 0, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		slog.Error("oauth", "step", "bad_status", "url", oauthURL, "status", res.StatusCode, "body", truncate(body, 400))
		snip := truncate(body, 200)
		if strings.Contains(string(body), "scope from db") {
			return "", 0, fmt.Errorf("%w: oauth status %d, scope %q, %s", errs.OAuthScopeNotGranted, res.StatusCode, scope, snip)
		}
		return "", 0, fmt.Errorf("oauth status %d: %s", res.StatusCode, snip)
	}
	var parsed struct {
		AccessToken string `json:"access_token"`
		ExpiresAt   int64  `json:"expires_at"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		slog.Error("oauth", "step", "json_decode", "url", oauthURL, "err", err)
		return "", 0, err
	}
	if parsed.AccessToken == "" {
		slog.Error("oauth", "step", "empty_token", "url", oauthURL)
		return "", 0, fmt.Errorf("empty access_token")
	}
	ttl := 1700
	if parsed.ExpiresIn > 0 {
		ttl = int(parsed.ExpiresIn) - 60
	} else if parsed.ExpiresAt > 0 {
		var until time.Time
		if parsed.ExpiresAt > 1e12 {
			until = time.UnixMilli(parsed.ExpiresAt)
		} else {
			until = time.Unix(parsed.ExpiresAt, 0)
		}
		sec := time.Until(until).Seconds()
		ttl = int(sec) - 60
	}
	if ttl < 120 {
		ttl = 120
	}

	return parsed.AccessToken, ttl, nil
}

func truncate(b []byte, n int) string {
	s := string(bytes.TrimSpace(b))
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
