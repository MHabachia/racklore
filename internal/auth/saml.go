package auth

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/crewjam/saml"
)

const (
	metadataTTL     = time.Hour
	maxMetadataSize = 4 << 20
)

type SAMLConfig struct {
	Name       string
	Metadata   string // Adresse oder Dateipfad
	BaseURL    string
	UserAttr   string // leer: NameID
	NameAttr   string
	GroupsAttr string
	ACSPath    string
	MetaPath   string
}

// SAML nimmt nur Antworten auf eigene Anfragen an. Vom Dienst ungefragt begonnene Anmeldungen sind abgeschaltet.
type SAML struct {
	cfg    SAMLConfig
	client *http.Client

	mu     sync.Mutex
	idp    *saml.EntityDescriptor
	loaded time.Time
}

func NewSAML(cfg SAMLConfig) *SAML {
	return &SAML{cfg: cfg, client: &http.Client{Timeout: providerTimeout}}
}

func (s *SAML) Name() string { return s.cfg.Name }

func (s *SAML) base() (*saml.ServiceProvider, error) {
	acs, err := url.Parse(s.cfg.BaseURL + s.cfg.ACSPath)
	if err != nil {
		return nil, err
	}
	meta, err := url.Parse(s.cfg.BaseURL + s.cfg.MetaPath)
	if err != nil {
		return nil, err
	}
	return &saml.ServiceProvider{EntityID: meta.String(), MetadataURL: *meta, AcsURL: *acs,
		AuthnNameIDFormat:                saml.PersistentNameIDFormat,
		AssertionConsumerServiceBindings: []string{saml.HTTPPostBinding},
		RejectExpiredIDPMetadata:         true,
		// Hinter einem Proxy sieht der Dienst eine andere Adresse als wir.
		ClientAddress: func(*http.Request) string { return "" }}, nil
}

// Metadata beschreibt diese Anwendung für den Anmeldedienst.
func (s *SAML) Metadata() ([]byte, error) {
	sp, err := s.base()
	if err != nil {
		return nil, err
	}
	return xml.MarshalIndent(sp.Metadata(), "", "  ")
}

func (s *SAML) provider(ctx context.Context) (*saml.ServiceProvider, error) {
	sp, err := s.base()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// Regelmäßig neu laden, weil Dienste ihre Signaturschlüssel wechseln.
	if s.idp == nil || time.Since(s.loaded) > metadataTTL {
		idp, err := s.fetch(ctx)
		if err != nil {
			return nil, err
		}
		s.idp, s.loaded = idp, time.Now()
	}
	sp.IDPMetadata = s.idp
	return sp, nil
}

func (s *SAML) fetch(ctx context.Context) (*saml.EntityDescriptor, error) {
	var source io.ReadCloser
	if strings.HasPrefix(s.cfg.Metadata, "http://") || strings.HasPrefix(s.cfg.Metadata, "https://") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.cfg.Metadata, nil)
		if err != nil {
			return nil, err
		}
		res, err := s.client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("saml-metadaten laden: %w", err)
		}
		source = res.Body
		if res.StatusCode != http.StatusOK {
			return nil, errors.Join(fmt.Errorf("saml-metadaten laden: status %d", res.StatusCode), source.Close())
		}
	} else {
		f, err := os.Open(s.cfg.Metadata)
		if err != nil {
			return nil, fmt.Errorf("saml-metadaten lesen: %w", err)
		}
		source = f
	}
	defer source.Close()
	data, err := io.ReadAll(io.LimitReader(source, maxMetadataSize))
	if err != nil {
		return nil, fmt.Errorf("saml-metadaten lesen: %w", err)
	}
	idp := &saml.EntityDescriptor{}
	if err := xml.Unmarshal(data, idp); err != nil {
		return nil, fmt.Errorf("saml-metadaten auswerten: %w", err)
	}
	if len(idp.IDPSSODescriptors) == 0 {
		return nil, errors.New("saml-metadaten beschreiben keinen anmeldedienst")
	}
	return idp, nil
}

func (s *SAML) start(ctx context.Context, relay string) (target, requestID string, err error) {
	sp, err := s.provider(ctx)
	if err != nil {
		return "", "", err
	}
	location := sp.GetSSOBindingLocation(saml.HTTPRedirectBinding)
	if location == "" {
		return "", "", errors.New("der anmeldedienst bietet keine weiterleitung (HTTP-Redirect) an")
	}
	req, err := sp.MakeAuthenticationRequest(location, saml.HTTPRedirectBinding, saml.HTTPPostBinding)
	if err != nil {
		return "", "", fmt.Errorf("saml-anfrage: %w", err)
	}
	u, err := req.Redirect(relay, sp)
	if err != nil {
		return "", "", fmt.Errorf("saml-anfrage: %w", err)
	}
	return u.String(), req.ID, nil
}

func (s *SAML) finish(ctx context.Context, r *http.Request, requestID string) (Identity, error) {
	sp, err := s.provider(ctx)
	if err != nil {
		return Identity{}, err
	}
	a, err := sp.ParseResponse(r, []string{requestID})
	if err != nil {
		// Der eigentliche Grund steckt eine Ebene tiefer. Die Antwort selbst enthält Personendaten und wird nicht protokolliert.
		var invalid *saml.InvalidResponseError
		if errors.As(err, &invalid) {
			err = invalid.PrivateErr
		}
		return Identity{}, fmt.Errorf("saml-antwort prüfen: %w", err)
	}
	if a.Subject == nil || a.Subject.NameID == nil || a.Subject.NameID.Value == "" {
		return Identity{}, errors.New("saml-antwort ohne kennung")
	}
	if a.Subject.NameID.Format == string(saml.TransientNameIDFormat) {
		return Identity{}, errors.New("die kennung wechselt bei jeder anmeldung; beim dienst eine dauerhafte NameID einstellen")
	}
	attr := func(name string) (out []string) {
		if name == "" {
			return nil
		}
		for _, st := range a.AttributeStatements {
			for _, at := range st.Attributes {
				if at.Name != name && at.FriendlyName != name {
					continue
				}
				for _, v := range at.Values {
					out = append(out, strings.TrimSpace(v.Value))
				}
			}
		}
		return out
	}
	first := func(list []string) string {
		if len(list) == 0 {
			return ""
		}
		return list[0]
	}
	id := Identity{Provider: ProviderSAML, Subject: a.Subject.NameID.Value, Username: first(attr(s.cfg.UserAttr)),
		DisplayName: first(attr(s.cfg.NameAttr)), Groups: attr(s.cfg.GroupsAttr)}
	if s.cfg.UserAttr == "" {
		id.Username = id.Subject
	}
	return id, nil
}
