package auth

import (
	"context"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/go-ldap/ldap/v3"
)

type LDAPConfig struct {
	URL          string // ldap:// oder ldaps://
	StartTLS     bool
	BindDN       string
	BindPassword string
	BaseDN       string
	UserFilter   string // enthält {username}
	IDAttr       string
	UserAttr     string
	NameAttr     string
	GroupBaseDN  string // leer: nur memberOf des Benutzers
	GroupFilter  string // enthält {dn}
}

type LDAP struct{ cfg LDAPConfig }

func NewLDAP(cfg LDAPConfig) *LDAP { return &LDAP{cfg} }

func (l *LDAP) dial(ctx context.Context) (*ldap.Conn, error) {
	u, err := url.Parse(l.cfg.URL)
	if err != nil {
		return nil, err
	}
	tlsConfig := &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}
	dialer := &net.Dialer{Timeout: providerTimeout}
	if deadline, ok := ctx.Deadline(); ok {
		dialer.Deadline = deadline
	}
	conn, err := ldap.DialURL(l.cfg.URL, ldap.DialWithDialer(dialer), ldap.DialWithTLSConfig(tlsConfig))
	if err != nil {
		return nil, fmt.Errorf("ldap verbinden: %w", err)
	}
	conn.SetTimeout(providerTimeout)
	if l.cfg.StartTLS {
		if err := conn.StartTLS(tlsConfig); err != nil {
			return nil, errors.Join(fmt.Errorf("ldap starttls: %w", err), conn.Close())
		}
	}
	return conn, nil
}

// Verify sucht den Benutzer mit dem Dienstkonto und prüft das Passwort durch eine Anmeldung als dieser Benutzer.
func (l *LDAP) Verify(ctx context.Context, username, password string) (id Identity, err error) {
	username = strings.TrimSpace(username)
	// Ein leeres Passwort gilt bei LDAP als anonyme Anmeldung und würde immer gelingen.
	if username == "" || password == "" {
		return Identity{}, ErrCredentials
	}
	conn, err := l.dial(ctx)
	if err != nil {
		return Identity{}, err
	}
	defer conn.Close()
	if l.cfg.BindDN != "" {
		if err := conn.Bind(l.cfg.BindDN, l.cfg.BindPassword); err != nil {
			return Identity{}, fmt.Errorf("ldap-dienstkonto anmelden: %w", err)
		}
	}
	filter := strings.ReplaceAll(l.cfg.UserFilter, "{username}", ldap.EscapeFilter(username))
	res, err := conn.Search(ldap.NewSearchRequest(l.cfg.BaseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 2, 0, false, filter,
		[]string{l.cfg.IDAttr, l.cfg.UserAttr, l.cfg.NameAttr, "memberOf"}, nil))
	if ldap.IsErrorWithCode(err, ldap.LDAPResultSizeLimitExceeded) {
		return Identity{}, errors.New("ldap-benutzerfilter trifft mehrere einträge")
	}
	if err != nil {
		return Identity{}, fmt.Errorf("ldap-benutzer suchen: %w", err)
	}
	switch len(res.Entries) {
	case 0:
		return Identity{}, ErrCredentials
	case 1:
	default:
		return Identity{}, errors.New("ldap-benutzerfilter trifft mehrere einträge")
	}
	entry := res.Entries[0]

	id = Identity{Provider: ProviderLDAP, Subject: ldapID(entry.GetEqualFoldRawAttributeValue(l.cfg.IDAttr)),
		Username: entry.GetEqualFoldAttributeValue(l.cfg.UserAttr), DisplayName: entry.GetEqualFoldAttributeValue(l.cfg.NameAttr)}
	if id.Subject == "" {
		return Identity{}, fmt.Errorf("ldap-eintrag ohne kennung %s", l.cfg.IDAttr)
	}
	for _, dn := range entry.GetEqualFoldAttributeValues("memberOf") {
		id.Groups = append(id.Groups, dn, commonName(dn))
	}
	if l.cfg.GroupBaseDN != "" {
		filter := strings.ReplaceAll(l.cfg.GroupFilter, "{dn}", ldap.EscapeFilter(entry.DN))
		groups, err := conn.Search(ldap.NewSearchRequest(l.cfg.GroupBaseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 0, 0, false, filter, []string{"cn"}, nil))
		if err != nil {
			return Identity{}, fmt.Errorf("ldap-gruppen suchen: %w", err)
		}
		for _, g := range groups.Entries {
			id.Groups = append(id.Groups, g.DN, g.GetEqualFoldAttributeValue("cn"))
		}
	}

	// Zuletzt, weil die Verbindung danach nur noch die Rechte des Benutzers hat.
	if err := conn.Bind(entry.DN, password); err != nil {
		if ldap.IsErrorWithCode(err, ldap.LDAPResultInvalidCredentials) {
			return Identity{}, ErrCredentials
		}
		return Identity{}, fmt.Errorf("ldap-anmeldung prüfen: %w", err)
	}
	return id, nil
}

// ldapID macht auch binäre Kennungen wie objectGUID speicherbar.
func ldapID(raw []byte) string {
	if utf8.Valid(raw) && len(raw) != 16 {
		return string(raw)
	}
	return hex.EncodeToString(raw)
}

func commonName(dn string) string {
	parsed, err := ldap.ParseDN(dn)
	if err != nil || len(parsed.RDNs) == 0 || len(parsed.RDNs[0].Attributes) == 0 {
		return ""
	}
	return parsed.RDNs[0].Attributes[0].Value
}
