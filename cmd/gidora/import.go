package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/jira"
)

func importJira(ctx context.Context, args []string, in *os.File, out io.Writer) error {
	flags := flag.NewFlagSet("import-jira", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	site := flags.String("site", "", "Jira Cloud site")
	email := flags.String("email", "", "Jira email address")
	check := flags.Bool("check", false, "report without importing")
	people := flags.String("people", "", "CSV file for account matching")
	var keys []string
	flags.Func("project", "project key, repeat for more projects", func(key string) error {
		key = strings.ToUpper(key)
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
		return nil
	})
	const help = "usage: gidora import-jira -site URL -email ADDRESS -project KEY [-project KEY ...] -check [-people people.csv]"
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		if errors.Is(err, flag.ErrHelp) {
			_, err = io.WriteString(out, help+"\n")
			return err
		}
		return errors.New(help)
	}
	if !*check {
		return errors.New("importing isn't available yet. Use -check to preview a Jira Cloud project")
	}
	if *site == "" || *email == "" || len(keys) == 0 {
		return errors.New(help)
	}
	token, err := readSecret(in, os.Stderr, "Jira API token: ")
	if err != nil || token == "" {
		return errors.New("provide a Jira API token on standard input")
	}
	client, err := jira.New(*site, *email, token)
	if err != nil {
		return err
	}
	var db *pgxpool.Pool
	if address := os.Getenv("GIDORA_DATABASE_URL"); address != "" {
		db, err = pgxpool.New(ctx, address)
		if err != nil {
			return errors.New("check GIDORA_DATABASE_URL")
		}
		defer db.Close()
	}
	return client.Check(ctx, keys, *people, db, out)
}
