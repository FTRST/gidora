package devinfo

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/httpapi"
)

type object = map[string]any

type identity struct {
	kind, repository, entity, environment string
	run                                   int64
}
type item struct {
	identity
	version int64
	updated time.Time
	data    object
	keys    []string
}
type submission struct {
	items  []item
	tags   []string
	answer object
}

func hashProperties(properties map[string]string) ([]string, error) {
	if len(properties) > 5 {
		return nil, invalid
	}
	tags := []string{}
	for key, v := range properties {
		if key == "" || strings.HasPrefix(key, "_") || strings.Contains(key, ":") || !valid(key, 255) || !valid(v, 255) {
			return nil, invalid
		}
		digest := sha256.Sum256([]byte(key + "\x00" + v))
		tags = append(tags, hex.EncodeToString(digest[:]))
	}
	return tags, nil
}

func valid(v string, n int) bool {
	return utf8.ValidString(v) && !strings.ContainsRune(v, 0) && utf8.RuneCountInString(v) <= n
}
func text(v any) string   { s, _ := v.(string); return s }
func fields(v any) object { m, _ := v.(object); return m }
func list(v any) []any    { a, _ := v.([]any); return a }
func number(v any) int64 {
	value, _ := v.(json.Number)
	n, err := value.Int64()
	if err != nil {
		return -1
	}
	return n
}

func link(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(raw, "\\ \t\r\n") && valid(raw, 2000)
}

// Preserve integer sequences exactly, even past JavaScript's safe integer limit.
func decode(data []byte) (object, error) {
	var value object
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	err := d.Decode(&value)
	return value, err
}

func read(w http.ResponseWriter, r *http.Request, kind string) (submission, error) {
	var batch submission
	raw, err := httpapi.Read[json.RawMessage](w, r)
	if err != nil {
		return batch, err
	}
	body, err := decode(raw)
	if err != nil || !utf8.Valid(raw) || !clean(body, 0) {
		return batch, invalid
	}
	props := map[string]string{}
	if p, ok := body["properties"]; ok {
		if fields(p) == nil {
			return batch, invalid
		}
		for k, v := range fields(p) {
			s, ok := v.(string)
			if !ok {
				return batch, invalid
			}
			props[k] = s
		}
	}
	batch.tags, err = hashProperties(props)
	if err != nil {
		return batch, err
	}
	batch.answer = object{"unknownIssueKeys": []string{}, "unknownAssociations": []any{}}
	if kind == "devinfo" {
		err = batch.repositories(body)
	} else {
		err = batch.runs(kind, list(body[kind]))
	}
	seen := map[identity]bool{}
	total := 0
	for _, i := range batch.items {
		total += len(i.keys)
		raw, marshalErr := json.Marshal(i.data)
		if marshalErr != nil || len(raw) > 64<<10 || seen[i.identity] || total > 5000 {
			return batch, invalid
		}
		seen[i.identity] = true
	}
	return batch, err
}

func clean(value any, depth int) bool {
	if depth > 12 {
		return false
	}
	switch v := value.(type) {
	case string:
		return valid(v, 2048)
	case []any:
		for _, child := range v {
			if !clean(child, depth+1) {
				return false
			}
		}
	case object:
		for k, child := range v {
			if !valid(k, 255) || !clean(child, depth+1) {
				return false
			}
		}
	}
	return true
}

// Keep only fields in the contract. In particular an author may have a private
// email address, and an avatar would contact a server outside Gidora.
func sanitize(v any, key string) bool {
	switch value := v.(type) {
	case object:
		delete(value, "email")
		delete(value, "avatar")
		if key == "author" || key == "reviewers" {
			for _, field := range []string{"name", "username"} {
				if strings.Contains(text(value[field]), "@") {
					delete(value, field)
				}
			}
		}
		for k, child := range value {
			if k == "name" && key == "branches" {
				k = "branchName"
			}
			if !sanitize(child, k) {
				return false
			}
		}
	case []any:
		if len(value) > 500 {
			return false
		}
		for _, child := range value {
			if !sanitize(child, key) {
				return false
			}
		}
	case string:
		if strings.HasSuffix(strings.ToLower(key), "url") || strings.HasSuffix(strings.ToLower(key), "uri") {
			return link(value)
		}
		limit := 255
		switch key {
		case "message", "title", "path", "forkOf", "avatarDescription", "id":
			limit = 1024
		case "values", "issueKeys":
			limit = 511
		case "description":
			limit = 1024
		case "branchName":
			limit = 512
		case "accountId":
			limit = 128
		}
		return valid(value, limit)
	}
	return true
}

var issueKey = regexp.MustCompile(`^\w{1,255}-[0-9]{1,255}$`)
var issueID = regexp.MustCompile(`^[0-9]{1,255}$`)
var entityID = regexp.MustCompile(`^[a-zA-Z0-9_.~-]+$`)

func associations(m object, kind string) ([]string, bool) {
	keys := []string{}
	legacy := list(m["issueKeys"])
	runs := kind == "builds" || kind == "deployments"
	if _, ok := m["issueKeys"]; ok && (len(legacy) == 0 || runs && len(legacy) > 100) {
		return nil, false
	}
	for _, key := range legacy {
		if !issueKey.MatchString(text(key)) {
			return nil, false
		}
		keys = append(keys, text(key))
	}
	total := len(keys)
	groups := list(m["associations"])
	if _, present := m["associations"]; kind == "deployments" && present && (len(groups) == 0 || len(groups) > 3) {
		return nil, false
	}
	for _, a := range groups {
		group := fields(a)
		t := text(group["associationType"])
		values := list(group["values"])
		if len(values) == 0 {
			return nil, false
		}
		total += len(values)
		for _, v := range values {
			switch t {
			case "issueKeys", "issueIdOrKeys":
				if !issueKey.MatchString(text(v)) && !(t == "issueIdOrKeys" && issueID.MatchString(text(v))) {
					return nil, false
				}
				keys = append(keys, text(v))
			case "serviceIdOrKeys":
				if kind != "deployments" || text(v) == "" || !valid(text(v), 255) {
					return nil, false
				}
			case "commit", "repository":
				if kind != "deployments" || text(fields(v)["repositoryId"]) == "" || t == "commit" && text(fields(v)["commitHash"]) == "" {
					return nil, false
				}
			default:
				return nil, false
			}
		}
	}
	return keys, total <= 500
}

// The generated types drop unrecognised fields. Validate each run separately
// so a malformed run does not discard the others in the same request.
func contract(body object, typed any) (object, error) {
	raw, err := json.Marshal(body)
	if err != nil || json.Unmarshal(raw, typed) != nil {
		return nil, invalid
	}
	raw, err = json.Marshal(typed)
	if err != nil {
		return nil, invalid
	}
	return decode(raw)
}

func (b *submission) repositories(body object) error {
	repos := list(body["repositories"])
	if op, ok := body["operationType"]; ok && text(op) != "NORMAL" && text(op) != "BACKFILL" {
		return invalid
	}
	if len(repos) == 0 || len(repos) > 100 {
		return invalid
	}
	normalized, err := contract(body, &api.StoreDevelopmentInformationJSONBody{})
	if err != nil || len(list(normalized["repositories"])) != len(repos) {
		return invalid
	}
	accepted := map[string]map[string][]string{}
	for index, value := range list(normalized["repositories"]) {
		repo := fields(value)
		original := fields(repos[index])
		id := text(repo["id"])
		if id != text(original["id"]) || !identifier(id) || !link(text(repo["url"])) || text(repo["name"]) == "" || number(original["updateSequenceId"]) < 0 {
			return invalid
		}
		accepted[id] = map[string][]string{}
		for _, kind := range []string{"commits", "branches", "pullRequests"} {
			children := list(repo[kind])
			if len(children) > 400 || len(children) != len(list(original[kind])) {
				return invalid
			}
			for j, value := range children {
				m := fields(value)
				source := fields(list(original[kind])[j])
				entry := item{identity: identity{kind: kind, repository: id, entity: text(m["id"])}, version: number(source["updateSequenceId"]), data: m}
				if !entry.prepare(source) {
					return invalid
				}
				accepted[id][kind] = append(accepted[id][kind], entry.entity)
				b.items = append(b.items, entry)
			}
			delete(repo, kind)
		}
		if !sanitize(repo, "") {
			return invalid
		}
		b.items = append(b.items, item{identity: identity{kind: "repositories", repository: id}, version: number(original["updateSequenceId"]), data: repo, updated: time.Now().UTC()})
	}
	if len(b.items)-len(repos) > 1000 {
		return invalid
	}
	b.answer["acceptedDevinfoEntities"] = accepted
	b.answer["failedDevinfoEntities"] = object{}
	return nil
}

func identifier(s string) bool { return len(s) <= 1024 && entityID.MatchString(s) }

func (i *item) prepare(source object) bool {
	m := i.data
	if !identifier(i.entity) || i.version < 0 || !link(text(m["url"])) || !sanitize(m, i.kind) {
		return false
	}
	var ok bool
	i.keys, ok = associations(m, i.kind)
	if !ok {
		return false
	}
	timestamp := text(m["authorTimestamp"])
	switch i.kind {
	case "branches":
		last := fields(m["lastCommit"])
		commit := item{identity: identity{kind: "commits", entity: text(last["id"])}, version: number(fields(source["lastCommit"])["updateSequenceId"]), data: last}
		if text(m["name"]) == "" || !commit.prepare(fields(source["lastCommit"])) {
			return false
		}
		i.updated = commit.updated
		return true
	case "commits":
		if fields(source["author"]) == nil || number(source["fileCount"]) < 0 || text(m["displayId"]) == "" || text(m["message"]) == "" || len(list(m["files"])) > 10 {
			return false
		}
		for _, flag := range list(m["flags"]) {
			if text(flag) != "MERGE_COMMIT" {
				return false
			}
		}
		for index, f := range list(m["files"]) {
			if index >= len(list(source["files"])) {
				return false
			}
			file := fields(list(source["files"])[index])
			if !slices.Contains([]string{"ADDED", "COPIED", "DELETED", "MODIFIED", "MOVED", "UNKNOWN"}, text(file["changeType"])) || number(file["linesAdded"]) < 0 || number(file["linesRemoved"]) < 0 || !link(text(fields(f)["url"])) || text(fields(f)["path"]) == "" {
				return false
			}
		}
	case "pullRequests":
		if fields(source["author"]) == nil || number(source["commentCount"]) < 0 || text(m["sourceBranch"]) == "" || text(m["title"]) == "" || text(m["displayId"]) == "" || !slices.Contains([]string{"OPEN", "MERGED", "DECLINED", "UNKNOWN"}, text(m["status"])) {
			return false
		}
		for _, reviewer := range list(m["reviewers"]) {
			if approval, ok := fields(reviewer)["approvalStatus"]; ok && text(approval) != "APPROVED" && text(approval) != "UNAPPROVED" {
				return false
			}
		}
		timestamp = text(m["lastUpdate"])
	}
	when, err := time.Parse(time.RFC3339Nano, timestamp)
	if err != nil || when.IsZero() || when.UTC().Year() > 9999 || when.UTC().Year() < 1 {
		return false
	}
	i.updated = when.UTC()
	if i.kind == "commits" {
		m["authorTimestamp"] = i.updated
	} else {
		m["lastUpdate"] = i.updated
	}
	return true
}

func (b *submission) runs(kind string, runs []any) error {
	if len(runs) == 0 || len(runs) > 100 {
		return invalid
	}
	label, field := "Builds", "buildNumber"
	if kind == "deployments" {
		label, field = "Deployments", "deploymentSequenceNumber"
	}
	accepted, rejected := []object{}, []object{}
	for _, value := range runs {
		m := fields(value)
		pipeline := text(m["pipelineId"])
		environment := ""
		if kind == "deployments" {
			pipeline = text(fields(m["pipeline"])["id"])
			environment = text(fields(m["environment"])["id"])
			if environment == "" || !valid(environment, 255) {
				return invalid
			}
		}
		n := number(m[field])
		if n < 0 || pipeline == "" || !valid(pipeline, 255) {
			return invalid
		}
		key := object{"pipelineId": pipeline, field: n}
		if environment != "" {
			key["environmentId"] = environment
		}
		entry := item{identity: identity{kind: kind, entity: pipeline, environment: environment, run: n}, version: number(m["updateSequenceNumber"])}
		if !entry.prepareRun(m) {
			rejected = append(rejected, object{"key": key, "errors": []object{{"message": "Check the run fields and links."}}})
			continue
		}
		accepted = append(accepted, key)
		b.items = append(b.items, entry)
	}
	b.answer["accepted"+label] = accepted
	b.answer["rejected"+label] = rejected
	return nil
}

func (i *item) prepareRun(m object) bool {
	var typed any = &api.SubmitBuildsJSONBody{}
	if i.kind == "deployments" {
		typed = &api.SubmitDeploymentsJSONBody{}
	}
	body, err := contract(object{i.kind: []object{m}}, typed)
	if err != nil {
		return false
	}
	data := fields(list(body[i.kind])[0])
	state := text(data["state"])
	if !slices.Contains([]string{"pending", "in_progress", "failed", "cancelled", "successful", "unknown"}, state) && !(state == "rolled_back" && i.kind == "deployments") {
		return false
	}
	if i.kind == "deployments" {
		p, e := fields(data["pipeline"]), fields(data["environment"])
		if _, ok := m["description"].(string); !ok || text(p["displayName"]) == "" || text(e["displayName"]) == "" || !link(text(p["url"])) || !slices.Contains([]string{"unmapped", "development", "testing", "staging", "production"}, text(e["type"])) {
			return false
		}
	}
	if v, ok := data["schemaVersion"]; ok && text(v) != "1.0" {
		return false
	}
	if i.version < 0 || text(data["displayName"]) == "" || !valid(text(data["description"]), 255) || !link(text(data["url"])) || len(list(data["references"])) > 5 || !sanitize(data, "") {
		return false
	}
	when, err := time.Parse(time.RFC3339Nano, text(data["lastUpdated"]))
	if err != nil || when.IsZero() || when.UTC().Year() > 9999 || when.UTC().Year() < 1 {
		return false
	}
	i.updated = when.UTC()
	data["lastUpdated"] = i.updated
	data["schemaVersion"] = "1.0"
	if info := fields(data["testInfo"]); info != nil {
		source := fields(m["testInfo"])
		for _, k := range []string{"totalNumber", "numberPassed", "numberFailed"} {
			if number(source[k]) < 0 {
				return false
			}
		}
		if _, ok := info["numberSkipped"]; !ok {
			info["numberSkipped"] = 0
		} else if number(info["numberSkipped"]) < 0 {
			return false
		}
	}
	if refs, ok := data["references"]; ok {
		if len(list(refs)) == 0 {
			return false
		}
		for _, ref := range list(refs) {
			if commit := fields(fields(ref)["commit"]); commit != nil && (text(commit["id"]) == "" || !valid(text(commit["id"]), 255)) {
				return false
			}
			if branch := fields(fields(ref)["ref"]); branch != nil && text(branch["name"]) == "" {
				return false
			}
		}
	}
	i.data = data
	var ok bool
	i.keys, ok = associations(data, i.kind)
	return ok
}
