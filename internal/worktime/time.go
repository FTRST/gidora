// Package worktime uses the same units for estimates, work and search.
package worktime

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/occupysaas/gidora/internal/access"
)

const Max = 2147483647

var part = regexp.MustCompile(`^([0-9]+)([wdhms]?)`)
var units = []int64{144000, 28800, 3600, 60, 1}

// Parse accepts descending units, or a single number of minutes.
func Parse(text string) (int64, bool) {
	text = strings.TrimSpace(text)
	var total int64
	last := -1
	for text != "" {
		m := part.FindStringSubmatch(text)
		if m == nil {
			return 0, false
		}
		n, err := strconv.ParseInt(m[1], 10, 32)
		if err != nil {
			return 0, false
		}
		if m[2] == "" {
			if last != -1 || len(m[0]) != len(text) {
				return 0, false
			}
			return n * 60, n*60 <= Max
		}
		index := strings.Index("wdhms", m[2])
		if index <= last {
			return 0, false
		}
		last = index
		total += n * units[index]
		text = strings.TrimSpace(text[len(m[0]):])
	}
	return total, last >= 0 && total <= Max
}

func Format(seconds int64) string {
	if seconds == 0 {
		return "0m"
	}
	var out []string
	for k, u := range units {
		if seconds >= u {
			out = append(out, fmt.Sprintf("%d%c", seconds/u, "wdhms"[k]))
			seconds %= u
		}
	}
	return strings.Join(out, " ")
}

// Visible continues a subquery on the visible issue i with $1 as viewer.
var Visible = " FROM worklogs w WHERE w.issue_id = i.id AND NOT w.deleted AND " + access.VisibleComment("w", "i", "$1")
var Spent = "(SELECT coalesce(sum(w.seconds), 0)::bigint" + Visible + ")"
