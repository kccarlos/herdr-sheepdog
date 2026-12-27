package files

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestOpenPicture(t *testing.T) {
	dir := t.TempDir()
	png := []byte("\x89PNG\r\n\x1a\nrest")
	put := func(name string, b []byte) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	link := func(name, to string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.Symlink(to, path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	big := put("big.png", png)
	if err := os.Truncate(big, ImageMax+1); err != nil {
		t.Fatal(err)
	}
	pipe := filepath.Join(dir, "pipe.png")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	private := filepath.Join(dir, "data")
	hidden := put(".ssh/a.png", png)
	for _, c := range []struct {
		name, path string
		want       error
	}{
		{"plain", put("shots/a.png", png), nil},
		{"Codex keeps what it paints there", put(".codex/generated_images/a.png", png), nil},
		{"linked", link("link.png", put("b.png", png)), nil},
		{"sent by the user", put("data/attachments/w1/a.png", png), nil},
		{"private", put("data/state.png", png), ErrPrivateRoot},
		{"private, linked", link("state.png", put("data/two.png", png)), ErrPrivateRoot},
		{"sensitive", hidden, ErrSensitive},
		{"sensitive, linked", link("key.png", hidden), ErrSensitive},
		{"another file by that name", put("words.png", []byte("the words of a file")), ErrNotImage},
		{"empty", put("empty.png", nil), ErrNotImage},
		{"folder", dir, ErrNotFile},
		{"pipe", pipe, ErrNotFile},
		{"gone", filepath.Join(dir, "gone.png"), ErrNotFound},
		{"big", big, ErrTooLarge},
	} {
		f, size, ctype, err := OpenPicture(c.path, private, filepath.Join(private, "attachments"))
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(f)
		_ = f.Close()
		if string(b) != string(png) || size != int64(len(png)) || ctype != "image/png" {
			t.Errorf("%s: %q, %d, %s", c.name, b, size, ctype)
		}
	}
}
