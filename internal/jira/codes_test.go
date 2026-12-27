package jira

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestReportCodes(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	labels := regexp.MustCompile(`\.add\((?:comes|changes|behind), "([^"]+)"|\.notes = append\(\w+\.notes, "([^"]+)"`)
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range labels.FindAllStringSubmatch(string(src), -1) {
			label := m[1] + m[2]
			if label == "Importing administrator used for missing " {
				continue
			}
			if codes[label] == "" {
				t.Errorf("%s has no code for %q", file, label)
			}
		}
	}
	for _, k := range []crowd{watchers, voters} {
		for _, label := range []string{k.saved, k.anonymous, k.refused, k.vanished} {
			if codes[label] == "" {
				t.Errorf("no code for %q", label)
			}
		}
	}
	data, err := os.ReadFile("../../web/src/locales/en.json")
	var messages map[string]string
	if err != nil || json.Unmarshal(data, &messages) != nil {
		t.Fatal("cannot read messages")
	}
	for _, known := range []map[string]string{codes, skipCode} {
		for _, code := range known {
			if messages["jira."+code] == "" {
				t.Errorf("missing message for %s", code)
			}
		}
	}
}

func TestPageTransport(t *testing.T) {
	c, err := new(Runner).client("https://example.atlassian.net", "ada@example.com", rand.Text())
	if err != nil {
		t.Fatal(err)
	}
	tr, ok := c.http.Transport.(*http.Transport)
	if !ok || tr.Proxy != nil || tr != c.FileTransport {
		t.Fatal("expected the direct file transport")
	}
	for _, address := range []string{"127.0.0.1:443", "[::1]:443", "10.0.0.1:443"} {
		conn, err := tr.DialContext(t.Context(), "tcp", address)
		if err == nil {
			conn.Close()
		}
		if !errors.Is(err, unsafeRedirect) {
			t.Fatal("private address allowed")
		}
	}
}
