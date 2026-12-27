// Package pushtest stands for a browser and its push service in tests.
package pushtest

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/occupysaas/gidora/internal/push"
)

// Browser can read what is encrypted for it.
type Browser struct {
	Endpoint string
	private  *ecdh.PrivateKey
	secret   []byte
}

func NewBrowser(t *testing.T, endpoint string) Browser {
	t.Helper()
	private, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b := Browser{endpoint, private, make([]byte, 16)}
	_, _ = rand.Read(b.secret)
	return b
}

func (b Browser) Device() push.Device {
	return push.Device{Endpoint: b.Endpoint, PublicKey: b.private.PublicKey().Bytes(), Secret: b.secret}
}

// Body is what the app sends to turn alerts on.
func (b Browser) Body(name string) string {
	encode := base64.RawURLEncoding.EncodeToString
	data, _ := json.Marshal(map[string]string{
		"endpoint": b.Endpoint, "p256dh": encode(b.private.PublicKey().Bytes()), "auth": encode(b.secret), "name": name,
	})
	return string(data)
}

// Read decrypts a message of one record.
func (b Browser) Read(body []byte) (string, error) {
	if len(body) < 86 || body[20] != 65 || int(binary.BigEndian.Uint32(body[16:])) < len(body)-86 {
		return "", errors.New("not the expected header")
	}
	salt, public, record := body[:16], body[21:86], body[86:]
	sender, err := ecdh.P256().NewPublicKey(public)
	if err != nil {
		return "", err
	}
	shared, err := b.private.ECDH(sender)
	if err != nil {
		return "", err
	}
	input, err := hkdf.Key(sha256.New, shared, b.secret, "WebPush: info\x00"+string(b.private.PublicKey().Bytes())+string(public), 32)
	if err != nil {
		return "", err
	}
	key, err := hkdf.Key(sha256.New, input, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return "", err
	}
	nonce, err := hkdf.Key(sha256.New, input, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	plain, err := gcm.Open(nil, nonce, record, nil)
	if err != nil {
		return "", err
	}
	text, ok := strings.CutSuffix(strings.TrimRight(string(plain), "\x00"), "\x02")
	if !ok {
		return "", errors.New("the last record isn't marked")
	}
	return text, nil
}

// Request is what a service got.
type Request struct {
	URL    string
	Header http.Header
	Body   []byte
}

// Service takes every message until Answer says otherwise.
type Service struct {
	mu       sync.Mutex
	requests []Request
	status   int
	header   http.Header
}

// Answer changes the status of the next answers. 0 breaks the connection.
func (s *Service) Answer(status int, header http.Header) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.header = status, header
}

// Take returns what arrived since the last call.
func (s *Service) Take() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.requests
	s.requests = nil
	return all
}

func (s *Service) RoundTrip(r *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, Request{r.URL.String(), r.Header.Clone(), body})
	if s.status == 0 {
		return nil, errors.New("connection refused")
	}
	header := s.header
	if header == nil {
		header = http.Header{}
	}
	return &http.Response{StatusCode: s.status, Header: header, Body: io.NopCloser(strings.NewReader("private details")), Request: r}, nil
}
