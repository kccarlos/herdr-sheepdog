// Package sqlitefile reads the rows of a table from an SQLite database that
// another program has open, and never writes, locks or creates a file. It has
// no SQL: Grok Build keeps its conversations in such a file as keys and values
// (internal/workerlog), and to read them needs no database engine in the
// daemon. The format is https://sqlite.org/fileformat2.html.
package sqlitefile

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// Limits on what is read; a larger or odder file is an error.
const (
	maxLog     = 256 << 20 // the write-ahead log, held in memory
	maxPayload = 64 << 20  // one row
	maxDepth   = 32        // of a table's tree
	tries      = 4         // when the database changes under the read
)

var (
	errCorrupt = errors.New("sqlitefile: not a database that can be read")
	errChanged = errors.New("sqlitefile: the database changed while it was read")
)

// Table calls use with the rows of table, by rowid, good until use returns.
// They are of one moment: when the program writes meanwhile, use is called
// again, and only its last call counts.
func Table(path, table string, use func([]Row) error) error {
	err := errChanged
	for range tries {
		if err = once(path, table, use); !errors.Is(err, errChanged) {
			return err
		}
	}
	return err
}

func once(path, table string, use func([]Row) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	before, err := f.Stat()
	if err != nil {
		return err
	}
	d := &db{f: f, log: map[uint32][]byte{}}
	salt, err := d.open(before.Size(), path+"-wal")
	if err == nil {
		var rows []Row
		if rows, err = d.rows(table); err == nil {
			err = use(rows)
		}
	}
	// Pages that the log had were taken from it, so only what came later can
	// have mixed two moments: the log begun anew, or the file written.
	after, serr := os.Stat(path)
	if serr != nil || !after.ModTime().Equal(before.ModTime()) || logSalt(path+"-wal") != salt {
		return errChanged
	}
	return err
}

type db struct {
	f      *os.File
	page   int               // bytes in a page
	usable int               // and those that hold data
	left   int               // pages that a walk may still read: a tree has none twice
	log    map[uint32][]byte // the newest committed copy of the pages in the write-ahead log
}

func logSalt(path string) (salt [8]byte) {
	f, err := os.Open(path)
	if err != nil {
		return salt
	}
	defer func() { _ = f.Close() }()
	_, _ = f.ReadAt(salt[:], 16)
	return salt
}

func (d *db) open(size int64, logPath string) (salt [8]byte, err error) {
	if st, err := os.Stat(logPath); err == nil && (st.Size() > maxLog || !st.Mode().IsRegular()) {
		return salt, errCorrupt
	}
	b, err := os.ReadFile(logPath)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return salt, err
	case len(b) >= 32:
		copy(salt[:], b[16:24])
		d.readLog(b)
	}
	head := d.log[1]
	if head == nil {
		head = make([]byte, 100)
		if _, err := d.f.ReadAt(head, 0); err != nil {
			return salt, errCorrupt
		}
	}
	d.page = int(binary.BigEndian.Uint16(head[16:]))
	if d.page == 1 {
		d.page = 65536
	}
	d.usable = d.page - int(head[20])
	d.left = int(size/int64(max(d.page, 1))) + len(d.log) + 1
	if string(head[:16]) != "SQLite format 3\x00" || d.page < 512 || d.page&(d.page-1) != 0 || d.usable < 480 || binary.BigEndian.Uint32(head[56:]) != 1 {
		return salt, errCorrupt // also when its text is not UTF-8
	}
	return salt, nil
}

// readLog takes the pages of whole transactions: a frame counts once its
// checksum is right and a commit follows it.
func (d *db) readLog(b []byte) {
	var order binary.ByteOrder = binary.LittleEndian
	switch binary.BigEndian.Uint32(b) {
	case 0x377f0682:
	case 0x377f0683:
		order = binary.BigEndian
	default:
		return
	}
	page := int(binary.BigEndian.Uint32(b[8:]))
	var s0, s1 uint32
	sum := func(b []byte) {
		for i := 0; i+8 <= len(b); i += 8 {
			s0 += order.Uint32(b[i:]) + s1
			s1 += order.Uint32(b[i+4:]) + s0
		}
	}
	right := func(b []byte) bool {
		return binary.BigEndian.Uint32(b) == s0 && binary.BigEndian.Uint32(b[4:]) == s1
	}
	if sum(b[:24]); !right(b[24:]) || page < 512 || page > 65536 {
		return
	}
	pending := map[uint32][]byte{}
	for at := 32; at+24+page <= len(b); at += 24 + page {
		frame := b[at:]
		if string(frame[8:16]) != string(b[16:24]) {
			return // left from before the log began anew
		}
		sum(frame[:8])
		sum(frame[24 : 24+page])
		if !right(frame[16:]) {
			return
		}
		pending[binary.BigEndian.Uint32(frame)] = frame[24 : 24+page]
		if binary.BigEndian.Uint32(frame[4:]) != 0 {
			for n, p := range pending {
				d.log[n] = p
			}
			clear(pending)
		}
	}
}

func (d *db) read(n uint32) ([]byte, error) {
	if n == 0 {
		return nil, errCorrupt
	}
	if p := d.log[n]; p != nil {
		if len(p) != d.page {
			return nil, errCorrupt
		}
		return p, nil
	}
	p := make([]byte, d.page)
	if _, err := d.f.ReadAt(p, int64(n-1)*int64(d.page)); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errCorrupt
		}
		return nil, err
	}
	return p, nil
}

func (d *db) rows(table string) (rows []Row, err error) {
	var root uint32
	err = d.walk(1, 0, func(r Row) error {
		kind, err := r.Column(0)
		if err != nil {
			return err
		}
		name, err := r.Column(1)
		if err != nil {
			return err
		}
		if string(kind) == "table" && strings.EqualFold(string(name), table) {
			root, err = r.number(3)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if root == 0 {
		return nil, fmt.Errorf("sqlitefile: no table %s", table)
	}
	err = d.walk(root, 0, func(r Row) error { rows = append(rows, r); return nil })
	return rows, err
}

// walk goes through the tree of a table from page n down.
func (d *db) walk(n uint32, depth int, fn func(Row) error) error {
	if d.left--; depth > maxDepth || d.left < 0 {
		return errCorrupt
	}
	p, err := d.read(n)
	if err != nil {
		return err
	}
	h := p
	if n == 1 {
		h = p[100:]
	}
	cells, first := int(binary.BigEndian.Uint16(h[3:])), 8
	inner := h[0] == 0x05
	if inner {
		first = 12
	} else if h[0] != 0x0d {
		return errCorrupt
	}
	if first+2*cells > len(h) {
		return errCorrupt
	}
	for i := range cells {
		at := int(binary.BigEndian.Uint16(h[first+2*i:]))
		if at+4 > d.usable {
			return errCorrupt
		}
		if inner {
			err = d.walk(binary.BigEndian.Uint32(p[at:]), depth+1, fn)
		} else {
			err = d.row(p[at:d.usable], fn)
		}
		if err != nil {
			return err
		}
	}
	if inner {
		return d.walk(binary.BigEndian.Uint32(h[8:]), depth+1, fn)
	}
	return nil
}

func (d *db) row(cell []byte, fn func(Row) error) error {
	size, n := varint(cell)
	_, m := varint(cell[n:])
	if n == 0 || m == 0 || size > maxPayload {
		return errCorrupt
	}
	body, local := cell[n+m:], int(size)
	r := Row{d: d, size: int(size)}
	if most := d.usable - 35; local > most {
		least := (d.usable-12)*32/255 - 23
		if local = least + (int(size)-least)%(d.usable-4); local > most {
			local = least
		}
		if local+4 > len(body) {
			return errCorrupt
		}
		r.next = binary.BigEndian.Uint32(body[local:])
	}
	if local > len(body) {
		return errCorrupt
	}
	r.data = body[:local:local]
	return fn(r)
}

// Row is one row. Its columns are read when asked for.
type Row struct {
	d    *db
	data []byte // what the row's own page has
	size int
	next uint32 // the page that has more
}

// bytes is the row's data up to end, from as many pages as that takes.
func (r Row) bytes(end int) ([]byte, error) {
	if end > r.size {
		return nil, errCorrupt
	}
	data := r.data
	for next := r.next; len(data) < end; {
		p, err := r.d.read(next)
		if err != nil {
			return nil, err
		}
		next = binary.BigEndian.Uint32(p)
		data = append(data, p[4:min(r.d.usable, 4+r.size-len(data))]...)
	}
	return data[:end], nil
}

// column finds the i-th column: its type and where it is.
func (r Row) column(i int) (kind uint64, start, end int, err error) {
	head, n := varint(r.data)
	if n == 0 || head < uint64(n) || head > uint64(r.size) {
		return 0, 0, 0, errCorrupt
	}
	b, err := r.bytes(int(head))
	if err != nil {
		return 0, 0, 0, err
	}
	b, end = b[n:], int(head)
	for ; i >= 0; i-- {
		if len(b) == 0 {
			return 0, end, end, nil // added to the table later: NULL
		}
		if kind, n = varint(b); n == 0 || kind > maxPayload*3 {
			return 0, 0, 0, errCorrupt
		}
		b, start = b[n:], end
		if kind >= 12 {
			end += int(kind-12) / 2
		} else {
			end += [12]int{0, 1, 2, 3, 4, 6, 8, 8, 0, 0, 0, 0}[kind]
		}
	}
	return kind, start, end, nil
}

// Column is the i-th column when it is a text or a blob, else nil.
func (r Row) Column(i int) ([]byte, error) {
	kind, start, end, err := r.column(i)
	if err != nil || kind < 12 {
		return nil, err
	}
	b, err := r.bytes(end)
	if err != nil {
		return nil, err
	}
	return b[start:end], nil
}

func (r Row) number(i int) (uint32, error) {
	kind, start, end, err := r.column(i)
	if err != nil {
		return 0, err
	}
	if kind == 9 {
		return 1, nil
	}
	b, err := r.bytes(end)
	if err != nil {
		return 0, err
	}
	var n uint32
	for _, c := range b[start:end] {
		n = n<<8 | uint32(c)
	}
	return n, nil
}

// varint is SQLite's: at most nine bytes, big end first. n is 0 for none.
func varint(b []byte) (v uint64, n int) {
	for i, c := range b {
		if i == 8 {
			return v<<8 | uint64(c), 9
		}
		v = v<<7 | uint64(c&0x7f)
		if c < 0x80 {
			return v, i + 1
		}
	}
	return 0, 0
}
