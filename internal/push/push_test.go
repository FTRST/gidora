package push

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func decode(t *testing.T, text string) []byte {
	t.Helper()
	data, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The example in section 5 of RFC 8291.
func TestEncryptExample(t *testing.T) {
	sender, err := ecdh.P256().NewPrivateKey(decode(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	d := Device{
		PublicKey: decode(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"),
		Secret:    decode(t, "BTBZMqHH6r4Tts7J_aSIgg"),
	}
	got, err := encrypt([]byte("When I grow up, I want to be a watermelon"), 0, d, sender, decode(t, "DGv6ra1nlYgDCS1FRnbzlw"))
	if err != nil {
		t.Fatal(err)
	}
	const want = "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if b64.EncodeToString(got) != want {
		t.Errorf("got %s", b64.EncodeToString(got))
	}
}

func TestAuthorization(t *testing.T) {
	data, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	key, err := ReadKey(data)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	for site, sub := range map[string]any{"https://gidora.example.com": "https://gidora.example.com", "http://localhost:8080": nil, "": nil} {
		header, err := key.authorization("https://push.example.net/a/secret", site, now)
		if err != nil {
			t.Fatal(err)
		}
		token, public, ok := strings.Cut(strings.TrimPrefix(header, "vapid t="), ", k=")
		parts := strings.Split(token, ".")
		if !ok || len(parts) != 3 {
			t.Fatalf("the header is %s", header)
		}
		var claims map[string]any
		if err := json.Unmarshal(decode(t, parts[1]), &claims); err != nil {
			t.Fatal(err)
		}
		if claims["aud"] != "https://push.example.net" || claims["exp"] != float64(now.Add(12*time.Hour).Unix()) || claims["sub"] != sub {
			t.Errorf("claims = %v", claims)
		}
		verifying, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), decode(t, public))
		if err != nil {
			t.Fatal(err)
		}
		hash, signature := sha256.Sum256([]byte(parts[0]+"."+parts[1])), decode(t, parts[2])
		if len(signature) != 64 || !ecdsa.Verify(verifying, hash[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])) {
			t.Error("the signature doesn't fit")
		}
	}
}

func usable(t *testing.T, endpoint string) Device {
	t.Helper()
	return Device{
		Endpoint:  endpoint,
		PublicKey: decode(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"),
		Secret:    make([]byte, 16),
	}
}

func TestCheck(t *testing.T) {
	for _, endpoint := range []string{"https://push.example.net/a", "https://push.example.net:443/a?b=c", "https://push.example.net./a"} {
		if err := usable(t, endpoint).Check(); err != nil {
			t.Errorf("%s: %v", endpoint, err)
		}
	}
	for _, endpoint := range []string{
		"", "/a", "http://push.example.net/a", "https://push.example.net:8443/a", "https://push.example.net:/a", "https://me@push.example.net/a",
		"https://push.example.net/a#b", "https://localhost/a", "https://localhost./a", "https:///a", "https://127.0.0.1/a", "https://127.1/a",
		"https://2130706433/a", "https://0x7f.1/a", "https://10.0.0.0x1/a", "https://[::1]/a", "https://[::ffff:127.0.0.1]/a", "https://8.8.8.8/a",
		"https://push.example.net/" + strings.Repeat("a", 2048),
	} {
		if usable(t, endpoint).Check() == nil {
			t.Errorf("%.60s was accepted", endpoint)
		}
	}
	short, wrong := usable(t, "https://push.example.net/a"), usable(t, "https://push.example.net/a")
	short.Secret = short.Secret[1:]
	wrong.PublicKey = make([]byte, 65)
	if short.Check() == nil || wrong.Check() == nil {
		t.Error("keys that can't work were accepted")
	}
}

func TestPublicAddresses(t *testing.T) {
	for _, ip := range []string{"8.8.8.8", "1.1.1.1", "172.32.0.1", "100.128.0.1", "::ffff:8.8.8.8", "2606:4700::1111", "2a00:1450::1"} {
		if !public(netip.MustParseAddr(ip)) {
			t.Errorf("%s was refused", ip)
		}
	}
	for _, ip := range []string{
		"0.0.0.0", "0.1.2.3", "10.0.0.1", "100.64.0.1", "127.0.0.1", "127.9.9.9", "169.254.169.254", "172.16.0.1", "192.168.1.1", "192.0.0.8",
		"192.0.2.1", "198.18.0.1", "198.51.100.1", "203.0.113.1", "224.0.0.1", "240.0.0.1", "255.255.255.255",
		"::", "::1", "::127.0.0.1", "::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:169.254.169.254", "64:ff9b::7f00:1", "64:ff9b:1::1", "100::1",
		"2001::1", "2001:db8::1", "2002:7f00:1::1", "3fff::1", "fc00::1", "fd00:ec2::254", "fe80::1", "fe80::1%eth0", "fec0::1", "ff02::1",
	} {
		if public(netip.MustParseAddr(ip)) {
			t.Errorf("%s was accepted", ip)
		}
	}
}

func TestTransport(t *testing.T) {
	reached := false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer srv.Close()
	transport := Transport()
	defer transport.CloseIdleConnections()
	port := srv.URL[strings.LastIndexByte(srv.URL, ':'):]
	// The name localhost shows that the address counts, whatever led to it.
	for _, to := range []string{"https://127.0.0.1" + port, "https://localhost" + port, "https://localhost", "https://[::1]", "https://[::ffff:127.0.0.1]", "https://169.254.169.254", "https://8.8.8.8:8443"} {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, to, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := transport.RoundTrip(req)
		cancel()
		if err == nil {
			_ = res.Body.Close()
		}
		if !errors.Is(err, ErrAddress) {
			t.Errorf("%s: %v", to, err)
		}
	}
	if reached {
		t.Error("the server was reached")
	}
}

type answer func(*http.Request) (*http.Response, error)

func (a answer) RoundTrip(r *http.Request) (*http.Response, error) { return a(r) }

func TestSendDoesNotFollow(t *testing.T) {
	data, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	key, err := ReadKey(data)
	if err != nil {
		t.Fatal(err)
	}
	calls, lengths := 0, map[int64]bool{}
	service := answer(func(r *http.Request) (*http.Response, error) {
		calls++
		lengths[r.ContentLength] = true
		return &http.Response{StatusCode: 307, Header: http.Header{"Location": {"https://10.0.0.1/"}, "Retry-After": {"60"}}, Body: http.NoBody, Request: r}, nil
	})
	d := usable(t, "https://push.example.net/a")
	for i, text := range []string{"short", strings.Repeat("long", 40)} {
		got, err := Send(t.Context(), service, key, "", d, []byte(text), time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != 307 || got.Sent() || got.Gone() || got.Later() || got.After != time.Minute || calls != i+1 {
			t.Errorf("answer %+v after %d requests", got, calls)
		}
	}
	if len(lengths) != 1 {
		t.Errorf("the length shows the text: %v", lengths)
	}
}
