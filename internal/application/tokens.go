package application

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"speech-app/internal/ports"
)

var ErrGigaNotConfigured = errors.New("gigachat not configured")

type TokenCache struct {
	oauth          ports.OAuthClient
	saluteOAuthURL string
	saluteAuthKey  string
	saluteScope    string
	gigaOAuthURL   string
	gigaAuthKey    string
	gigaScope      string

	mu          sync.Mutex
	saluteToken string
	saluteExp   time.Time
	gigaToken   string
	gigaExp     time.Time
}

func NewTokenCache(oauth ports.OAuthClient, saluteOAuthURL, saluteAuthKey, saluteScope, gigaOAuthURL, gigaAuthKey, gigaScope string) *TokenCache {
	return &TokenCache{
		oauth:          oauth,
		saluteOAuthURL: saluteOAuthURL,
		saluteAuthKey:  strings.TrimSpace(saluteAuthKey),
		saluteScope:    saluteScope,
		gigaOAuthURL:   gigaOAuthURL,
		gigaAuthKey:    strings.TrimSpace(gigaAuthKey),
		gigaScope:      gigaScope,
	}
}

func (c *TokenCache) GigaEnabled() bool {
	return c.gigaAuthKey != ""
}

func (c *TokenCache) SaluteAccessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.saluteToken != "" && time.Now().Before(c.saluteExp) {
		return c.saluteToken, nil
	}
	tok, ttl, err := c.oauth.FetchAccessToken(ctx, c.saluteOAuthURL, c.saluteAuthKey, c.saluteScope)
	if err != nil {
		return "", err
	}
	c.saluteToken = tok
	c.saluteExp = time.Now().Add(time.Duration(ttl) * time.Second)
	return tok, nil
}

func (c *TokenCache) GigaAccessToken(ctx context.Context) (string, error) {
	if c.gigaAuthKey == "" {
		return "", ErrGigaNotConfigured
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gigaToken != "" && time.Now().Before(c.gigaExp) {
		return c.gigaToken, nil
	}
	tok, ttl, err := c.oauth.FetchAccessToken(ctx, c.gigaOAuthURL, c.gigaAuthKey, c.gigaScope)
	if err != nil {
		return "", err
	}
	c.gigaToken = tok
	c.gigaExp = time.Now().Add(time.Duration(ttl) * time.Second)
	return tok, nil
}
