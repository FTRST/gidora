// Command large measures how fast Gidora answers with a large project. It isn't
// part of the program that people install.
//
//	go run ./scripts/large fill [-issues 100000]
//	go run ./scripts/large measure [-times 7] [-limits]
//	go run ./scripts/large reports [-times 7]
//
// fill puts made-up content into the empty database at GIDORA_DATABASE_URL.
// measure then asks the server at GIDORA_URL, which must use that database, and
// changes some of the content. It fails only if an answer is wrong, because times
// depend on the computer: compare them with others from the same one. With
// -limits it also fails if an answer takes more than twice as long as it should.
// reports prints how long reports about the past take, with the same database.
package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/store"
)

//go:embed seed.sql
var seed string

// Only databases with made-up content have it.
const password = "only for measuring"

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "large:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("use fill, measure or reports")
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	total := flags.Int("issues", 100_000, "issues in the large project, for fill")
	times := flags.Int("times", 7, "requests of each kind, for measure")
	limits := flags.Bool("limits", false, "fail if answers take much too long, for measure")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	switch args[0] {
	case "fill":
		if *total < 1000 {
			return errors.New("use at least 1000 issues")
		}
		return fill(ctx, *total)
	case "measure":
		if *times < 1 {
			return errors.New("use at least 1 request of each kind")
		}
		return measure(ctx, strings.TrimSuffix(os.Getenv("GIDORA_URL"), "/"), *times, *limits)
	case "reports":
		if *times < 1 {
			return errors.New("use at least 1 report of each kind")
		}
		return measureReports(ctx, *times)
	}
	return errors.New("use fill, measure or reports")
}

func fill(ctx context.Context, total int) error {
	start := time.Now()
	db, err := store.Open(ctx, os.Getenv("GIDORA_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	var used bool
	if err := db.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM users)").Scan(&used); err != nil {
		return err
	}
	if used {
		return errors.New("this database already has accounts")
	}
	for _, p := range people {
		if _, err := auth.AddUser(ctx, db, auth.User{Email: p.email, DisplayName: p.name, Administrator: p.admin}, password); err != nil {
			return err
		}
	}
	// Several statements run as one transaction, so it's all or nothing.
	if _, err := db.Exec(ctx, strings.ReplaceAll(seed, ":total", strconv.Itoa(total))); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, "VACUUM ANALYZE"); err != nil {
		return err
	}
	var size string
	if err := db.QueryRow(ctx, "SELECT pg_size_pretty(pg_database_size(current_database()))").Scan(&size); err != nil {
		return err
	}
	fmt.Printf("Filled the database with %d issues in the large project in %.0f s. It has %s.\n", total, time.Since(start).Seconds(), size)
	return nil
}
