package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"racklore/internal/auth"
)

const authPath = "/api/v1/auth/"

// External sind die Einstellungen der externen Anmeldedienste. nil bedeutet: ausgeschaltet.
type External struct {
	OIDC        *auth.OIDCConfig
	LDAP        *auth.LDAPConfig
	SAML        *auth.SAMLConfig
	GroupRoles  map[string]string
	DefaultRole string
	AllowSignup bool
}

func loadExternal(get func(key, fallback string) string, baseURL string) (e External, err error) {
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	boolean := func(key string, fallback bool) bool {
		switch v := strings.ToLower(get(key, "")); v {
		case "":
			return fallback
		case "true", "1", "yes":
			return true
		case "false", "0", "no":
			return false
		default:
			fail("%s: true oder false erwartet", key)
			return fallback
		}
	}

	e.DefaultRole = get("RACKLORE_AUTH_DEFAULT_ROLE", "")
	e.AllowSignup = boolean("RACKLORE_AUTH_SIGNUP", true)
	e.GroupRoles = map[string]string{}
	// Semikolon als Trenner, weil LDAP-Gruppen Kommas enthalten.
	for _, pair := range strings.Split(get("RACKLORE_AUTH_GROUP_ROLES", ""), ";") {
		if pair = strings.TrimSpace(pair); pair == "" {
			continue
		}
		i := strings.LastIndex(pair, "=")
		if i <= 0 || strings.TrimSpace(pair[i+1:]) == "" {
			fail("RACKLORE_AUTH_GROUP_ROLES: Form gruppe=Rolle;gruppe2=Rolle2 erwartet")
			continue
		}
		e.GroupRoles[strings.TrimSpace(pair[:i])] = strings.TrimSpace(pair[i+1:])
	}

	if issuer := get("RACKLORE_OIDC_ISSUER", ""); issuer != "" {
		e.OIDC = &auth.OIDCConfig{Name: get("RACKLORE_OIDC_NAME", "OpenID Connect"), Issuer: issuer,
			ClientID: get("RACKLORE_OIDC_CLIENT_ID", ""), ClientSecret: get("RACKLORE_OIDC_CLIENT_SECRET", ""),
			Scopes:      strings.Fields(get("RACKLORE_OIDC_SCOPES", "openid profile")),
			GroupsClaim: get("RACKLORE_OIDC_GROUPS_CLAIM", "groups"), RedirectURL: baseURL + authPath + "oidc/callback"}
		if !isHTTP(issuer) {
			fail("RACKLORE_OIDC_ISSUER: Adresse wie https://auth.example.org/realms/home erwartet")
		}
		if e.OIDC.ClientID == "" {
			fail("RACKLORE_OIDC_CLIENT_ID fehlt")
		}
		if baseURL == "" {
			fail("RACKLORE_OIDC_ISSUER verlangt RACKLORE_BASE_URL")
		}
	}

	if address := get("RACKLORE_LDAP_URL", ""); address != "" {
		e.LDAP = &auth.LDAPConfig{URL: address, StartTLS: boolean("RACKLORE_LDAP_STARTTLS", false),
			BindDN: get("RACKLORE_LDAP_BIND_DN", ""), BindPassword: get("RACKLORE_LDAP_BIND_PASSWORD", ""),
			BaseDN: get("RACKLORE_LDAP_BASE_DN", ""), UserFilter: get("RACKLORE_LDAP_USER_FILTER", "(uid={username})"),
			IDAttr: get("RACKLORE_LDAP_ID_ATTRIBUTE", "entryUUID"), UserAttr: get("RACKLORE_LDAP_USERNAME_ATTRIBUTE", "uid"),
			NameAttr: get("RACKLORE_LDAP_NAME_ATTRIBUTE", "cn"), GroupBaseDN: get("RACKLORE_LDAP_GROUP_BASE_DN", ""),
			GroupFilter: get("RACKLORE_LDAP_GROUP_FILTER", "(member={dn})")}
		u, err := url.Parse(address)
		switch {
		case err != nil || u.Host == "" || (u.Scheme != "ldap" && u.Scheme != "ldaps"):
			fail("RACKLORE_LDAP_URL: Form ldaps://ldap.example.org erwartet")
		case u.Scheme == "ldap" && !e.LDAP.StartTLS && !boolean("RACKLORE_LDAP_INSECURE", false):
			fail("RACKLORE_LDAP_URL: Ohne ldaps:// oder RACKLORE_LDAP_STARTTLS=true gehen Passwörter unverschlüsselt durchs Netz. Bewusst zulassen mit RACKLORE_LDAP_INSECURE=true")
		}
		if e.LDAP.BaseDN == "" {
			fail("RACKLORE_LDAP_BASE_DN fehlt")
		}
		if !strings.Contains(e.LDAP.UserFilter, "{username}") {
			fail("RACKLORE_LDAP_USER_FILTER muss {username} enthalten")
		}
		if e.LDAP.GroupBaseDN != "" && !strings.Contains(e.LDAP.GroupFilter, "{dn}") {
			fail("RACKLORE_LDAP_GROUP_FILTER muss {dn} enthalten")
		}
	}

	if metadata := get("RACKLORE_SAML_IDP_METADATA", ""); metadata != "" {
		e.SAML = &auth.SAMLConfig{Name: get("RACKLORE_SAML_NAME", "SAML"), Metadata: metadata, BaseURL: baseURL,
			UserAttr: get("RACKLORE_SAML_USERNAME_ATTRIBUTE", ""), NameAttr: get("RACKLORE_SAML_NAME_ATTRIBUTE", "displayName"),
			GroupsAttr: get("RACKLORE_SAML_GROUPS_ATTRIBUTE", "groups"), ACSPath: authPath + "saml/acs", MetaPath: authPath + "saml/metadata"}
		// Die Antwort kommt als Formular von einer fremden Seite. Das Cookie dafür nehmen Browser nur über HTTPS an.
		u, err := url.Parse(baseURL)
		if err != nil || u.Scheme != "https" && u.Hostname() != "localhost" {
			fail("RACKLORE_SAML_IDP_METADATA verlangt RACKLORE_BASE_URL mit https://")
		}
	}
	return e, errors.Join(errs...)
}

func isHTTP(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
