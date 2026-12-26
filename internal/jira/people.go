package jira

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type people map[string]Person

func (all people) add(p Person) {
	if p.AccountID == "" || p.AccountID == "-1" {
		return
	}
	old := all[p.AccountID]
	if old.DisplayName != "" {
		p.DisplayName = old.DisplayName
	}
	if old.EmailAddress != "" {
		p.EmailAddress = old.EmailAddress
	}
	if p.Active == nil {
		p.Active = old.Active
	}
	all[p.AccountID] = p
}

var header = []string{"account ID", "name", "email", "active in Jira"}

func readPeople(path string) (people, os.FileInfo, error) {
	all := people{}
	if path == "" {
		return all, nil, nil
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return all, nil, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, nil, errors.New("use a regular file for -people")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, errors.New("cannot open the people file")
	}
	// Spreadsheets add a byte order mark, and semicolons in some languages.
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	r := csv.NewReader(bytes.NewReader(data))
	if bytes.HasPrefix(data, []byte(header[0]+";")) {
		r.Comma = ';'
	}
	first, err := r.Read()
	if err != nil || !slices.Equal(first, header) {
		return nil, nil, errors.New("expected a people CSV with the header " + strings.Join(header, ","))
	}
	for {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			return all, info, nil
		}
		if err != nil || row[0] == "" || all[row[0]].AccountID != "" {
			return nil, nil, errors.New("check the people CSV for broken rows or duplicate account IDs")
		}
		p := Person{AccountID: row[0], DisplayName: row[1], EmailAddress: strings.TrimSpace(row[2])}
		if row[3] != "" {
			active, err := strconv.ParseBool(row[3])
			if err != nil {
				return nil, nil, errors.New("use true, false or an empty cell for activity in Jira")
			}
			p.Active = &active
		}
		all[p.AccountID] = p
	}
}

func safeCell(s string) string {
	if strings.HasPrefix(s, "'") {
		return s
	}
	if strings.ContainsAny(s, "\r\n\t") || strings.IndexAny(strings.TrimSpace(s), "=+-@＝＋－＠") == 0 {
		return "'" + s
	}
	return s
}

func (all people) save(path string, original os.FileInfo) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".people-*")
	if err != nil {
		return errors.New("cannot create a temporary people file")
	}
	defer os.Remove(f.Name())
	w := csv.NewWriter(f)
	err = w.Write(header)
	for _, id := range slices.Sorted(maps.Keys(all)) {
		if err != nil {
			break
		}
		p := all[id]
		active := ""
		if p.Active != nil {
			active = strconv.FormatBool(*p.Active)
		}
		if safeCell(id) != id || safeCell(p.EmailAddress) != p.EmailAddress {
			err = errors.New("unsafe account ID or address")
			break
		}
		err = w.Write([]string{id, safeCell(p.DisplayName), p.EmailAddress, active})
	}
	w.Flush()
	if closeErr := f.Close(); err != nil || w.Error() != nil || closeErr != nil {
		return errors.New("cannot write the people CSV. Check account IDs, addresses and disk space")
	}
	// The check can take hours. Leave edits made during it alone.
	current, statErr := os.Lstat(path)
	unchanged := original == nil && errors.Is(statErr, os.ErrNotExist)
	if original != nil && statErr == nil {
		unchanged = os.SameFile(original, current) && original.Size() == current.Size() && original.ModTime() == current.ModTime()
	}
	if !unchanged {
		return errors.New("the people file changed during the check. Run the check again")
	}
	if os.Rename(f.Name(), path) != nil {
		return errors.New("cannot replace the people CSV. Check directory permissions")
	}
	return nil
}
