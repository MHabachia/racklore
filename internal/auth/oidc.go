package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const providerTimeout = 10 * time.Second

type OIDCConfig struct {
	Name         string // Beschriftung der Schaltfläche
	Issuer       string
	ClientID     string
	ClientSecret string
	Scopes       []string
	GroupsClaim  string
	RedirectURL  string
}

// OIDC meldet über OpenID Connect an. Die Angaben des Dienstes werden erst bei Bedarf geladen,
// damit Racklore auch startet, wenn er gerade nicht läuft.
type OIDC struct {
	cfg    OIDCConfig
	client *http.Client

	mu       sync.Mutex
	provider *oidc.Provider
}

func NewOIDC(cfg OIDCConfig) *OIDC {
	return &OIDC{cfg: cfg, client: &http.Client{Timeout: providerTimeout}}
}

func (o *OIDC) Name() string { return o.cfg.Name }

func (o *OIDC) load(ctx context.Context) (*oidc.Provider, *oauth2.Config, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider == nil {
		// Der Anbieter merkt sich den Kontext für spätere Schlüsselabrufe, er darf also nicht mit der Anfrage enden.
		p, err := oidc.NewProvider(oidc.ClientContext(context.WithoutCancel(ctx), o.client), o.cfg.Issuer)
		if err != nil {
			return nil, nil, fmt.Errorf("oidc-angaben laden: %w", err)
		}
		o.provider = p
	}
	return o.provider, &oauth2.Config{ClientID: o.cfg.ClientID, ClientSecret: o.cfg.ClientSecret, Endpoint: o.provider.Endpoint(),
		RedirectURL: o.cfg.RedirectURL, Scopes: o.cfg.Scopes}, nil
}

func (o *OIDC) start(ctx context.Context, state, nonce string) (target, verifier string, err error) {
	_, cfg, err := o.load(ctx)
	if err != nil {
		return "", "", err
	}
	verifier = oauth2.GenerateVerifier()
	return cfg.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), verifier, nil
}

func (o *OIDC) finish(ctx context.Context, code, nonce, verifier string) (Identity, error) {
	provider, cfg, err := o.load(ctx)
	if err != nil {
		return Identity{}, err
	}
	ctx = oidc.ClientContext(ctx, o.client)
	token, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return Identity{}, fmt.Errorf("code einlösen: %w", err)
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return Identity{}, errors.New("antwort ohne id_token")
	}
	idToken, err := provider.Verifier(&oidc.Config{ClientID: o.cfg.ClientID}).Verify(ctx, raw)
	if err != nil {
		return Identity{}, fmt.Errorf("id_token prüfen: %w", err)
	}
	if idToken.Nonce != nonce {
		return Identity{}, errors.New("nonce passt nicht zur anmeldung")
	}
	claims := map[string]any{}
	if err := idToken.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("angaben lesen: %w", err)
	}
	// Manche Dienste liefern Name und Gruppen nur am UserInfo-Endpunkt.
	if _, hasGroups := claims[o.cfg.GroupsClaim]; provider.UserInfoEndpoint() != "" && (claims["preferred_username"] == nil || !hasGroups) {
		info, err := provider.UserInfo(ctx, oauth2.StaticTokenSource(token))
		if err != nil {
			return Identity{}, fmt.Errorf("userinfo laden: %w", err)
		}
		if info.Subject != idToken.Subject {
			return Identity{}, errors.New("userinfo gehört zu einem anderen benutzer")
		}
		extra := map[string]any{}
		if err := info.Claims(&extra); err != nil {
			return Identity{}, fmt.Errorf("userinfo lesen: %w", err)
		}
		for k, v := range extra {
			if _, ok := claims[k]; !ok {
				claims[k] = v
			}
		}
	}
	id := Identity{Provider: ProviderOIDC, Subject: idToken.Subject, Groups: stringList(claims[o.cfg.GroupsClaim])}
	id.Username, _ = claims["preferred_username"].(string)
	id.DisplayName, _ = claims["name"].(string)
	return id, nil
}

// stringList liest eine Liste oder einen einzelnen Wert.
func stringList(v any) (out []string) {
	switch v := v.(type) {
	case string:
		return []string{v}
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}
