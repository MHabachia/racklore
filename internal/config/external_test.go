package config

import (
	"strings"
	"testing"
)

func TestExternal(t *testing.T) {
	load := func(env map[string]string) (Config, error) { return Load(func(k string) string { return env[k] }) }
	c, err := load(map[string]string{
		"RACKLORE_BASE_URL": "https://wiki.example.org", "RACKLORE_OIDC_ISSUER": "https://auth.example.org", "RACKLORE_OIDC_CLIENT_ID": "racklore",
		"RACKLORE_AUTH_GROUP_ROLES": "homelab=Admin; cn=familie,ou=groups,dc=example=Viewer",
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.External.OIDC.RedirectURL != "https://wiki.example.org/api/v1/auth/oidc/callback" || c.External.LDAP != nil || c.External.SAML != nil {
		t.Fatalf("%+v", c.External)
	}
	if r := c.External.GroupRoles; r["homelab"] != "Admin" || r["cn=familie,ou=groups,dc=example"] != "Viewer" {
		t.Fatalf("%v", r)
	}
	for name, tt := range map[string]struct {
		env  map[string]string
		want string
	}{
		"oidc ohne adresse":      {map[string]string{"RACKLORE_OIDC_ISSUER": "https://a.example", "RACKLORE_OIDC_CLIENT_ID": "x"}, "RACKLORE_BASE_URL"},
		"ldap unverschlüsselt":   {map[string]string{"RACKLORE_LDAP_URL": "ldap://ldap", "RACKLORE_LDAP_BASE_DN": "dc=x"}, "RACKLORE_LDAP_INSECURE"},
		"ldap-filter ohne namen": {map[string]string{"RACKLORE_LDAP_URL": "ldaps://ldap", "RACKLORE_LDAP_BASE_DN": "dc=x", "RACKLORE_LDAP_USER_FILTER": "(uid=*)"}, "{username}"},
		"saml ohne https":        {map[string]string{"RACKLORE_BASE_URL": "http://wiki.lan", "RACKLORE_SAML_IDP_METADATA": "/data/idp.xml"}, "https://"},
	} {
		if _, err := load(tt.env); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
