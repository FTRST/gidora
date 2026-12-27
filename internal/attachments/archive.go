package attachments

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

func (s *Service) expand(w http.ResponseWriter, r *http.Request, u auth.User) error {
	a, err := s.find(r, u)
	if err != nil {
		return err
	}
	f := &file{ctx: r.Context(), db: s.DB, store: s.Store, viewer: u.AccountID, id: a.ID, size: a.Size, key: a.StorageKey, held: -1}
	entries, err := directory(f)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		return httpapi.Fail(409, "Incomplete ZIP file.")
	}
	if err != nil {
		return err
	}
	if strings.HasSuffix(r.URL.Path, "/raw") {
		httpapi.JSON(w, 200, api.AttachmentArchiveImpl{Entries: &entries, TotalEntryCount: new(int32(len(entries)))})
		return nil
	}
	items := make([]api.AttachmentArchiveItemReadable, len(entries))
	for n, e := range entries {
		items[n] = api.AttachmentArchiveItemReadable{Index: e.EntryIndex, Label: e.AbbreviatedName, Path: e.Name, Size: new(strconv.FormatInt(*e.Size, 10) + " B")}
	}
	httpapi.JSON(w, 200, api.AttachmentArchiveMetadataReadable{Id: &a.ID, Name: &a.Filename, MediaType: &a.Type, Entries: &items, TotalEntryCount: new(int64(len(items)))})
	return nil
}

// Read only the end record and central directory. Bound both before allocating
// entries, even if the record lies about their count. Reject split and ZIP64 files.
func directory(f *file) ([]api.AttachmentArchiveEntry, error) {
	invalid := httpapi.Fail(409, "The ZIP directory is damaged or unsupported.")
	read := func(offset int64, b []byte) error {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return err
		}
		_, err := io.ReadFull(f, b)
		return err
	}
	tail := make([]byte, min(f.size, 65535+22))
	if err := read(f.size-int64(len(tail)), tail); err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	pos := bytes.LastIndex(tail, []byte("PK\x05\x06"))
	if pos < 0 || len(tail)-pos < 22 {
		return nil, invalid
	}
	end := tail[pos:]
	count := int(le.Uint16(end[10:]))
	size, offset := int64(le.Uint32(end[12:])), int64(le.Uint32(end[16:]))
	if len(end) != 22+int(le.Uint16(end[20:])) || le.Uint32(end[4:]) != 0 || int(le.Uint16(end[8:])) != count || count > 1000 || size > 1<<20 || offset+size != f.size-int64(len(end)) {
		return nil, invalid
	}
	data := make([]byte, size)
	if err := read(offset, data); err != nil {
		return nil, err
	}
	entries := make([]api.AttachmentArchiveEntry, count)
	for n := range entries {
		if len(data) < 46 || string(data[:4]) != "PK\x01\x02" || le.Uint16(data[34:]) != 0 {
			return nil, invalid
		}
		length := int(le.Uint16(data[28:]))
		next := 46 + length + int(le.Uint16(data[30:])) + int(le.Uint16(data[32:]))
		unpacked := int64(le.Uint32(data[24:]))
		if length == 0 || length > 1024 || next > len(data) || unpacked == 0xffffffff || int64(le.Uint32(data[42:]))+30+int64(le.Uint32(data[20:])) > offset {
			return nil, invalid
		}
		name := string(data[46 : 46+length])
		if !utf8.ValidString(name) || strings.ContainsRune(name, 0) || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") || strings.Contains("/"+name+"/", "/../") {
			return nil, invalid
		}
		entries[n] = api.AttachmentArchiveEntry{EntryIndex: new(int64(n)), Name: &name, AbbreviatedName: new(path.Base(name)), Size: &unpacked}
		data = data[next:]
	}
	if len(data) != 0 {
		return nil, invalid
	}
	return entries, nil
}
