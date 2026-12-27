// Package httpapi holds what every API handler needs: reading and writing
// JSON, and answering with errors in the API's format.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/api"
)

const maxBody = 1 << 20

// Error is an answer other than success. Fields maps field names to messages.
type Error struct {
	Status  int
	Message string
	Fields  map[string]string
}

func (e *Error) Error() string { return e.Message }

// Fail returns an Error with a message.
func Fail(status int, message string) *Error { return &Error{Status: status, Message: message} }

// Invalid returns a 400 for the given fields.
func Invalid(fields map[string]string) *Error {
	return &Error{Status: http.StatusBadRequest, Fields: fields}
}

// Handle turns a returned error into an answer. Errors other than *Error are
// logged and their text is not sent.
func Handle(h func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			WriteError(w, r, err)
		}
	}
}

// Archived is the answer to a change of something archived. The database refuses
// with GA001 what gets past package access.
var Archived = Fail(http.StatusConflict, "This is archived and can't be changed. Bring it back first.")

// WriteError answers with err.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var known *Error
	var pg *pgconn.PgError
	switch {
	case errors.As(err, &known):
	case errors.As(err, &pg) && (pg.Code == "22021" || pg.Code == "22P05"):
		known = Fail(http.StatusBadRequest, "The request contains characters that can't be stored.")
	case errors.As(err, &pg) && pg.Code == "40P01":
		// PostgreSQL ended one of two requests that waited for each other.
		slog.Warn("two requests blocked each other", "method", r.Method, "path", r.URL.Path, "error", err)
		known = Fail(http.StatusConflict, "Someone else changed this at the same moment. Try again.")
	case errors.As(err, &pg) && pg.Code == "GA001":
		known = Archived
	default:
		if r.Context().Err() == nil {
			slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		}
		known = Fail(http.StatusInternalServerError, "Something went wrong on the server.")
	}
	messages, fields := []string{}, known.Fields
	if known.Message != "" {
		messages = append(messages, known.Message)
	}
	if fields == nil {
		fields = map[string]string{}
	}
	detail := api.ErrorCollection{ErrorMessages: &messages, Errors: &fields}
	switch {
	case strings.HasPrefix(r.URL.Path, "/rest/devinfo/"):
		JSON(w, known.Status, map[string][]api.ErrorMessage{"errorMessages": {{Message: &known.Message}}})
	case strings.HasPrefix(r.URL.Path, "/rest/builds/"), strings.HasPrefix(r.URL.Path, "/rest/deployments/"):
		JSON(w, known.Status, []api.ErrorMessage{{Message: &known.Message}})
	case strings.HasPrefix(r.URL.Path, "/rest/api/3/bulk/"):
		JSON(w, known.Status, api.BulkOperationErrorResponse{Errors: &[]api.ErrorMessage{{Message: &known.Message}}})
	case r.URL.Path == "/rest/api/3/issue/bulk" && known.Status == 400:
		JSON(w, 400, api.CreatedIssues{Issues: &[]api.CreatedIssue{}, Errors: &[]api.BulkOperationErrorResult{{Status: new(int32(400)), ElementErrors: &detail}}})
	default:
		JSON(w, known.Status, detail)
	}
}

// JSON answers with body.
func JSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Read decodes the request body into a T.
func Read[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var body T
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	err := decoder.Decode(&body)
	if err == nil {
		if _, err = decoder.Token(); err == io.EOF {
			return body, nil
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return body, Fail(http.StatusRequestEntityTooLarge, "The request body is too large.")
	}
	return body, Fail(http.StatusBadRequest, "The request body is not valid JSON for this operation.")
}

// Page reads startAt and maxResults. As documented, a larger maxResults than
// the limit gives the limit.
func Page(q url.Values, size, limit int) (startAt int64, maxResults int32, err error) {
	number := func(name string, fallback int64) int64 {
		if !q.Has(name) {
			return fallback
		}
		n, parseErr := strconv.ParseInt(q.Get(name), 10, 64)
		if parseErr != nil || n < 0 {
			err = Fail(http.StatusBadRequest, name+" must be a whole number that isn't negative.")
		}
		return n
	}
	startAt = number("startAt", 0)
	maxResults = int32(min(number("maxResults", int64(size)), int64(limit)))
	return startAt, maxResults, err
}

// Slice returns the part of all that a page shows.
func Slice[T any](all []T, startAt int64, maxResults int32) []T {
	total := int64(len(all))
	from := min(startAt, total)
	return all[from:min(from+int64(maxResults), total)]
}

// PageLinks returns what a page of shown entries says about its place in the
// whole list. next is nil on the last page.
func PageLinks(r *http.Request, origin string, startAt int64, maxResults int32, shown int, total int64) (self, next *string, last *bool) {
	address, isLast := origin+r.URL.RequestURI(), startAt+int64(shown) >= total
	if !isLast && maxResults > 0 {
		q := r.URL.Query()
		q.Set("startAt", strconv.FormatInt(startAt+int64(maxResults), 10))
		after := origin + r.URL.Path + "?" + q.Encode()
		next = &after
	}
	return &address, next, &isLast
}

// Bool reads a parameter that is false when it's left out.
func Bool(q url.Values, name string) (bool, error) {
	switch q.Get(name) {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	}
	return false, Fail(http.StatusBadRequest, name+" must be true or false.")
}
