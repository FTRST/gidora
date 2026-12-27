package attachments

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"testing"

	"github.com/occupysaas/gidora/internal/httpapi"
)

// The examples run with the other tests. .github/workflows/security.yml looks for more.

func FuzzPreview(f *testing.F) {
	for _, write := range []func(io.Writer) error{
		func(w io.Writer) error { return png.Encode(w, corner(9, 7)) },
		func(w io.Writer) error { return jpeg.Encode(w, corner(9, 7), nil) },
		func(w io.Writer) error { return gif.Encode(w, corner(9, 7), nil) },
	} {
		var out bytes.Buffer
		if err := write(&out); err != nil {
			f.Fatal(err)
		}
		f.Add(out.Bytes())
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if _, small, large, err := makePreview(t.Context(), bytes.NewReader(data)); err == nil && (len(small) == 0 || len(large) == 0) || err != nil && !errors.Is(err, errNoPreview) {
			t.Fatalf("got %d and %d bytes, %v", len(small), len(large), err)
		}
	})
}

func FuzzZIP(f *testing.F) {
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, name := range []string{"a.txt", "folder/ä.txt"} {
		w, err := z.Create(name)
		if err != nil {
			f.Fatal(err)
		}
		_, _ = w.Write([]byte("text"))
	}
	if err := z.Close(); err != nil {
		f.Fatal(err)
	}
	f.Add(out.Bytes())
	many := bytes.Clone(out.Bytes())
	binary.LittleEndian.PutUint16(many[len(many)-12:], 1000)
	binary.LittleEndian.PutUint16(many[len(many)-14:], 1000)
	f.Add(many)
	f.Add([]byte("PK\x05\x06"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > pieceSize {
			t.Skip()
		}
		_, err := directory(&file{ctx: t.Context(), size: int64(len(data)), piece: data})
		var refused *httpapi.Error
		if err != nil && !errors.As(err, &refused) && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatal(err)
		}
	})
}
