// Package jira checks and imports Jira Cloud projects for server administrators.
package jira

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/occupysaas/gidora/internal/outbound"
)

type Client struct {
	progress  func(key string, count, estimate int) error
	reported  func(*report)
	checked   people
	FileLimit int64
	// Only the in-memory test site replaces the direct file transport.
	FileTransport http.RoundTripper

	loopback           bool
	site, email, token string
	http               *http.Client
	busy               chan struct{}
}

func New(site, email, token string) (*Client, error) {
	return newClient(site, email, token, false)
}

// Use sends the requests to the site another way, such as to a made-up site in tests.
func (c *Client) Use(t http.RoundTripper) { c.http.Transport = t }

var hostname = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?$`)

func newClient(site, email, token string, loopback bool) (*Client, error) {
	site = strings.TrimSuffix(site, "/")
	u, err := url.Parse(site)
	bad := errors.New("use an HTTPS Jira Cloud site without a path, port or sign-in details")
	if err != nil || u.Host == "" || u.User != nil || site != u.Scheme+"://"+u.Host {
		return nil, bad
	}
	if !(loopback && u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback()) {
		if u.Scheme != "https" || len(u.Host) > 253 {
			return nil, bad
		}
		for label := range strings.SplitSeq(u.Host, ".") {
			if len(label) > 63 || !hostname.MatchString(label) {
				return nil, bad
			}
		}
	}
	if !strings.Contains(email, "@") || strings.ContainsAny(email, ":\r\n ") || strings.TrimSpace(token) == "" {
		return nil, errors.New("provide your Jira email address and API token")
	}
	h := &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	// With a proxy, whoever runs the server has decided how it reaches the internet.
	request := &http.Request{URL: u}
	if proxy, err := http.ProxyFromEnvironment(request); proxy == nil && err == nil {
		transport := outbound.Transport(func(to netip.AddrPort) error {
			if !publicAddress(to.Addr(), loopback) {
				return notPublic
			}
			return nil
		})
		transport.MaxResponseHeaderBytes = 1 << 20
		h.Transport = transport
	}
	return &Client{
		FileLimit: 25 << 20, FileTransport: fileTransport(loopback), loopback: loopback,
		site: site, email: email, token: token, http: h, busy: make(chan struct{}, 1),
	}, nil
}

const platform = "/rest/api/3/"
const boards = "/rest/agile/1.0/board"

var reads = regexp.MustCompile(`^/rest/(api/3/(serverInfo|myself|user/bulk|project/search|project/[A-Z][A-Z0-9_]*(/statuses|/roledetails|/role/[0-9]+)?|field|search/jql|issue/[A-Z][A-Z0-9_]*-[0-9]+/(comment|worklog|watchers|votes|remotelink))|agile/1\.0/board(/[0-9]+/sprint)?)$`)

var (
	credentials = errors.New("check your Jira email address and API token")
	denied      = errors.New("Jira denied access. Ask a Jira administrator for permission")
	missing     = errors.New("Jira could not find this resource. Check the site, project key and browse permission")
	invalid     = errors.New("unexpected Jira response. Check the Jira Cloud address and try again")
)

func (c *Client) read(ctx context.Context, path string, q url.Values, body, out any) error {
	method := "GET"
	var data []byte
	switch path {
	case platform + "changelog/bulkfetch", platform + "search/approximate-count":
		method = "POST"
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			return errors.New("cannot prepare Jira request")
		}
	default:
		if !reads.MatchString(path) || body != nil {
			return errors.New("unsupported Jira operation")
		}
	}
	address := c.site + path
	if len(q) > 0 {
		address += "?" + q.Encode()
	}
	select {
	case c.busy <- struct{}{}:
		defer func() { <-c.busy }()
	case <-ctx.Done():
		return ctx.Err()
	}
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(data))
		if err != nil {
			return errors.New("check the Jira site address")
		}
		req.SetBasicAuth(c.email, c.token)
		req.Header.Set("Accept", "application/json")
		if method == "POST" {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := c.http.Do(req)
		if errors.Is(err, notPublic) {
			return errors.New("check the Jira site address")
		}
		var after string
		if err == nil {
			code := res.StatusCode
			if code == 429 || code == 503 {
				after = res.Header.Get("Retry-After")
			}
			if err = decode(res, out); !errors.Is(err, temporary) {
				return err
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if attempt == 3 {
			return errors.New("Jira is unavailable or rate limited. Check the connection and try again later")
		}
		if err := wait(ctx, retryAfter(after, attempt)); err != nil {
			return err
		}
	}
}

var notPublic = errors.New("the address is not on the internet")
var temporary = errors.New("temporary failure")

func decode(res *http.Response, out any) error {
	defer res.Body.Close()
	code := res.StatusCode
	switch {
	case code == 401:
		return credentials
	case code == 403:
		return denied
	case code == 404:
		return missing
	case code == 429 || code >= 500:
		return temporary
	case code >= 300 && code < 400:
		return errors.New("Jira redirected the request. Use the site's direct HTTPS address")
	case code != 200:
		return fmt.Errorf("Jira returned HTTP %d. Check the site and project key", code)
	}
	const limit = 32 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if len(b) > limit {
		return errors.New("Jira response exceeds the 32 MiB limit. Check for very large issues")
	}
	if err != nil {
		return temporary
	}
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) || json.Unmarshal(b, out) != nil {
		return invalid
	}
	return nil
}

func retryAfter(value string, attempt int) time.Duration {
	const limit = 5 * time.Minute
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil && seconds >= 0 {
		return time.Duration(min(seconds, 300)) * time.Second
	}
	if date, err := http.ParseTime(value); err == nil {
		return min(limit, max(0, time.Until(date)))
	}
	return time.Second << attempt
}

func wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
