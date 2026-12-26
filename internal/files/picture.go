package files

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// pictureHomes are folders that Sensitive hides for the secrets in them, and
// where the agents' own programs also keep pictures.
var pictureHomes = foldSet(".claude", ".codex", "Library")

// OpenPicture opens the picture at an absolute path anywhere on the computer:
// one that an agent's own conversation names (internal/web chat.go), never one
// that a client asks for by path. Only a regular file whose bytes are a
// picture's is opened, and nothing under a sensitive name or in the private
// folder, but for its folder sent, which has what the user sent the agents.
func OpenPicture(path, private, sent string) (*os.File, int64, string, error) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, 0, "", osErr(err)
	}
	for _, p := range []string{path, real} {
		for _, seg := range strings.Split(filepath.ToSlash(p), "/") {
			if Sensitive(seg) && !pictureHomes[fold(seg)] {
				return nil, 0, "", ErrSensitive
			}
		}
	}
	if pathContains(resolvePath(private), real) && !pathContains(resolvePath(sent), real) {
		return nil, 0, "", ErrPrivateRoot
	}
	f, err := os.OpenFile(real, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, 0, "", osErr(err)
	}
	info, err := f.Stat()
	head := make([]byte, 16)
	var n int
	switch {
	case err != nil:
		err = osErr(err)
	case !info.Mode().IsRegular():
		err = ErrNotFile
	default:
		n, _ = f.ReadAt(head, 0)
		if PictureType(head[:n]) == "" {
			err = ErrNotImage
		} else if info.Size() > ImageMax {
			err = ErrTooLarge
		}
	}
	if err != nil {
		_ = f.Close()
		return nil, 0, "", err
	}
	return f, info.Size(), PictureType(head[:n]), nil
}

// PictureType is the content type of the picture that b starts, "" for none.
func PictureType(b []byte) string { return imageType(b) }
