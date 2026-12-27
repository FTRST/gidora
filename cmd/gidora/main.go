// Command gidora runs the Gidora server and manages its accounts.
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/attachments"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/automation"
	"github.com/occupysaas/gidora/internal/demo"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/jira"
	"github.com/occupysaas/gidora/internal/mail"
	"github.com/occupysaas/gidora/internal/notifications"
	"github.com/occupysaas/gidora/internal/outbound"
	"github.com/occupysaas/gidora/internal/s3"
	"github.com/occupysaas/gidora/internal/server"
	"github.com/occupysaas/gidora/internal/store"
	"github.com/occupysaas/gidora/internal/webhooks"
	"github.com/occupysaas/gidora/web"
	"golang.org/x/term"
)

// version is set by scripts/build-release.sh and the Dockerfile.
var version = "dev"

const usage = `Usage:
  gidora                                         run the server
  gidora add-user -email ADDRESS -name NAME [-admin]
                                                 add an account; asks for the password
  gidora allow-passwords                         let people sign in with passwords again
  gidora demo [-reset] [-ask-password]           fill an empty database with made-up content;
                                                 -reset starts a demo over
  gidora import-jira -site URL -email ADDRESS -project KEY [-project KEY ...] [-check | -admin ADDRESS] [-people people.csv]
                                                 import or resume Jira Cloud projects. Use -check for a preview
                                                 read the API token from the terminal or standard input
  gidora check-files                             ask storage for every file the database names and list
                                                 the ones that are missing
  gidora version                                 print the version
  gidora help                                    print this text

Settings, from the environment:
  GIDORA_DATABASE_URL        the PostgreSQL database, optional for import-jira -check
  GIDORA_ADDR                the address to listen on, 127.0.0.1:8080 by default
  GIDORA_URL                 the site's public address, needed behind a proxy, for HTTPS or OpenID Connect
  GIDORA_PROXIES             networks of your proxies, such as 172.18.0.0/16. Their X-Forwarded-For
                             header says where a request comes from, which limits sign-in attempts
  GIDORA_OIDC_ISSUER         provider URL, paired with GIDORA_OIDC_CLIENT_ID
  GIDORA_OIDC_CLIENT_ID      registered client ID
  GIDORA_OIDC_CLIENT_SECRET  leave empty for a public client
  GIDORA_OIDC_NAME           button label, single sign-on by default
  GIDORA_OIDC_GROUPS_CLAIM   claim with someone's groups, groups by default. A dot goes into a claim
  GIDORA_OIDC_SCOPES         more scopes to ask for, separated by spaces
  GIDORA_OIDC_SIGN_OUT       true to go on to the provider after signing out, to sign out there too
  GIDORA_OIDC_PROVIDERS      IDs of more providers, such as partners. Each has the settings above
                             with its ID in the name, such as GIDORA_OIDC_PARTNERS_ISSUER
  GIDORA_ATTACHMENT_MB       largest file on an issue in MiB, 25 by default; 0 turns files off
  GIDORA_S3_URL              address of the bucket for files, such as https://s3.example.com/bucket
                             or https://bucket.s3.example.com; without it files stay in the database
  GIDORA_S3_REGION           region of the bucket
  GIDORA_S3_ACCESS_KEY       access key for the bucket, paired with GIDORA_S3_SECRET_KEY
  GIDORA_S3_SECRET_KEY       secret key for the bucket
  GIDORA_S3_KEEP_DAYS        days to keep an object after its file is deleted, 7 by default
  GIDORA_WEBHOOK_NETWORKS    networks that webhooks may reach besides public addresses, such as
                             10.0.0.0/8,fd00:1::/64. Only these also work without HTTPS
  GIDORA_SMTP_ADDR           mail server, such as smtp.example.com:587, for sending email
  GIDORA_SMTP_FROM           sender, such as Gidora <gidora@example.com>
  GIDORA_SMTP_USERNAME       leave empty if the server needs no sign-in
  GIDORA_SMTP_PASSWORD       paired with GIDORA_SMTP_USERNAME
  GIDORA_SMTP_TLS            off for a server on a private network without TLS
  GIDORA_SMTP_OAUTH_TOKEN_URL      token endpoint for sign-in with OAuth, such as https://login.example.com/oauth/token
  GIDORA_SMTP_OAUTH_CLIENT_ID      client ID at the token endpoint, with the secret below
  GIDORA_SMTP_OAUTH_CLIENT_SECRET  client secret at the token endpoint
  GIDORA_SMTP_OAUTH_SCOPES         scopes to ask for, separated by spaces
  GIDORA_SMTP_OAUTH_REFRESH_TOKEN  refresh token, when one was got elsewhere; without it the client
                                   credentials grant is used
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch args := os.Args[1:]; {
	case len(args) == 0:
		err = run(ctx, func(string) {})
	case args[0] == "import-jira":
		err = importJira(ctx, args[1:], os.Stdin, os.Stdout)
	case args[0] == "add-user":
		err = addUser(ctx, args[1:], os.Stdin, os.Stdout)
	case args[0] == "allow-passwords" && len(args) == 1:
		err = allowPasswords(ctx, os.Stdout)
	case args[0] == "demo":
		err = loadDemo(ctx, args[1:], os.Stdin, os.Stdout)
	case args[0] == "check-files" && len(args) == 1:
		err = checkFiles(ctx, os.Stdout)
	case args[0] == "version":
		fmt.Println(version)
	case args[0] == "help":
		fmt.Print(usage)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		slog.Error("gidora stopped", "error", err)
		os.Exit(1)
	}
}

func openStore(ctx context.Context) (*pgxpool.Pool, error) {
	address := os.Getenv("GIDORA_DATABASE_URL")
	if address == "" {
		return nil, errors.New("set GIDORA_DATABASE_URL to a PostgreSQL database, such as postgres://user:password@localhost:5432/gidora")
	}
	return store.Open(ctx, address)
}

// siteURL checks GIDORA_URL.
func siteURL() (string, error) {
	text := strings.TrimSuffix(os.Getenv("GIDORA_URL"), "/")
	if text == "" {
		return "", nil
	}
	u, err := url.Parse(text)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || text != u.Scheme+"://"+u.Host {
		return "", errors.New("GIDORA_URL must look like https://gidora.example.com, without a path")
	}
	return text, nil
}

// unencrypted says whether passwords leave the computer without HTTPS.
func unencrypted(site string) bool {
	u, err := url.Parse(site)
	if err != nil || u.Scheme != "http" {
		return false
	}
	ip, err := netip.ParseAddr(u.Hostname())
	return u.Hostname() != "localhost" && (err != nil || !ip.IsLoopback())
}

// fileLimit reads GIDORA_ATTACHMENT_MB and returns bytes.
func fileLimit() (int64, error) {
	text := os.Getenv("GIDORA_ATTACHMENT_MB")
	if text == "" {
		text = "25"
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil || n < 0 || n > 1024 {
		return 0, errors.New("GIDORA_ATTACHMENT_MB must be a whole number from 0 to 1024")
	}
	return n << 20, nil
}

// storageClient reads the bucket's settings. It returns nil if none are set.
func storageClient() (*s3.Client, error) {
	return s3.New(s3.Config{
		URL:       os.Getenv("GIDORA_S3_URL"),
		Region:    os.Getenv("GIDORA_S3_REGION"),
		AccessKey: os.Getenv("GIDORA_S3_ACCESS_KEY"),
		SecretKey: os.Getenv("GIDORA_S3_SECRET_KEY"),
	})
}

// s3KeepDays reads GIDORA_S3_KEEP_DAYS.
func s3KeepDays() (int, error) {
	text := os.Getenv("GIDORA_S3_KEEP_DAYS")
	if text == "" {
		return 7, nil
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 {
		return 0, errors.New("GIDORA_S3_KEEP_DAYS must be a whole number of days, 1 or more")
	}
	return n, nil
}

// run serves until ctx is cancelled, then lets open requests finish. It calls
// ready with the site's address once requests are accepted.
func run(ctx context.Context, ready func(address string)) error {
	site, err := siteURL()
	if err != nil {
		return err
	}
	if unencrypted(site) {
		slog.Warn("GIDORA_URL has no HTTPS, so others on the way can read passwords: see docs/security.md")
	}
	sender, err := mail.New(mail.Config{
		Addr:     os.Getenv("GIDORA_SMTP_ADDR"),
		From:     os.Getenv("GIDORA_SMTP_FROM"),
		Username: os.Getenv("GIDORA_SMTP_USERNAME"),
		Password: os.Getenv("GIDORA_SMTP_PASSWORD"),
		TLS:      os.Getenv("GIDORA_SMTP_TLS"),
		OAuth: mail.OAuth{
			TokenURL:     os.Getenv("GIDORA_SMTP_OAUTH_TOKEN_URL"),
			ClientID:     os.Getenv("GIDORA_SMTP_OAUTH_CLIENT_ID"),
			ClientSecret: os.Getenv("GIDORA_SMTP_OAUTH_CLIENT_SECRET"),
			Scopes:       strings.Fields(os.Getenv("GIDORA_SMTP_OAUTH_SCOPES")),
			RefreshToken: os.Getenv("GIDORA_SMTP_OAUTH_REFRESH_TOKEN"),
		},
	}, site)
	if err != nil {
		return err
	}
	providers, err := auth.ReadOIDC(os.Environ())
	if err != nil {
		return err
	}
	limit, err := fileLimit()
	if err != nil {
		return err
	}
	bucket, err := storageClient()
	if err != nil {
		return err
	}
	keep, err := s3KeepDays()
	if err != nil {
		return err
	}
	networks, err := outbound.ReadNetworks(os.Getenv("GIDORA_WEBHOOK_NETWORKS"))
	if err != nil {
		return fmt.Errorf("GIDORA_WEBHOOK_NETWORKS: %w", err)
	}
	proxies, err := outbound.ReadNetworks(os.Getenv("GIDORA_PROXIES"))
	if err != nil {
		return fmt.Errorf("GIDORA_PROXIES: %w", err)
	}
	addr := os.Getenv("GIDORA_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	defer func() { _ = ln.Close() }()
	db, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	imports := &jira.Runner{}
	live := &notifications.Live{DB: db}
	hooks := &webhooks.Service{DB: db, Networks: networks, Host: ln.Addr().String()}
	automatic := &automation.Service{DB: db}
	files := &attachments.Service{DB: db, Store: bucket, KeepDays: keep}
	handler, err := server.New(server.Config{
		Jira: imports,
		App:  web.Dist(), DB: db, URL: site, Version: version, Mail: sender, FileLimit: limit,
		OIDC: providers, Live: live, Webhooks: hooks, Automation: automatic, S3: bucket, S3KeepDays: keep, Proxies: proxies,
	})
	if err != nil {
		return err
	}
	working, stop := context.WithCancel(ctx)
	var work sync.WaitGroup
	// Before the database closes, so that the last message is finished.
	defer func() { stop(); work.Wait() }()
	work.Go(func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			if _, err := db.Exec(working, "SELECT expire_audit(), expire_oauth()"); err != nil && working.Err() == nil {
				slog.Error("expire administrative history and OAuth access", "error", err)
			}
			select {
			case <-working.Done():
				return
			case <-ticker.C:
			}
		}
	})
	work.Go(func() { live.Run(working) })
	work.Go(func() { hooks.Run(working) })
	work.Go(func() { automatic.Run(working) })
	work.Go(func() { issues.RunBulk(working, db) })
	work.Go(func() { notifications.Alerts{DB: db, Site: site}.Run(working) })
	if sender != nil {
		work.Go(func() { notifications.Emails{DB: db, Mail: sender, Site: site}.Run(working) })
	}
	if bucket != nil {
		work.Go(func() { files.Run(working) })
	}
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	address := "http://" + ln.Addr().String()
	slog.Info("gidora is ready", "address", address)
	ready(address)

	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	var serveErr error
	select {
	case serveErr = <-failed:
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := imports.Shutdown(shutdown); err != nil {
		return fmt.Errorf("stop Jira import: %w", err)
	}
	if serveErr != nil {
		return fmt.Errorf("serve: %w", serveErr)
	}
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shut down: %w", err)
	}
	return nil
}

// addUser adds an account. Until there are pages for it, this is also how the
// first administrator is made.
func addUser(ctx context.Context, args []string, in *os.File, out io.Writer) error {
	var u auth.User
	flags := flag.NewFlagSet("add-user", flag.ContinueOnError)
	flags.StringVar(&u.Email, "email", "", "email address, used to sign in")
	flags.StringVar(&u.DisplayName, "name", "", "name that other people see")
	flags.BoolVar(&u.Administrator, "admin", false, "may see and change everything")
	if err := flags.Parse(args); err != nil {
		return err
	}
	password, err := readPassword(in, out)
	if err != nil {
		return fmt.Errorf("read the password: %w", err)
	}
	db, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	id, err := auth.AddUser(ctx, db, u, password)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Added %s with account ID %s\n", u.Email, id)
	return err
}

// allowPasswords undoes the setting that only lets people in through a provider.
func allowPasswords(ctx context.Context, out io.Writer) error {
	db, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := auth.AllowPasswords(ctx, db); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "People can sign in with a password again. To add an administrator with one, use gidora add-user -admin.")
	return err
}

// loadDemo fills the database with made-up content and prints how to sign in.
func loadDemo(ctx context.Context, args []string, in *os.File, out io.Writer) error {
	flags := flag.NewFlagSet("demo", flag.ContinueOnError)
	reset := flags.Bool("reset", false, "replace demo accounts and projects, keeping roles and statuses")
	ask := flags.Bool("ask-password", false, "ask for the password of the demo accounts, or read it from standard input, instead of making one up")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("gidora demo doesn't know %q", flags.Arg(0))
	}
	password := rand.Text()
	if *ask {
		var err error
		if password, err = readPassword(in, out); err != nil {
			return fmt.Errorf("read the password: %w", err)
		}
	}
	db, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := demo.Load(ctx, db, password, *reset); err != nil {
		return err
	}
	text := "The demo is ready. You can sign in as:\n"
	for _, u := range demo.People() {
		text += "  " + u.Email
		if u.Administrator {
			text += " (administrator)"
		}
		text += "\n"
	}
	if !*ask {
		text += "The password for all of them, shown only now: " + password + "\n"
	}
	_, err = io.WriteString(out, text)
	return err
}

// checkFiles asks storage about every file that the database says is there.
func checkFiles(ctx context.Context, out io.Writer) error {
	bucket, err := storageClient()
	if err != nil {
		return err
	}
	if bucket == nil {
		return errors.New("set GIDORA_S3_URL, GIDORA_S3_REGION, GIDORA_S3_ACCESS_KEY and GIDORA_S3_SECRET_KEY to check files in storage")
	}
	db, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	missing, total, err := attachments.MissingFiles(ctx, db, bucket)
	if err != nil {
		return err
	}
	for _, f := range missing {
		if _, err := fmt.Fprintf(out, "Missing: attachment %d %q, object %s\n", f.ID, f.Filename, f.Key); err != nil {
			return err
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%d of %d files are missing from storage", len(missing), total)
	}
	_, err = fmt.Fprintf(out, "All %d files are in storage.\n", total)
	return err
}

// readPassword asks at a terminal without showing the password. Otherwise it
// reads one line.
func readPassword(in *os.File, out io.Writer) (string, error) {
	return readSecret(in, out, "Password (at least 12 characters): ")
}

func readSecret(in *os.File, out io.Writer, prompt string) (string, error) {
	if fd := int(in.Fd()); term.IsTerminal(fd) {
		_, _ = fmt.Fprint(out, prompt)
		password, err := term.ReadPassword(fd)
		_, _ = fmt.Fprintln(out)
		return string(password), err
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if errors.Is(err, io.EOF) {
		err = nil
	}
	return strings.TrimRight(line, "\r\n"), err
}
