package web

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
)

// Attachments (dev/reference/ws-contract.md "Attachments"): the app uploads a
// photo or a file for a tracked agent, the daemon keeps it under
// <data_dir>/attachments/<pane>/ and answers its path on the computer, and
// the app puts that path into the prompt. Claude Code and Codex read image
// and file paths given in a prompt. New agent's first prompt has no agent
// yet: its uploads go to <data_dir>/attachments/new/.

const (
	// MaxAttachmentBytes is the largest file the daemon accepts.
	MaxAttachmentBytes = 20 << 20
	// attachmentMaxAge is how long an attachment is kept.
	attachmentMaxAge        = 7 * 24 * time.Hour
	attachmentMaxFiles      = 500
	attachmentMaxTotalBytes = 1 << 30
	// These cap the kept part of the client's file name, in characters and in bytes: with
	// the number or time before it and the extension, it stays under a file system's 255.
	attachmentNameMax   = 64
	attachmentNameBytes = 180
	attachmentExtBytes  = 16
)

// AttachmentResponse is the body of POST /api/agents/{pane_id}/attachments.
type AttachmentResponse struct {
	// Path is the file's absolute path on the computer.
	Path  string `json:"path"`
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
	// Type is the sniffed media type (image/png, application/pdf,
	// text/plain).
	Type string `json:"type"`
}

// attachmentTypes are the accepted sniffed types and the extension a file
// of that type is saved with ("" keeps the client's, for text).
var attachmentTypes = map[string]string{
	"image/png":       ".png",
	"image/jpeg":      ".jpg",
	"image/gif":       ".gif",
	"image/webp":      ".webp",
	"application/pdf": ".pdf",
	"text/plain":      "",
}

// attachmentsRoot is <data_dir>/attachments ("" without a data dir).
func (s *Server) attachmentsRoot() string {
	if s.deps.DataDir == "" {
		return ""
	}
	return filepath.Join(s.deps.DataDir, "attachments")
}

// handleAttachment stores one uploaded file (multipart field "file") for a
// tracked agent, or, on the route without a pane, for a new one. It logs the size and type, never the file's name.
func (s *Server) handleAttachment(w http.ResponseWriter, r *http.Request) {
	if !s.shellOn.Load() {
		// Attachments write files on the computer: the shell switch
		// covers them too.
		writeError(w, http.StatusForbidden, "attachments are off on this computer, like the shell (the setup page switches it)")
		return
	}
	root := s.attachmentsRoot()
	if root == "" {
		writeError(w, http.StatusServiceUnavailable, "attachments need a data directory")
		return
	}
	pane := r.PathValue("pane_id") // "" for an agent that is not started yet
	if _, ok := s.deps.Store.Get(pane); !ok && pane != "" {
		writeError(w, http.StatusNotFound, "not a tracked agent")
		return
	}
	if c := hc.Computer(pane); c != "" {
		writeError(w, http.StatusForbidden, "this agent runs on "+c+", and files cannot be sent there yet")
		return
	}
	up, ok := readUpload(w, r, false)
	if !ok {
		return
	}
	s.attachmentMu.Lock()
	defer s.attachmentMu.Unlock()
	// Prune first: it removes empty pane folders, this one included.
	s.pruneAttachments()
	folder := "new"
	if pane != "" {
		folder = paneDirName(pane)
	}
	dir := filepath.Join(root, folder)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		writeError(w, http.StatusInternalServerError, "cannot create the attachments folder")
		return
	}
	name := attachmentName(up.name, up.ext, s.deps.Now())
	path := filepath.Join(dir, name)
	if rel, err := filepath.Rel(dir, path); err != nil || rel != name {
		writeError(w, http.StatusBadRequest, "bad file name")
		return
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot save the file")
		return
	}
	written, err := io.Copy(f, up.body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil || written > MaxAttachmentBytes {
		_ = os.Remove(path)
		status := attachmentReadStatus(err)
		if written > MaxAttachmentBytes {
			status = http.StatusRequestEntityTooLarge
		}
		writeError(w, status, attachmentReadMessage(status))
		return
	}
	s.pruneAttachments()
	s.log.Log(logSource, "web.attachment", pane, map[string]any{"bytes": written, "type": up.typ, "remote_kind": s.requestKind(r)})
	writeJSON(w, http.StatusCreated, AttachmentResponse{Path: path, Name: name, Bytes: written, Type: up.typ})
}

// uploaded is the file of a multipart request: the sender's name for it, the type its first
// bytes show, the extension that type is saved with ("" keeps the sender's) and its bytes.
type uploaded struct {
	name, typ, ext string
	body           io.Reader
}

// readUpload finds the request's file; when it cannot be taken, it answers the request.
// zip also takes ZIP archives.
func readUpload(w http.ResponseWriter, r *http.Request, zip bool) (uploaded, bool) {
	// The multipart headers and boundary fit easily in the extra 64 KB.
	r.Body = http.MaxBytesReader(w, r.Body, MaxAttachmentBytes+64<<10)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "want multipart/form-data with a file field")
		return uploaded{}, false
	}
	var part io.Reader
	var clientName string
	for {
		p, err := mr.NextPart()
		if err != nil {
			writeError(w, attachmentReadStatus(err), "no file field")
			return uploaded{}, false
		}
		if p.FormName() == "file" {
			part, clientName = p, p.FileName()
			break
		}
	}
	up, err := sniff(clientName, part, zip)
	var ref *factory.Refusal
	switch {
	case errors.As(err, &ref) && ref.Code == "bad_type":
		writeError(w, http.StatusUnsupportedMediaType, ref.Why)
	case errors.As(err, &ref):
		writeError(w, http.StatusBadRequest, ref.Why)
	case err != nil:
		writeError(w, attachmentReadStatus(err), "upload failed")
	}
	return up, err == nil
}

// sniff finds a file's type from its first bytes. zip also takes ZIP archives.
func sniff(name string, file io.Reader, zip bool) (uploaded, error) {
	head := make([]byte, 512)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return uploaded{}, err
	}
	head = head[:n]
	if n == 0 {
		return uploaded{}, &factory.Refusal{Code: "bad_file", Why: "empty file"}
	}
	typ, _, _ := mime.ParseMediaType(http.DetectContentType(head))
	ext, ok := attachmentTypes[typ]
	may := "only images, text and PDF files can be attached"
	if zip {
		may = "only images, text, PDF and ZIP files can be added"
		if typ == "application/zip" {
			ext, ok = ".zip", true
		}
	}
	if !ok {
		return uploaded{}, &factory.Refusal{Code: "bad_type", Why: may}
	}
	return uploaded{name, typ, ext, io.MultiReader(bytes.NewReader(head), file)}, nil
}

// attachmentReadStatus is 413 for a body over the cap, 408 for one that took too long, else 400.
func attachmentReadStatus(err error) int {
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		return http.StatusRequestEntityTooLarge
	case errors.Is(err, os.ErrDeadlineExceeded):
		return http.StatusRequestTimeout
	}
	return http.StatusBadRequest
}

func attachmentReadMessage(status int) string {
	switch status {
	case http.StatusRequestEntityTooLarge:
		return "too big (max 20 MB)"
	case http.StatusRequestTimeout:
		return "the upload took too long"
	}
	return "upload failed"
}

// paneDirName makes a pane id ("w1:p2") a safe directory name ("w1_p2").
func paneDirName(pane string) string {
	var b strings.Builder
	for _, r := range pane {
		if r < 128 && (r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "pane"
	}
	return out
}

// attachmentName is the saved file's name: a time and random prefix, then
// the cleaned one.
func attachmentName(client, ext string, now time.Time) string {
	var rnd [3]byte
	_, _ = rand.Read(rnd[:])
	return now.UTC().Format("20060102-150405") + "-" + hex.EncodeToString(rnd[:]) + "-" + cleanFileName(client, ext)
}

// cleanFileName is the client's base name with only letters and digits of any script and
// "._-" (no spaces, so the path reads as one word in a prompt; nothing invisible), never
// hidden and capped. ext is the type's fixed extension, "" to keep the client's.
func cleanFileName(client, ext string) string {
	base := norm.NFC.String(filepath.Base(strings.ReplaceAll(client, `\`, "/")))
	var b strings.Builder
	dash := false
	for _, r := range base {
		ok := r == '.' || r == '_' || unicode.In(r, unicode.L, unicode.M, unicode.Nd) && // marks: many scripts need them
			!unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector) // blank letters
		if !ok {
			if !dash {
				b.WriteByte('-')
				dash = true
			}
			continue
		}
		b.WriteRune(r)
		dash = false
	}
	stem := strings.Trim(b.String(), ".-_")
	own := filepath.Ext(stem)
	switch short := own != "" && len(own) <= attachmentExtBytes; {
	case ext == "" && short:
		ext = own
	case ext == "":
		own, ext = "", ".txt"
	case ext != ".zip" || strings.EqualFold(own, ext):
	case slices.Contains(officeExts, strings.ToLower(own)):
		ext = own
	default: // app.jar becomes app.jar.zip
		own = ""
	}
	stem = strings.TrimSuffix(stem, own)
	n := 0
	for i := range stem {
		if n == attachmentNameMax || i >= attachmentNameBytes {
			stem = stem[:i]
			break
		}
		n++
	}
	if stem = strings.Trim(stem, ".-_"); stem == "" {
		stem = "file"
	}
	return stem + ext
}

// officeExts are the ZIP formats that keep their extension: an agent knows them by it, and
// they cannot hold macros (those are .docm, .xlsm and .pptm).
var officeExts = []string{".docx", ".xlsx", ".pptx"}

// pruneAttachments removes attachments older than attachmentMaxAge and
// the pane folders left empty. It runs at start-up and on every upload.
func (s *Server) pruneAttachments() {
	root := s.attachmentsRoot()
	if root == "" {
		return
	}
	panes, err := os.ReadDir(root)
	if err != nil {
		return
	}
	cutoff := s.deps.Now().Add(-attachmentMaxAge)
	removed := 0
	type entry struct {
		path string
		size int64
		mod  time.Time
	}
	var kept []entry
	var total int64
	for _, p := range panes {
		if !p.IsDir() {
			continue
		}
		dir := filepath.Join(root, p.Name())
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		left, here := len(files), 0
		for _, f := range files {
			info, err := f.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			path := filepath.Join(dir, f.Name())
			if !info.ModTime().Before(cutoff) {
				kept = append(kept, entry{path, info.Size(), info.ModTime()})
				total += info.Size()
				continue
			}
			if os.Remove(path) == nil {
				removed++
				left--
				here++
			}
		}
		if left == 0 && here > 0 {
			_ = os.Remove(dir)
		}
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i].mod.Before(kept[j].mod) })
	for i, f := range kept {
		if len(kept)-i <= attachmentMaxFiles && total <= attachmentMaxTotalBytes {
			break
		}
		if os.Remove(f.path) == nil {
			removed++
			total -= f.size
		}
	}
	if removed > 0 {
		s.log.Log(logSource, "web.attachment.prune", "", map[string]any{"removed": removed})
	}
}
