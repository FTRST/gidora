// Package push sends messages to browsers through the services of their makers
// (RFC 8030). It encrypts them, so that only the browser can read them.
package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var b64 = base64.RawURLEncoding

// Device is where a browser wants its messages, and the keys for them.
type Device struct {
	Endpoint          string
	PublicKey, Secret []byte
}

// ErrDevice means that a device can't be used.
var ErrDevice = errors.New("not a usable push subscription")

// Check refuses keys of the wrong kind and addresses that aren't the public
// name of an HTTPS server. Transport checks where the name leads.
func (d Device) Check() error {
	if _, err := ecdh.P256().NewPublicKey(d.PublicKey); err != nil || len(d.Secret) != 16 {
		return ErrDevice
	}
	u, err := url.Parse(d.Endpoint)
	if err != nil || len(d.Endpoint) > 2048 || u.Scheme != "https" || u.User != nil || strings.Contains(d.Endpoint, "#") ||
		u.Port() != "" && u.Port() != "443" || strings.HasSuffix(u.Host, ":") || !publicName(u.Hostname()) {
		return ErrDevice
	}
	return nil
}

// Key signs messages, so that the services know that they come from the same
// server as the subscription (RFC 8292).
type Key struct{ private *ecdsa.PrivateKey }

// NewKey returns a key as the bytes that ReadKey reads.
func NewKey() ([]byte, error) {
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return private.Bytes()
}

func ReadKey(data []byte) (Key, error) {
	private, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), data)
	return Key{private}, err
}

// Public is what browsers need to subscribe.
func (k Key) Public() (string, error) {
	data, err := k.private.PublicKey.Bytes()
	return b64.EncodeToString(data), err
}

// authorization is for one service. site is this server's address, which tells
// the service whom to contact.
func (k Key) authorization(endpoint, site string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", ErrDevice
	}
	claims := map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": now.Add(12 * time.Hour).Unix()}
	if strings.HasPrefix(site, "https://") {
		claims["sub"] = site
	}
	body, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	token := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(body)
	hash := sha256.Sum256([]byte(token))
	r, s, err := ecdsa.Sign(rand.Reader, k.private, hash[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	public, err := k.Public()
	return "vapid t=" + token + "." + b64.EncodeToString(signature) + ", k=" + public, err
}

// block hides how long a message is. Every one of ours fits.
const block = 512

// encrypt follows RFC 8291. sender and salt must be new for each message.
func encrypt(message []byte, padding int, d Device, sender *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	browser, err := ecdh.P256().NewPublicKey(d.PublicKey)
	if err != nil {
		return nil, ErrDevice
	}
	shared, err := sender.ECDH(browser)
	if err != nil {
		return nil, err
	}
	public := sender.PublicKey().Bytes()
	info := "WebPush: info\x00" + string(d.PublicKey) + string(public)
	input, err := hkdf.Key(sha256.New, shared, d.Secret, info, 32)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, input, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, input, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	aesBlock, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(aesBlock)
	if err != nil {
		return nil, err
	}
	// The header of RFC 8188, then one record. 2 says that it is the last.
	out := binary.BigEndian.AppendUint32(bytes.Clone(salt), 4096)
	out = append(append(out, byte(len(public))), public...)
	record := append(append(bytes.Clone(message), 2), make([]byte, padding)...)
	return gcm.Seal(out, nonce, record, nil), nil
}

// Answer is what a service said about a message.
type Answer struct {
	Status int
	// After is how long it wants us to wait before the next try, or 0.
	After time.Duration
}

// Sent says whether the service took the message.
func (a Answer) Sent() bool { return a.Status >= 200 && a.Status < 300 }

// Gone says whether the browser gave up the subscription.
func (a Answer) Gone() bool { return a.Status == http.StatusNotFound || a.Status == http.StatusGone }

// Later says whether another try can help.
func (a Answer) Later() bool { return a.Status == http.StatusTooManyRequests || a.Status >= 500 }

// Send hands a message to the service of d, which keeps it for life at most.
// Errors don't contain the endpoint, which is a secret.
func Send(ctx context.Context, client http.RoundTripper, key Key, site string, d Device, message []byte, life time.Duration) (Answer, error) {
	if err := d.Check(); err != nil {
		return Answer{}, err
	}
	sender, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return Answer{}, err
	}
	salt := make([]byte, 16)
	_, _ = rand.Read(salt) // never fails
	body, err := encrypt(message, block-(len(message)+1)%block, d, sender, salt)
	if err != nil {
		return Answer{}, err
	}
	authorization, err := key.authorization(d.Endpoint, site, time.Now())
	if err != nil {
		return Answer{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.Endpoint, bytes.NewReader(body))
	if err != nil {
		return Answer{}, ErrDevice
	}
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.Itoa(int(life.Seconds())))
	req.Header.Set("Urgency", "normal")
	// A round trip never follows a redirect.
	res, err := client.RoundTrip(req)
	if err != nil {
		return Answer{}, err
	}
	_ = res.Body.Close()
	out := Answer{Status: res.StatusCode}
	if seconds, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && seconds > 0 {
		out.After = time.Duration(min(seconds, 24*60*60)) * time.Second
	}
	return out, nil
}
