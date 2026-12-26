# Fields with a date and a time

[Design](../../designs/f7-date-time-fields.md)

1. **Server values.** `internal/server/date_time_fields_test.go`: each accepted format with its
   answer in UTC, each refused one with an error beside the field, no history for an equal
   moment, required, trash, reader, outsider. Then the migration, the kind in
   `internal/fields/fields.go`, and in `internal/issues/custom.go`
   `ParseMoment(text) (time.Time, bool)` and `MomentHistory(t) (exact, text string)`.
2. **JQL.** Counts one millisecond around a moment, IN, NOT, EMPTY, order in both directions
   page by page, relative dates, suggestions. Then `internal/jql/{parse,reference}.go` and
   `internal/search/{custom,resolve}.go`. Add the kind to `reference_test.go`.
3. **Import.** `internal/jira/jiratest/site.go` gets a history entry and a cascading choice,
   which stays unsupported. Then `fieldValues`, `saveValue` and `historyValue` in
   `internal/jira/fields.go`.
4. **Web.** `web/e2e/date-time-fields.spec.ts` with `timezoneId`. Then `ui/DateTimeInput.vue`,
   `draftFor`, `encode(field, draft, locale, before)` and `timeZone(draft, before)` in
   `issues/customFields.ts`, `formatMoment` in `app/dates.ts`, the components, the fields page,
   five languages, and `web/mock/{fields,jql,suggestions}.ts` with `server.test.ts`.
5. Changelog, known gaps, compat decisions, allowed checks, a review of the whole diff.

## Review Focus

- The skipped and the repeated hour, zones with half hours, a value with seconds.
- A date without a time, by Enter and by the button. It must not clear the value.
- Years 1 and 9999 with an offset, 24:00, second 60, offsets such as +0160, a comma as fraction.
- The same moment written with another offset. Microseconds.
- A calendar date in JQL must still drop its time.
- History of other custom fields must look as before.
