package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/occupysaas/gidora/internal/store/storetest"
)

func TestRunServesUntilCancelled(t *testing.T) {
	t.Setenv("GIDORA_ADDR", "127.0.0.1:0")
	t.Setenv("GIDORA_DATABASE_URL", storetest.URL(t))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	served := false
	err := run(ctx, func(address string) {
		// The listener is open already, so this waits until run serves.
		go func() {
			defer cancel()
			res, err := http.Get(address + "/healthz")
			if err != nil {
				t.Error(err)
				return
			}
			defer func() { _ = res.Body.Close() }()
			served = res.StatusCode == http.StatusOK
		}()
	})
	if err != nil {
		t.Fatalf("run = %v, want a clean stop", err)
	}
	if !served {
		t.Error("the server didn't answer")
	}
}

func TestRunRefusesBadSettings(t *testing.T) {
	tests := []struct{ name, addr, database, url, want string }{
		{"address", "not an address", "postgres://localhost/x", "", "listen"},
		{"no database", "127.0.0.1:0", "", "", "GIDORA_DATABASE_URL"},
		{"site with a path", "127.0.0.1:0", "postgres://localhost/x", "https://example.com/gidora", "GIDORA_URL"},
		{"site without a scheme", "127.0.0.1:0", "postgres://localhost/x", "example.com", "GIDORA_URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GIDORA_ADDR", tt.addr)
			t.Setenv("GIDORA_DATABASE_URL", tt.database)
			t.Setenv("GIDORA_URL", tt.url)
			err := run(t.Context(), func(string) { t.Error("it started") })
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("run = %v, want an error about %s", err, tt.want)
			}
		})
	}
}

func TestUnencrypted(t *testing.T) {
	t.Parallel()
	for site, want := range map[string]bool{
		"": false, "https://gidora.example.com": false, "http://localhost:8080": false, "http://127.0.0.1:8080": false, "http://[::1]:8080": false,
		"http://gidora.example.com": true, "http://192.168.1.5:8080": true, "http://localhost.example.com": true,
	} {
		if got := unencrypted(site); got != want {
			t.Errorf("unencrypted(%q) = %v, want %v", site, got, want)
		}
	}
}

func TestRunRefusesIncompleteProvider(t *testing.T) {
	t.Setenv("GIDORA_ADDR", "127.0.0.1:0")
	t.Setenv("GIDORA_DATABASE_URL", storetest.URL(t))
	t.Setenv("GIDORA_URL", "https://gidora.example.com")
	t.Setenv("GIDORA_OIDC_PROVIDERS", "partners")
	t.Setenv("GIDORA_OIDC_PARTNERS_ISSUER", "https://login.example.org")
	t.Setenv("GIDORA_OIDC_PARTNERS_CLIENT_SECRET", "hidden")
	err := run(t.Context(), func(string) { t.Error("it started") })
	if err == nil || !strings.Contains(err.Error(), "GIDORA_OIDC_PARTNERS_CLIENT_ID") || strings.Contains(err.Error(), "hidden") {
		t.Errorf("run = %v, want an error about the client ID without the secret", err)
	}
}

func TestAddUser(t *testing.T) {
	t.Setenv("GIDORA_DATABASE_URL", storetest.URL(t))
	add := func(password string, args ...string) error {
		file := filepath.Join(t.TempDir(), "password")
		if err := os.WriteFile(file, []byte(password+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		in, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = in.Close() }()
		return addUser(t.Context(), args, in, io.Discard)
	}
	if err := add("a long password", "-email", "ada@example.com", "-name", "Ada", "-admin"); err != nil {
		t.Fatal(err)
	}
	tests := []struct{ name, password, email, display, want string }{
		{"same email in capitals", "a long password", "ADA@example.com", "Ada", "another account"},
		{"short password", "short", "b@example.com", "B", "at least 12"},
		{"bad email", "a long password", "Ada <a@example.com>", "B", "email address"},
		{"no name", "a long password", "b@example.com", " ", "name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := add(tt.password, "-email", tt.email, "-name", tt.display)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("addUser = %v, want an error about %q", err, tt.want)
			}
		})
	}
}

func TestDemo(t *testing.T) {
	t.Setenv("GIDORA_DATABASE_URL", storetest.URL(t))
	if err := loadDemo(t.Context(), []string{"reset"}, nil, io.Discard); err == nil {
		t.Error("an unknown argument was accepted")
	}
	var first, second, third strings.Builder
	if err := loadDemo(t.Context(), nil, nil, &first); err != nil {
		t.Fatal(err)
	}
	if err := loadDemo(t.Context(), []string{"-reset"}, nil, &second); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(first.String(), "ada@example.com (administrator)") || first.String() == second.String() {
		t.Errorf("the demo printed %q, then %q, want accounts and a new password", first.String(), second.String())
	}

	file := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(file, []byte("my own password\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	if err := loadDemo(t.Context(), []string{"-reset", "-ask-password"}, in, &third); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(third.String(), "password") {
		t.Errorf("it printed %q, want nothing about a password that was given", third.String())
	}
}
