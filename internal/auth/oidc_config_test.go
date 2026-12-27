package auth

import (
	"strings"
	"testing"
)

const testSecret = "never print this"

func TestReadOIDC(t *testing.T) {
	const issuer, client = "GIDORA_OIDC_ISSUER=https://login.example.com/", "GIDORA_OIDC_CLIENT_ID=app"
	partners := []string{
		"GIDORA_OIDC_PROVIDERS=partners", "GIDORA_OIDC_PARTNERS_ISSUER=https://login.example.org",
		"GIDORA_OIDC_PARTNERS_CLIENT_ID=app", "GIDORA_OIDC_PARTNERS_NAME=Partners",
	}
	with := func(more ...string) []string { return append(append([]string{}, partners...), more...) }

	for _, tt := range []struct {
		name string
		env  []string
		want string // the IDs
	}{
		{"nothing", []string{"PATH=/bin", "GIDORA_URL=https://example.com"}, ""},
		{"empty, as Compose passes them", []string{"GIDORA_OIDC_ISSUER=", "GIDORA_OIDC_CLIENT_ID=", "GIDORA_OIDC_PROVIDERS="}, ""},
		{"as before", []string{issuer, client}, "main"},
		{"only another", partners, "partners"},
		{"in order", with(issuer, client, "GIDORA_OIDC_PROVIDERS=second, partners",
			"GIDORA_OIDC_SECOND_ISSUER=https://second.example.org", "GIDORA_OIDC_SECOND_CLIENT_ID=app", "GIDORA_OIDC_SECOND_NAME=Second"), "main second partners"},
		{"a variable that never meant anything", []string{issuer, client, "GIDORA_OIDC_DEBUG=1"}, "main"},
		{"an ID like a setting", []string{issuer, client, "GIDORA_OIDC_GROUPS_CLAIM=teams", "GIDORA_OIDC_PROVIDERS=groups",
			"GIDORA_OIDC_GROUPS_ISSUER=https://login.example.org", "GIDORA_OIDC_GROUPS_CLIENT_ID=app", "GIDORA_OIDC_GROUPS_NAME=Groups"}, "main groups"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			all, err := ReadOIDC(tt.env)
			if err == nil {
				all, err = checkOIDC(all, "https://example.com")
			}
			if err != nil {
				t.Fatal(err)
			}
			ids := []string{}
			for _, c := range all {
				ids = append(ids, c.ID)
			}
			if got := strings.Join(ids, " "); got != tt.want {
				t.Errorf("providers = %q, want %q", got, tt.want)
			}
		})
	}

	all, err := ReadOIDC(with(issuer, client, "GIDORA_OIDC_PARTNERS_CLIENT_SECRET=a=b", "GIDORA_OIDC_PARTNERS_SCOPES=groups", "GIDORA_OIDC_PARTNERS_GROUPS_CLAIM=teams", "GIDORA_OIDC_PARTNERS_SIGN_OUT=true"))
	if err != nil || len(all) != 2 {
		t.Fatalf("providers = %v, %v", len(all), err)
	}
	if want := (OIDCConfig{"partners", "https://login.example.org", "app", "a=b", "Partners", "teams", "groups", "true"}); all[1] != want {
		t.Error("the settings of partners are wrong")
	}

	const secret = "GIDORA_OIDC_PARTNERS_CLIENT_SECRET=" + testSecret
	for _, tt := range []struct {
		name string
		env  []string
		want string
	}{
		{"nothing for a listed ID", []string{"GIDORA_OIDC_PROVIDERS=partners"}, "GIDORA_OIDC_PARTNERS_ISSUER"},
		{"no client ID", []string{partners[0], partners[1], secret}, "GIDORA_OIDC_PARTNERS_CLIENT_ID"},
		{"no name", []string{partners[0], partners[1], partners[2], secret}, "GIDORA_OIDC_PARTNERS_NAME"},
		{"bad issuer", with(secret, "GIDORA_OIDC_PARTNERS_ISSUER=http://"+strings.ReplaceAll(testSecret, " ", "-")), "GIDORA_OIDC_PARTNERS_ISSUER"},
		{"not listed", []string{issuer, client, secret}, "GIDORA_OIDC_PARTNERS_CLIENT_SECRET"},
		{"misspelled", with("GIDORA_OIDC_PARTNERS_SECRET=" + testSecret), "GIDORA_OIDC_PARTNERS_SECRET"},
		{"bad ID", []string{"GIDORA_OIDC_PROVIDERS=" + strings.ReplaceAll(testSecret, " ", "_")}, "GIDORA_OIDC_PROVIDERS"},
		{"capital ID", []string{"GIDORA_OIDC_PROVIDERS=Partners"}, "GIDORA_OIDC_PROVIDERS"},
		{"twice", with("GIDORA_OIDC_PROVIDERS=partners,partners"), "GIDORA_OIDC_PROVIDERS"},
		{"main listed", with("GIDORA_OIDC_PROVIDERS=main partners"), "GIDORA_OIDC_PROVIDERS"},
		{"same issuer", with("GIDORA_OIDC_ISSUER=https://login.example.org", client, secret), "GIDORA_OIDC_ISSUER and GIDORA_OIDC_PARTNERS_ISSUER"},
		{"same name", with(issuer, client, "GIDORA_OIDC_NAME= partners"), "GIDORA_OIDC_NAME and GIDORA_OIDC_PARTNERS_NAME"},
		{"main half filled", with(issuer), "GIDORA_OIDC_CLIENT_ID"},
		{"signing out", with("GIDORA_OIDC_PARTNERS_SIGN_OUT=" + testSecret), "GIDORA_OIDC_PARTNERS_SIGN_OUT"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			all, err := ReadOIDC(tt.env)
			if err == nil {
				_, err = checkOIDC(all, "https://example.com")
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want one about %s", err, tt.want)
			}
			for _, form := range []string{testSecret, strings.ReplaceAll(testSecret, " ", "_"), strings.ReplaceAll(testSecret, " ", "-")} {
				if strings.Contains(err.Error(), form) {
					t.Error("the error has a value in it")
				}
			}
		})
	}
}
