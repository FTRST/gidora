package auth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/audit"
)

// SCIM 2.0 (RFC 7643 and RFC 7644): a sign-in provider creates, changes and
// deactivates accounts and says who is in its groups.

const (
	scimPath     = "/rest/gidora/1/scim/v2"
	scimSchemas  = "urn:ietf:params:scim:schemas:core:2.0:"
	scimMessages = "urn:ietf:params:scim:api:messages:2.0:"

	maxScimText      = 255
	maxScimUserBody  = 128 << 10
	maxScimGroupBody = 4 << 20
	maxScimUsers     = 200 // in one answer
	maxScimGroups    = 20  // they come with their members
)

// scimError is an answer other than success. problem is what an administrator
// sees about it on the settings page, if anything.
type scimError struct {
	status                int
	kind, detail, problem string
}

func (e *scimError) Error() string { return e.detail }

func invalidSCIM(kind, detail string) *scimError {
	return &scimError{http.StatusBadRequest, kind, detail, "request"}
}

var (
	errScimToken   = &scimError{status: http.StatusUnauthorized, detail: "Send an access token that works."}
	errScimMissing = &scimError{status: http.StatusNotFound, detail: "The resource was not found."}
	// The same answer whoever has it, because one provider must not learn about
	// the accounts of another.
	errScimTaken    = &scimError{http.StatusConflict, "uniqueness", "The address, name or ID is already in use.", ""}
	errScimAddress  = &scimError{http.StatusConflict, "uniqueness", "The address, name or ID is already in use.", "address"}
	errScimDomain   = &scimError{http.StatusForbidden, "", "This provider may not use addresses in this domain.", "domain"}
	errScimLast     = &scimError{http.StatusBadRequest, "mutability", "This would lock out the last administrator who can sign in.", "administrator"}
	errScimReadOnly = invalidSCIM("mutability", "The attribute is required or can't be changed.")
	errScimValue    = invalidSCIM("invalidValue", "A value is missing, too long or of the wrong type.")
	errScimPath     = invalidSCIM("invalidPath", "The path is not valid.")
	errScimFilter   = invalidSCIM("invalidFilter", "Filters can compare id, userName, externalId, displayName, emails and members with eq, joined with and.")
)

// scimCaller is a provider that sent a token that works.
type scimCaller struct {
	*openID
	provider string
	hash     []byte
	base     string
}

func (o *openID) scimRoutes(mux *http.ServeMux) {
	inner := http.NewServeMux()
	add := func(method, path string, h func(http.ResponseWriter, *http.Request, *scimCaller) error) {
		inner.HandleFunc(method+" "+scimPath+path, o.scim(h))
	}
	add("GET", "/ServiceProviderConfig", scimConfig)
	add("GET", "/ResourceTypes", scimDescriptions(resourceTypes))
	add("GET", "/ResourceTypes/{id}", scimDescriptions(resourceTypes))
	add("GET", "/Schemas", scimDescriptions(schemas))
	add("GET", "/Schemas/{id}", scimDescriptions(schemas))
	add("GET", "/Users", listScimUsers)
	add("POST", "/Users", createScimUser)
	add("GET", "/Users/{id}", getScimUser)
	add("PUT", "/Users/{id}", changeScimUser)
	add("PATCH", "/Users/{id}", changeScimUser)
	add("DELETE", "/Users/{id}", deleteScimUser)
	add("GET", "/Groups", listScimGroups)
	add("POST", "/Groups", createScimGroup)
	add("GET", "/Groups/{id}", getScimGroup)
	add("PUT", "/Groups/{id}", changeScimGroup)
	add("PATCH", "/Groups/{id}", changeScimGroup)
	add("DELETE", "/Groups/{id}", deleteScimGroup)
	inner.HandleFunc("/", o.scim(func(_ http.ResponseWriter, r *http.Request, _ *scimCaller) error {
		path := strings.TrimPrefix(r.URL.Path, scimPath)
		switch name := strings.Split(strings.Trim(path, "/"), "/")[0]; {
		case name == "Me" || name == "Bulk" || strings.HasSuffix(path, "/.search"):
			return &scimError{status: http.StatusNotImplemented, detail: "Gidora doesn't support this."}
		case slices.Contains([]string{"Users", "Groups", "ServiceProviderConfig", "ResourceTypes", "Schemas"}, name):
			return &scimError{status: http.StatusMethodNotAllowed, detail: "This method is not allowed here."}
		}
		return errScimMissing
	}))
	mux.Handle(scimPath+"/", inner)
}

// scim passes the provider that sent the request to h. Only its token opens
// these addresses.
func (o *openID) scim(h func(http.ResponseWriter, *http.Request, *scimCaller) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := o.scimCaller(r)
		if err == errScimToken {
			err = o.accounts.wrongSecret(w, r, err)
		}
		if err == nil {
			err = h(w, r, c)
		}
		if err == nil {
			return
		}
		known := scimFailure(err)
		if known.status == http.StatusInternalServerError && r.Context().Err() == nil {
			slog.Error("SCIM request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		}
		if known.status == http.StatusUnauthorized {
			w.Header().Set("WWW-Authenticate", "Bearer")
		}
		if c != nil && known.problem != "" && r.Context().Err() == nil {
			if _, err := o.accounts.DB.Exec(r.Context(), "UPDATE scim_access SET problem = $2, problem_at = now() WHERE provider = $1", c.provider, known.problem); err != nil {
				slog.Error("SCIM problem was not saved", "error", err)
			}
		}
		answer := map[string]any{"schemas": []string{scimMessages + "Error"}, "status": strconv.Itoa(known.status), "detail": known.detail}
		if known.kind != "" {
			answer["scimType"] = known.kind
		}
		scimJSON(w, known.status, answer)
	}
}

func scimFailure(err error) *scimError {
	var known *scimError
	if errors.As(err, &known) {
		return known
	}
	if errors.Is(err, errTooMany) {
		return &scimError{status: errTooMany.Status, detail: errTooMany.Message}
	}
	if errors.Is(err, errLastAdministrator) {
		return errScimLast
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch {
		case pg.ConstraintName == "users_email":
			return errScimAddress
		case strings.HasPrefix(pg.ConstraintName, "scim_") && pg.Code == "23505":
			return errScimTaken
		case pg.Code == "22021" || pg.Code == "22P05": // a character that can't be stored
			return errScimValue
		}
	}
	return &scimError{status: http.StatusInternalServerError, detail: "Something went wrong on the server.", problem: "server"}
}

func (o *openID) scimCaller(r *http.Request) (*scimCaller, error) {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || token == "" {
		return nil, errScimToken
	}
	ctx, hash := r.Context(), hashSecret(strings.TrimSpace(token))
	rows, err := o.accounts.DB.Query(ctx, "SELECT provider, token_hash, CASE WHEN old_until > now() THEN old_hash END FROM scim_access")
	if err != nil {
		return nil, err
	}
	var id, found string
	var now, old []byte
	if _, err := pgx.ForEachRow(rows, []any{&id, &now, &old}, func() error {
		if subtle.ConstantTimeCompare(hash, now)|subtle.ConstantTimeCompare(hash, old) == 1 {
			found = id
		}
		return nil
	}); err != nil {
		return nil, err
	}
	// The token of a provider that isn't set up any more doesn't work either.
	if found == "" || o.provider(found) == nil {
		return nil, errScimToken
	}
	// Once a minute is exact enough, as for API tokens.
	if _, err := o.accounts.DB.Exec(ctx, `UPDATE scim_access SET called_at = now()
		WHERE provider = $1 AND (called_at IS NULL OR called_at < now() - interval '1 minute')`, found); err != nil {
		return nil, err
	}
	return &scimCaller{openID: o, provider: found, hash: hash, base: o.accounts.Origin(r) + scimPath}, nil
}

// write runs a change after all other changes to accounts, if the token still
// works then. change can run again after a deadlock.
func (c *scimCaller) write(ctx context.Context, change func(pgx.Tx) error) error {
	return c.accounts.begin(ctx, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, "", "provider"); err != nil {
			return err
		}
		if err := lockAdministration(ctx, tx); err != nil {
			return err
		}
		var works bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM scim_access WHERE provider = $1
			AND (token_hash = $2 OR old_hash = $2 AND old_until > clock_timestamp()))`, c.provider, c.hash).Scan(&works); err != nil {
			return err
		}
		if !works {
			return errScimToken
		}
		return change(tx)
	})
}

func scimJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/scim+json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func readSCIM(w http.ResponseWriter, r *http.Request, limit int64, body any) error {
	if sent := r.Header.Get("Content-Type"); sent != "" {
		kind, _, err := mime.ParseMediaType(sent)
		if err != nil || kind != "application/scim+json" && kind != "application/json" {
			return &scimError{status: http.StatusUnsupportedMediaType, detail: "Send application/scim+json.", problem: "request"}
		}
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	err := decoder.Decode(body)
	if err == nil {
		if _, err = decoder.Token(); err == io.EOF {
			return nil
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return &scimError{status: http.StatusRequestEntityTooLarge, detail: "The request body is too large.", problem: "request"}
	}
	return invalidSCIM("invalidSyntax", "The request body is not valid JSON for this operation.")
}

// scimOperation is one change of a PATCH. An empty path means that value has
// the attributes.
type scimOperation struct {
	Op    string          `json:"op"`
	Path  string          `json:"path"`
	Value json.RawMessage `json:"value"`
}

// scimChanges reads the body of a POST, PUT or PATCH. The first two are one
// operation on a resource without any attributes.
func scimChanges(w http.ResponseWriter, r *http.Request, limit int64) ([]scimOperation, error) {
	if r.Method != http.MethodPatch {
		var all json.RawMessage
		if err := readSCIM(w, r, limit, &all); err != nil {
			return nil, err
		}
		return []scimOperation{{Op: "replace", Value: all}}, nil
	}
	var patch struct{ Operations []scimOperation }
	if err := readSCIM(w, r, limit, &patch); err != nil {
		return nil, err
	}
	if len(patch.Operations) == 0 {
		return nil, invalidSCIM("invalidSyntax", "Send Operations.")
	}
	return patch.Operations, nil
}

// scimTarget is what a path names: attr[filter].sub, in lower case but for the filter.
type scimTarget struct{ attr, filter, sub string }

var scimPathForm = regexp.MustCompile(`^([A-Za-z$][\w$-]*)(?:\[([^\]]+)\])?(?:\.([A-Za-z$][\w$-]*))?$`)

func readTarget(path, resource string) (scimTarget, error) {
	path = strings.TrimSpace(path)
	if core := scimSchemas + resource + ":"; len(path) > len(core) && strings.EqualFold(path[:len(core)], core) {
		path = path[len(core):]
	} else if len(path) > 4 && strings.EqualFold(path[:4], "urn:") {
		return scimTarget{attr: "urn"}, nil // an extension, which Gidora doesn't have
	}
	m := scimPathForm.FindStringSubmatch(path)
	if m == nil {
		return scimTarget{}, errScimPath
	}
	return scimTarget{strings.ToLower(m[1]), m[2], strings.ToLower(m[3])}, nil
}

// applySCIM runs the operations on a resource in memory. set changes one attribute;
// for remove, its value is nil unless one was sent.
func applySCIM(resource string, operations []scimOperation, set func(op string, t scimTarget, value json.RawMessage) error) error {
	readOnly := func(t scimTarget) bool {
		return slices.Contains([]string{"id", "schemas", "meta"}, t.attr) || resource == "User" && t.attr == "groups"
	}
	for _, o := range operations {
		op := strings.ToLower(o.Op)
		if op != "add" && op != "replace" && op != "remove" {
			return invalidSCIM("invalidSyntax", "op must be add, replace or remove.")
		}
		if string(o.Value) == "null" {
			o.Value = nil
		}
		if o.Path != "" {
			t, err := readTarget(o.Path, resource)
			if err != nil {
				return err
			}
			if readOnly(t) {
				return errScimReadOnly
			}
			if err := set(op, t, o.Value); err != nil {
				return err
			}
			continue
		}
		if op == "remove" {
			return invalidSCIM("noTarget", "Send the path of what to remove.")
		}
		var all map[string]json.RawMessage
		if json.Unmarshal(o.Value, &all) != nil || all == nil {
			return errScimValue
		}
		names := make([]string, 0, len(all))
		for name := range all {
			names = append(names, name)
		}
		slices.Sort(names) // the same result every time
		for _, name := range names {
			t, err := readTarget(name, resource)
			if err != nil {
				return err
			}
			value := all[name]
			if string(value) == "null" {
				value = nil
			}
			// Clients may send back what they got, and it's ignored.
			if readOnly(t) {
				continue
			}
			if err := set(op, t, value); err != nil {
				return err
			}
		}
	}
	return nil
}

// scimText reads a text. Without a value it is empty.
func scimText(value json.RawMessage) (string, error) {
	if value == nil {
		return "", nil
	}
	var text *string
	if json.Unmarshal(value, &text) != nil || text == nil {
		return "", errScimValue
	}
	out := strings.TrimSpace(*text)
	if utf8.RuneCountInString(out) > maxScimText || strings.ContainsRune(out, 0) {
		return "", errScimValue
	}
	return out, nil
}

// looseBool also reads "True", which some providers send.
type looseBool bool

func (b *looseBool) UnmarshalJSON(data []byte) error {
	switch strings.ToLower(strings.Trim(string(data), `"`)) {
	case "true":
		*b = true
	case "false":
		*b = false
	case "null":
	default:
		return errScimValue
	}
	return nil
}

// oneOrMore reads a list, or a single entry of one.
func oneOrMore[T any](value json.RawMessage) ([]T, error) {
	if value == nil {
		return nil, nil
	}
	if value[0] == '[' {
		var all []*T
		if json.Unmarshal(value, &all) != nil || slices.Contains(all, nil) {
			return nil, errScimValue
		}
		out := make([]T, len(all))
		for i, v := range all {
			out[i] = *v
		}
		return out, nil
	}
	var one T
	if json.Unmarshal(value, &one) != nil {
		return nil, errScimValue
	}
	return []T{one}, nil
}

var scimClause = regexp.MustCompile(`(?i)^\s*((?:urn:[^\s"\[\]]+:)?[a-z][a-z.]*(?:\[[^\]]*\](?:\.value)?)?)\s+eq\s+("(?:[^"\\]|\\.)*")\s*(?:and\s+(.+))?$`)

// scimFilter turns a filter into conditions. columns has a condition for each
// attribute that can be compared, with ? for the value.
func scimFilter(filter, resource string, columns map[string]string, args []any) (string, []any, error) {
	where := ""
	for filter != "" {
		m := scimClause.FindStringSubmatch(filter)
		if m == nil {
			return "", nil, errScimFilter
		}
		t, err := readTarget(m[1], resource)
		if err != nil {
			return "", nil, errScimFilter
		}
		condition, ok := columns[t.attr]
		if !ok || t.sub != "" && (t.sub != "value" || t.attr != "emails" && t.attr != "members") || t.filter != "" && t.attr != "emails" {
			return "", nil, errScimFilter
		}
		var value string
		if json.Unmarshal([]byte(m[2]), &value) != nil {
			return "", nil, errScimFilter
		}
		args = append(args, value)
		where += " AND " + strings.ReplaceAll(condition, "?", fmt.Sprintf("$%d", len(args)))
		filter = m[3]
	}
	return where, args, nil
}

// scimPage reads startIndex, which begins at 1, and count.
func scimPage(q url.Values, limit int) (start, count int, err error) {
	number := func(name string, fallback int) int {
		if !q.Has(name) {
			return fallback
		}
		n, parseErr := strconv.ParseInt(q.Get(name), 10, 32)
		if parseErr != nil {
			err = errScimValue
		}
		return int(n)
	}
	start, count = max(number("startIndex", 1), 1), min(max(number("count", limit), 0), limit)
	return start, count, err
}

func scimList(w http.ResponseWriter, r *http.Request, start, total int, found []map[string]any) {
	for i, resource := range found {
		found[i] = chosenAttributes(r, resource)
	}
	scimJSON(w, http.StatusOK, map[string]any{
		"schemas": []string{scimMessages + "ListResponse"}, "totalResults": total,
		"startIndex": start, "itemsPerPage": len(found), "Resources": append([]map[string]any{}, found...),
	})
}

// chosenAttributes leaves out what the parameters attributes and
// excludedAttributes say. id and schemas always stay.
func chosenAttributes(r *http.Request, resource map[string]any) map[string]any {
	q := r.URL.Query()
	names := func(parameter string) []string {
		return strings.FieldsFunc(strings.ToLower(strings.Join(q[parameter], ",")), func(r rune) bool { return r == ',' || r == ' ' })
	}
	only, without := names("attributes"), names("excludedAttributes")
	for i, name := range only {
		only[i], _, _ = strings.Cut(withoutSchema(name), ".")
	}
	for i, name := range without {
		without[i] = withoutSchema(name)
	}
	for name := range resource {
		lower := strings.ToLower(name)
		if lower != "id" && lower != "schemas" && (len(only) > 0 && !slices.Contains(only, lower) || slices.Contains(without, lower)) {
			delete(resource, name)
		}
	}
	return resource
}

// withoutSchema leaves the attribute's name in urn:…:User:userName.
func withoutSchema(name string) string {
	if strings.HasPrefix(name, "urn:") {
		return name[strings.LastIndexByte(name, ':')+1:]
	}
	return name
}

func (c *scimCaller) meta(kind, id string, created, updated time.Time) map[string]any {
	return map[string]any{
		"resourceType": kind, "location": c.base + "/" + kind + "s/" + id,
		"created": created.UTC().Format(time.RFC3339Nano), "lastModified": updated.UTC().Format(time.RFC3339Nano),
	}
}
