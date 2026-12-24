package web

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	static "github.com/kccarlos/herdr-sheepdog/web"
)

// A person who opens an address the daemon refuses gets a page (web/error.html)
// instead of the bare error. pageErrors does it for every route at once: a
// handler answers its error as always, and only a browser's page load sees the
// page. The status stays the handler's. The page shows nothing the plain error
// did not.

// errorPage is what the page says: what happened, then what to do on this
// device. Command is run on the computer sheepdog runs on; How leads up to it.
// Address is the same page's address there.
type errorPage struct {
	Title, Text  string
	Open         bool // offer /voice, which every device may open
	How, Command string
	Address      string
}

var (
	pageSetupElsewhere = errorPage{Title: "Setup opens on your computer", Open: true,
		Text: "Only the computer Sheepdog runs on can open its setup page. On this device, use Sheepdog itself.",
		How:  "To change the setup, run this in a terminal on that computer:", Command: "sheepdog setup"}
	pageElsewhere = errorPage{Title: "This page opens on your computer", Open: true,
		Text: "Only the computer Sheepdog runs on can open it. On this device, use Sheepdog itself."}
	pageFunnel = errorPage{Title: "Turn off Tailscale Funnel first",
		Text: "Tailscale Funnel opens this computer to the public internet, so this page stays closed.",
		How:  "Run this in a terminal on the computer, then load this page again:", Command: "tailscale funnel reset"}
	pageHost = errorPage{Title: "Sheepdog does not answer at this address",
		Text: "On its own computer it answers only at 127.0.0.1 or localhost, so that other websites cannot reach it.",
		How:  "To open it, run this in a terminal on that computer:", Command: "sheepdog open"}
	pageOrigin = errorPage{Title: "Another website sent this", Open: true,
		Text: "Sheepdog refused it, and nothing was changed."}
)

// pageFor is the page of an error no handler explained.
func pageFor(status int) errorPage {
	switch {
	case status == http.StatusUnauthorized:
		return errorPage{Title: "This device is not signed in", Open: true, Text: "Open Sheepdog. It signs you in, or shows how to pair this device."}
	case status == http.StatusForbidden:
		return errorPage{Title: "Sheepdog does not allow this", Open: true, Text: "It refused to open this address."}
	case status == http.StatusNotFound:
		return errorPage{Title: "There is no such page", Open: true, Text: "The address may be mistyped, or what was here is gone."}
	case status == http.StatusMethodNotAllowed, status == http.StatusUpgradeRequired:
		return errorPage{Title: "This address is not a page", Open: true, Text: "It is for the apps that talk to Sheepdog, not for a browser."}
	case status == http.StatusTooManyRequests:
		return errorPage{Title: "Too many tries", Text: "Wait a minute, then load this page again."}
	case status >= 500:
		return errorPage{Title: "Something went wrong", Text: "Sheepdog could not finish this. Load the page again in a moment."}
	}
	return errorPage{Title: "Sheepdog could not open this", Open: true, Text: "Something in the address is wrong or missing."}
}

// explain says which page a person sees for the error that follows. Programs
// are not affected.
func explain(w http.ResponseWriter, p errorPage) {
	if pw, ok := w.(*pageWriter); ok {
		pw.page = &p
	}
}

// isPageLoad reports a browser opening an address, not a script's fetch, a
// WebSocket or a program. Browsers send Sec-Fetch-Mode only to a secure address.
func isPageLoad(r *http.Request) bool {
	mode := r.Header.Get("Sec-Fetch-Mode")
	return strings.Contains(r.Header.Get("Accept"), "text/html") && (mode == "" || mode == "navigate") && r.Header.Get("Upgrade") == ""
}

func pageErrors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isPageLoad(r) {
			next.ServeHTTP(w, r)
			return
		}
		pw := &pageWriter{ResponseWriter: w}
		next.ServeHTTP(pw, r)
		pw.finish()
	})
}

// pageWriter puts the page in the place of an error's body, once the handler
// is done and has said why.
type pageWriter struct {
	http.ResponseWriter
	page   *errorPage
	wrote  bool
	failed int    // the error's status
	body   []byte // the start of the error's body
}

const maxErrorBody = 4 << 10

func (w *pageWriter) WriteHeader(status int) {
	if status < 400 || w.wrote {
		w.wrote = w.wrote || status >= 200
		w.ResponseWriter.WriteHeader(status)
		return
	}
	w.wrote, w.failed = true, status
}

// finish sends the page if the handler failed.
func (w *pageWriter) finish() {
	if w.failed == 0 {
		return
	}
	p := pageFor(w.failed)
	if w.page != nil {
		p = *w.page
	} else if why := reason(w.body); w.failed >= 500 && why != "" {
		p.Text = why
	}
	h := w.Header()
	h.Del("Content-Length")
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; img-src data:; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.ResponseWriter.WriteHeader(w.failed)
	_, _ = w.ResponseWriter.Write(p.html())
}

// reason is the handler's own explanation as a sentence, "" when its body has
// none for a person: empty, a code such as "loopback_only", or markup.
func reason(body []byte) string {
	text := string(body)
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil {
		text = e.Error
	}
	text, _, _ = strings.Cut(strings.TrimSpace(text), "\n")
	if !strings.Contains(text, " ") || strings.ContainsAny(text[:1], "<{[") {
		return ""
	}
	r := []rune(text)
	r[0] = unicode.ToUpper(r[0])
	if len(r) > 200 {
		return string(r[:200]) + "…"
	}
	if last, _ := utf8.DecodeLastRuneInString(text); unicode.IsLetter(last) || unicode.IsDigit(last) || last == ')' {
		return string(r) + "."
	}
	return string(r)
}

func (w *pageWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	if w.failed != 0 {
		w.body = append(w.body, b[:min(len(b), maxErrorBody-len(w.body))]...)
		return len(b), nil
	}
	return w.ResponseWriter.Write(b)
}

// Flush keeps /events a stream when a person opens it in a browser.
func (w *pageWriter) Flush() {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	if w.failed == 0 {
		_ = http.NewResponseController(w.ResponseWriter).Flush()
	}
}

func (w *pageWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// errorLook is the template and the brand, all inside the page: a refused
// address may refuse /static too. The fonts are the device's own, as on the
// gateway's pages: ours would be most of the page's size. The wordmark is
// Outfit's outlines (web/static/wordmark.svg), so the name looks as on every page.
var errorLook = sync.OnceValue(func() (look struct {
	tmpl            *template.Template
	Brand           template.CSS
	Logo, Dog, Icon template.URL
	Wordmark        template.HTML
}) {
	read := func(name string) []byte {
		b, err := fs.ReadFile(static.FS, name)
		if err != nil {
			panic(err) // embedded: only a build without the file gets here
		}
		return b
	}
	data := func(kind, name string) string {
		return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(read(name))
	}
	look.tmpl = template.Must(template.New("error").Parse(string(read("error.html"))))
	look.Brand = template.CSS(read("static/tokens.css"))
	look.Wordmark = template.HTML(read("static/wordmark.svg"))
	look.Logo = template.URL(data("image/webp", "static/logo-color-132.webp"))
	look.Dog = template.URL(data("image/webp", "static/mascot-asks.webp"))
	look.Icon = template.URL(data("image/png", "static/favicon-32.png"))
	return look
})

func (p errorPage) html() []byte {
	look := errorLook()
	var b bytes.Buffer
	if err := look.tmpl.Execute(&b, struct {
		errorPage
		Brand           template.CSS
		Logo, Dog, Icon template.URL
		Wordmark        template.HTML
	}{p, look.Brand, look.Logo, look.Dog, look.Icon, look.Wordmark}); err != nil {
		return []byte(template.HTMLEscapeString(p.Title))
	}
	return b.Bytes()
}
