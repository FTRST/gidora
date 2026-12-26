package auth

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// OIDCConfig is empty when the site only accepts passwords.
type OIDCConfig struct {
	Issuer, ClientID, ClientSecret, Name string
	// GroupsClaim names the claim with someone's groups, "groups" if it's empty.
	GroupsClaim string
	// Scopes are asked for on top of the usual ones, separated by spaces.
	Scopes string
}

func secureEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.Contains(raw, "#") {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())
}

type openID struct {
	accounts *Service
	config   OIDCConfig
	redirect string
	mu       sync.Mutex
	provider *provider
}

type provider struct {
	client   oauth2.Config
	verifier *oidc.IDTokenVerifier
}

// Bound key refreshes too, which can outlive the request that started them.
// A redirect must never forward a code or client secret to another endpoint.
var providerHTTP = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (o *openID) discover(ctx context.Context) (*provider, error) {
	// Time spent waiting for another discovery counts against this attempt.
	ctx, cancel := context.WithTimeout(ctx, providerHTTP.Timeout)
	defer cancel()
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider != nil {
		return o.provider, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p, err := oidc.NewProvider(ctx, o.config.Issuer)
	if err != nil {
		return nil, err
	}
	endpoint := p.Endpoint()
	var metadata struct {
		Keys       string   `json:"jwks_uri"`
		Algorithms []string `json:"id_token_signing_alg_values_supported"`
	}
	if p.Claims(&metadata) != nil || !secureEndpoint(endpoint.AuthURL) || !secureEndpoint(endpoint.TokenURL) || !secureEndpoint(metadata.Keys) {
		return nil, errors.New("invalid provider endpoints")
	}
	var algorithms []string
	for _, alg := range metadata.Algorithms {
		switch alg {
		case "RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384", "ES512", "EdDSA":
			algorithms = append(algorithms, alg)
		}
	}
	if len(metadata.Algorithms) == 0 {
		algorithms = []string{"RS256"}
	}
	if len(algorithms) == 0 {
		return nil, errors.New("no supported signature algorithm")
	}
	if o.config.ClientSecret == "" {
		endpoint.AuthStyle = oauth2.AuthStyleInParams
	}
	scopes := []string{oidc.ScopeOpenID, "email", "profile"}
	for _, scope := range strings.Fields(o.config.Scopes) {
		if !slices.Contains(scopes, scope) {
			scopes = append(scopes, scope)
		}
	}
	o.provider = &provider{
		client: oauth2.Config{
			ClientID: o.config.ClientID, ClientSecret: o.config.ClientSecret,
			Endpoint: endpoint, RedirectURL: o.redirect,
			Scopes: scopes,
		},
		verifier: p.VerifierContext(oidc.ClientContext(context.Background(), providerHTTP), &oidc.Config{ClientID: o.config.ClientID, SupportedSigningAlgs: algorithms}),
	}
	return o.provider, nil
}

type identity struct {
	issuer, subject, email, name string
	verified                     bool
	groups                       []string // nil if the provider didn't say
}

func (p *provider) verify(ctx context.Context, raw, issuer, nonce, groupsClaim string) (*identity, error) {
	token, err := p.verifier.Verify(ctx, raw)
	if err != nil {
		return nil, err
	}
	// Verify checks signature, audience, expiry and issuer (with a Google alias).
	// Require the exact configured issuer and check nonce and authorized party here.
	var claims map[string]any
	if token.Claims(&claims) != nil || token.Issuer != issuer || token.Subject == "" || token.Nonce != nonce || !token.Expiry.After(time.Now()) {
		return nil, errors.New("invalid ID token claims")
	}
	if azp, present := claims["azp"]; (present || len(token.Audience) > 1) && azp != p.client.ClientID {
		return nil, errors.New("wrong authorized party")
	}
	email, _ := claims["email"].(string)
	name, _ := claims["name"].(string)
	return &identity{issuer: issuer, subject: token.Subject, email: email, name: name, verified: claims["email_verified"] == true, groups: groupNames(claims[groupsClaim])}, nil
}
