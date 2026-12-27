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

	"github.com/occupysaas/gidora/internal/access"
)

func TestIssueVisibilitySQL(t *testing.T) {
	issues := regexp.MustCompile(`(?i)\b(from|join|update|into|using|notifications n,)\s+issues\b`)
	files := func(pattern string) []string {
		t.Helper()
		names, err := filepath.Glob(pattern)
		if err != nil || len(names) == 0 {
			t.Fatalf("%s: %v", pattern, err)
		}
		return names
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	visibleClause := func(src string) string {
		_, suffix, _ := strings.Cut(src, "var visible =")
		clause, _, _ := strings.Cut(suffix, "\n\n")
		return clause
	}
	// These writes, rank calculations and sums operate on the whole project.
	exceptions := map[string][]string{
		"../jira/page.go":      {"INSERT INTO issues ("},      // Server import sets the level on the proposed row before publication.
		"../issues/issues.go":  {"INSERT INTO issues ("},      // checkSecurity checks the proposed row.
		"../issues/history.go": {"INSERT INTO issue_changes"}, // Includes sprint moves and loss of access.
		"../issues/parents.go": { // A hidden parent or child keeps its place in the data.
			"SELECT p.key || '-' || i.number FROM issues i", "UPDATE issues i SET parent_id = NULL", "SELECT min(i.rank), max(i.rank)", "SELECT i.id FROM unnest($1::bigint[])",
		},
		"../issues/archive.go":     {"UPDATE issues i SET archived_at", "SELECT max(rank) FROM issues"},   // Hidden sub-tasks go along with their parent.
		"../issues/rank.go":        {"SELECT id, rank FROM issues", "UPDATE issues i SET rank"},           // Preserve spacing around hidden rows.
		"../issues/versions.go":    {"DELETE FROM issue_versions iv USING issues"},                        // The version goes away for everyone.
		"../boards/sprints.go":     {"INSERT INTO sprint_issues", "UPDATE issues i SET sprint_id = NULL"}, // Archive all issues.
		"../issues/sprints.go":     {"UPDATE issues i SET sprint_id = $3"},                                // Empty the entire sprint.
		"../attachments/limits.go": {"sum(a.size) AS size"},                                               // A project's files fill the server, also on hidden issues.
	}
	for _, name := range files("../*/*.go") {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src := read(name)
		if !issues.MatchString(src) {
			continue
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch e := n.(type) {
			case *ast.CallExpr:
				// It only tells server administrators which deleted projects use something.
				f, ok := e.Fun.(*ast.SelectorExpr)
				return !ok || f.Sel.Name != "InTrash"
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
			if !issues.MatchString(sql) || strings.Contains(sql, "VisibleIssue(") {
				return false
			}
			if name == "../notifications/notifications.go" && strings.Contains(sql, "+visible+") && strings.Contains(visibleClause(src), "access.VisibleIssue(") {
				return false
			}
			// It asks which watchers see an issue. The search around it asks for the viewer.
			if name == "../search/sql.go" && strings.HasPrefix(sql, `"i.id IN (SELECT w.issue_id FROM issue_watchers w`) && strings.Contains(sql, "access.SeesIssue(") {
				return false
			}
			// It only adds a condition to issueSuggestions, which has the check.
			if name == "../search/suggest.go" && strings.HasPrefix(sql, "` AND i.id IN (\n") && regexp.MustCompile(`issueSuggestions = `+"`[^`]*` \\+ access\\.VisibleIssue\\(").MatchString(src) {
				return false
			}
			for _, allowed := range exceptions[name] {
				if strings.Contains(sql, allowed) && strings.Contains(sql, "visible_projects(") {
					return false
				}
			}
			t.Errorf("%s lacks VisibleIssue: %s", start, sql)
			return false
		})
	}

	// Check the last definition of each function, including upgrades.
	function := regexp.MustCompile(`(?is)create\s+(?:or\s+replace\s+)?function\s+(\w+)\s*\([^$]+?\$\$(.*?)\$\$`)
	bodies := map[string]string{}
	for _, name := range files("../store/migrations/*.sql") {
		for _, m := range function.FindAllStringSubmatch(read(name), -1) {
			bodies[m[1]] = m[2]
		}
	}
	compact := func(s string) string { return strings.Join(strings.Fields(s), "") }
	if !strings.Contains(compact(bodies["watcher_ids"]), compact(access.VisibleIssue("i", "w.account_id"))) {
		t.Error("watcher_ids must use the same condition as VisibleIssue")
	}
	for name, sql := range bodies {
		if name != "watcher_ids" && issues.MatchString(sql) && strings.Contains(sql, "visible_projects(") {
			t.Errorf("%s needs an issue visibility check", name)
		}
	}
}
