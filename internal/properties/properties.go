// Package properties stores the JSON values that programs keep next to issues,
// comments, projects, people, boards, sprints and issue types, and answers their
// operations.
package properties

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// Service answers the property operations.
type Service struct {
	DB   *pgxpool.Pool
	Auth *auth.Service
}

// Routes adds the property operations. The GET of one issue property shares its
// route with one comment, and the bulk PUT and DELETE share theirs with the
// assignee and watchers operations of an issue; internal/server/server.go adds
// those three routes.
func (s *Service) Routes(mux *http.ServeMux) {
	const issue = "/rest/api/3/issue/{issueIdOrKey}/properties"
	mux.HandleFunc("GET "+issue, s.Auth.Require(s.issueKeys))
	mux.HandleFunc("PUT "+issue+"/{propertyKey}", s.Auth.Require(s.setIssue))
	mux.HandleFunc("DELETE "+issue+"/{propertyKey}", s.Auth.Require(s.deleteIssue))

	const comment = "/rest/api/3/comment/{commentId}/properties"
	mux.HandleFunc("GET "+comment, s.Auth.Require(s.commentKeys))
	mux.HandleFunc("GET "+comment+"/{propertyKey}", s.Auth.Require(s.getComment))
	mux.HandleFunc("PUT "+comment+"/{propertyKey}", s.Auth.Require(s.setComment))
	mux.HandleFunc("DELETE "+comment+"/{propertyKey}", s.Auth.Require(s.deleteComment))

	const project = "/rest/api/3/project/{projectIdOrKey}/properties"
	mux.HandleFunc("GET "+project, s.Auth.Require(s.projectKeys))
	mux.HandleFunc("GET "+project+"/{propertyKey}", s.Auth.Require(s.getProject))
	mux.HandleFunc("PUT "+project+"/{propertyKey}", s.Auth.Require(s.setProject))
	mux.HandleFunc("DELETE "+project+"/{propertyKey}", s.Auth.Require(s.deleteProject))

	const person = "/rest/api/3/user/properties"
	mux.HandleFunc("GET "+person, s.Auth.Require(s.userKeys))
	mux.HandleFunc("GET "+person+"/{propertyKey}", s.Auth.Require(s.getUser))
	mux.HandleFunc("PUT "+person+"/{propertyKey}", s.Auth.Require(s.setUser))
	mux.HandleFunc("DELETE "+person+"/{propertyKey}", s.Auth.Require(s.deleteUser))

	const kind = "/rest/api/3/issuetype/{issueTypeId}/properties"
	mux.HandleFunc("GET "+kind, s.Auth.Require(s.typeKeys))
	mux.HandleFunc("GET "+kind+"/{propertyKey}", s.Auth.Require(s.getType))
	mux.HandleFunc("PUT "+kind+"/{propertyKey}", s.Auth.Require(s.setType))
	mux.HandleFunc("DELETE "+kind+"/{propertyKey}", s.Auth.Require(s.deleteType))

	const board = "/rest/agile/1.0/board/{boardId}/properties"
	mux.HandleFunc("GET "+board, s.Auth.Require(s.boardKeys))
	mux.HandleFunc("GET "+board+"/{propertyKey}", s.Auth.Require(s.getBoard))
	mux.HandleFunc("PUT "+board+"/{propertyKey}", s.Auth.Require(s.setBoard))
	mux.HandleFunc("DELETE "+board+"/{propertyKey}", s.Auth.Require(s.deleteBoard))

	const sprint = "/rest/agile/1.0/sprint/{sprintId}/properties"
	mux.HandleFunc("GET "+sprint, s.Auth.Require(s.sprintKeys))
	mux.HandleFunc("GET "+sprint+"/{propertyKey}", s.Auth.Require(s.getSprint))
	mux.HandleFunc("PUT "+sprint+"/{propertyKey}", s.Auth.Require(s.setSprint))
	mux.HandleFunc("DELETE "+sprint+"/{propertyKey}", s.Auth.Require(s.deleteSprint))

	mux.HandleFunc("POST /rest/api/3/issue/properties", s.Auth.Require(s.bulkSetList))
	mux.HandleFunc("POST /rest/api/3/issue/properties/multi", s.Auth.Require(s.bulkSetByIssue))
}

// table names the properties of one kind of thing and its column.
type table struct {
	name, column string
}

var (
	issueProps   = table{"issue_properties", "issue_id"}
	commentProps = table{"comment_properties", "comment_id"}
	projectProps = table{"project_properties", "project_id"}
	boardProps   = table{"board_properties", "board_id"}
	sprintProps  = table{"sprint_properties", "sprint_id"}
	userProps    = table{"user_properties", "account_id"}
	typeProps    = table{"issue_type_properties", "type_id"}
)

const (
	maxKey   = 255
	maxValue = 32768
	maxKeys  = 100
)

var (
	missingProperty = httpapi.Fail(http.StatusNotFound, "The property was not found.")
	tooMany         = httpapi.Invalid(map[string]string{"propertyKey": "A thing can have at most 100 properties."})
)

// largest is the largest exponent of a number. The database writes numbers out in
// full, so a short 1e100000 would become a long answer.
const largest = 400

// longNumber says whether value has a number with a larger exponent.
func longNumber(value []byte) bool {
	words := json.NewDecoder(bytes.NewReader(value))
	words.UseNumber()
	for {
		word, err := words.Token()
		if err != nil {
			return false
		}
		if number, ok := word.(json.Number); ok {
			if at := strings.IndexAny(string(number), "eE"); at >= 0 {
				if n, err := strconv.Atoi(string(number)[at+1:]); err != nil || n > largest || n < -largest {
					return true
				}
			}
		}
	}
}

// stored turns the refusal of a value that is JSON for us but not for the
// database, such as half of a surrogate pair, into an answer.
func stored(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && (pg.Code == "22P02" || pg.Code == "22003") {
		return httpapi.Invalid(map[string]string{"value": "The value has text or numbers that can't be stored."})
	}
	return err
}

// querier is a database pool or a transaction.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// checkKey says what is wrong with key, or "".
func checkKey(key string) string {
	if n := utf8.RuneCountInString(key); n == 0 || n > maxKey {
		return "Use 1 to 255 characters for the property key."
	}
	for _, r := range key {
		if unicode.IsControl(r) {
			return "A property key can't have control characters."
		}
	}
	return ""
}

// compactValue returns value as compact JSON, or says what is wrong with it.
func compactValue(raw json.RawMessage) (json.RawMessage, string) {
	if len(raw) == 0 {
		return nil, "Send a value."
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return nil, "Send a valid JSON value."
	}
	out := buf.Bytes()
	if string(out) == "null" {
		return nil, "A property value can't be null."
	}
	if len(out) > maxValue {
		return nil, "A property value can have at most 32768 bytes."
	}
	if longNumber(out) {
		return nil, "A number can have an exponent of at most 400."
	}
	return out, ""
}

// pathKey returns the key in the request path, or a 400.
func pathKey(r *http.Request) (string, error) {
	key := r.PathValue("propertyKey")
	if problem := checkKey(key); problem != "" {
		return "", httpapi.Invalid(map[string]string{"propertyKey": problem})
	}
	return key, nil
}

// readValue reads the JSON value of a request body.
func readValue(w http.ResponseWriter, r *http.Request) (json.RawMessage, error) {
	raw, err := httpapi.Read[json.RawMessage](w, r)
	if err != nil {
		return nil, err
	}
	value, problem := compactValue(raw)
	if problem != "" {
		return nil, httpapi.Invalid(map[string]string{"value": problem})
	}
	return value, nil
}

// listKeys returns the keys of the thing, sorted.
func listKeys(ctx context.Context, db querier, t table, id any) ([]string, error) {
	rows, err := db.Query(ctx, "SELECT key FROM "+t.name+" WHERE "+t.column+" = $1 ORDER BY key", id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// readProperty returns the value under key, or false if there is none.
func readProperty(ctx context.Context, db querier, t table, id any, key string) (json.RawMessage, bool, error) {
	var value json.RawMessage
	err := db.QueryRow(ctx, "SELECT value FROM "+t.name+" WHERE "+t.column+" = $1 AND key = $2", id, key).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	return value, err == nil, err
}

// setProperty stores value under key for the thing, after checking the count
// limit. The caller holds the lock of the thing.
func setProperty(ctx context.Context, tx pgx.Tx, t table, id any, key string, value json.RawMessage, by string) (created bool, err error) {
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+t.name+" WHERE "+t.column+" = $1", id).Scan(&count); err != nil {
		return false, err
	}
	var has bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM "+t.name+" WHERE "+t.column+" = $1 AND key = $2)", id, key).Scan(&has); err != nil {
		return false, err
	}
	if !has && count >= maxKeys {
		return false, tooMany
	}
	_, err = tx.Exec(ctx, "INSERT INTO "+t.name+" ("+t.column+", key, value, set_by, set_at)\n"+
		"VALUES ($1, $2, $3::jsonb, $4, clock_timestamp())\n"+
		"ON CONFLICT ("+t.column+", key) DO UPDATE SET value = EXCLUDED.value, set_by = EXCLUDED.set_by, set_at = EXCLUDED.set_at",
		id, key, string(value), by)
	return !has, stored(err)
}

// deleteProperty removes the property under key, or returns false if there was none.
func deleteProperty(ctx context.Context, tx pgx.Tx, t table, id any, key string) (bool, error) {
	tag, err := tx.Exec(ctx, "DELETE FROM "+t.name+" WHERE "+t.column+" = $1 AND key = $2", id, key)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// replyKeys answers with the keys of the thing. self builds the link of each key.
func (s *Service) replyKeys(w http.ResponseWriter, r *http.Request, t table, id any, self func(key string) string) error {
	keys, err := listKeys(r.Context(), s.DB, t, id)
	if err != nil {
		return err
	}
	out := api.PropertyKeys{Keys: &[]api.PropertyKey{}}
	for _, key := range keys {
		k, link := key, self(key)
		*out.Keys = append(*out.Keys, api.PropertyKey{Key: &k, Self: &link})
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// replyProperty answers with the property under key.
func (s *Service) replyProperty(w http.ResponseWriter, r *http.Request, t table, id any, key string) error {
	value, found, err := readProperty(r.Context(), s.DB, t, id, key)
	if err != nil {
		return err
	}
	if !found {
		return missingProperty
	}
	httpapi.JSON(w, http.StatusOK, api.EntityProperty{Key: &key, Value: value})
	return nil
}

// replySet answers a property that was set: 201 when it is new, 200 when it
// replaced one.
func replySet(w http.ResponseWriter, key string, value json.RawMessage, created bool) {
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpapi.JSON(w, status, api.EntityProperty{Key: &key, Value: value})
}

// replyTask answers a bulk operation with a finished task, as deleting a field does.
func (s *Service) replyTask(w http.ResponseWriter, r *http.Request, id string) error {
	now := time.Now().UnixMilli()
	httpapi.JSON(w, http.StatusSeeOther, api.TaskProgressBeanObject{
		Id: id, Self: s.Auth.Origin(r) + r.URL.Path, Status: "COMPLETE",
		Submitted: now, LastUpdate: now, Finished: &now, Progress: 100,
	})
	return nil
}
