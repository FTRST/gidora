package main

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestImportJira(t *testing.T) {
	t.Setenv("GIDORA_DATABASE_URL", "")
	for _, tt := range []struct {
		args []string
		want string
	}{
		{nil, "usage"},
		{[]string{"-site", "https://example.org", "-email", "ada@example.com", "-project", "SHOP"}, "GIDORA_DATABASE_URL"},
		{[]string{"-check"}, "-project"},
		{[]string{"-check", "-token", "private"}, "usage"},
		{[]string{"-check", "-site", "https://example.org", "-email", "ada@example.com", "-project", "SHOP"}, "token"},
	} {
		in, err := os.Open(os.DevNull)
		if err != nil {
			t.Fatal(err)
		}
		err = importJira(t.Context(), tt.args, in, io.Discard)
		in.Close()
		if err == nil || !strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), "private") {
			t.Errorf("want %q, got %v", tt.want, err)
		}
	}
}
