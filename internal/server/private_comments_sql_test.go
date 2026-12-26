package server

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every statement that reads comments must leave out those the viewer can't
// see, and so must every statement that reads the messages about them.
func TestCommentVisibilitySQL(t *testing.T) {
	t.Parallel()
	comments := regexp.MustCompile(`(?i)(\b(from|join|update|into|using|only)|,)\s+comments\b`)
	messages := regexp.MustCompile(`(?i)\b(from|join|update|using)\s+notifications\b`)
	exceptions := map[string][]string{
		"../issues/comments.go": {"INSERT INTO comments ("},
		"../jira/content.go":    {"INSERT INTO comments("}, // Before anyone can see the project.
		"../notifications/email.go": {
			"UPDATE notifications SET email_at = NULL WHERE email_at < now()", // Too late to send.
			"FOR NO KEY UPDATE OF u SKIP LOCKED",                              // Whose turn it is.
			"SELECT min(created_at)",                                          // When to send.
			"UPDATE notifications SET email_at = $3,",                         // Send later.
			"SET email_at = NULL, email_attempts = email_attempts + 1",        // message checks what this takes,
			"SET email_at = $3::timestamptz + least(",                         // and again when this tries later.
		},
		"../notifications/when.go":          {"SET email_at = least(email_at, now()"}, // Decide again when to send.
		"../notifications/notifications.go": {"WHERE n.created_at < `+cutoff"},        // Expired ones.
	}
	names, err := filepath.Glob("../*/*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		src := string(data)
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch e := n.(type) {
			case *ast.BinaryExpr:
				if e.Op != token.ADD {
					return true
				}
			case *ast.BasicLit:
				if e.Kind != token.STRING {
					return false
				}
			default:
				return true
			}
			start := set.Position(n.Pos())
			sql := src[start.Offset:set.Position(n.End()).Offset]
			if !comments.MatchString(sql) && !messages.MatchString(sql) {
				return false
			}
			checked++
			if strings.Contains(sql, "VisibleComment(") || messages.MatchString(sql) && regexp.MustCompile(`\+\s*visible\b`).MatchString(sql) {
				return false
			}
			for _, allowed := range exceptions[name] {
				if strings.Contains(sql, allowed) {
					return false
				}
			}
			t.Errorf("%s lacks VisibleComment: %s", start, sql)
			return false
		})
		if name == "../notifications/notifications.go" {
			_, rest, _ := strings.Cut(src, "var visible =")
			clause, _, _ := strings.Cut(rest, "\n\n")
			if !strings.Contains(clause, "access.VisibleComment(") {
				t.Error("the list and the count of messages must check the comment")
			}
		}
	}
	if checked < 10 {
		t.Errorf("found only %d statements", checked)
	}

	// Functions and views in the database have no viewer to check.
	files, err := filepath.Glob("../store/migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations: %v", err)
	}
	body := regexp.MustCompile(`(?is)create\s+(?:or\s+replace\s+)?(?:function\s.*?\$\$(.*?)\$\$|view\s(.*?);)`)
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range body.FindAllStringSubmatch(string(data), -1) {
			if comments.MatchString(m[1] + m[2]) {
				t.Errorf("%s reads comments in a function or view: %s", name, m[0])
			}
		}
	}
}
