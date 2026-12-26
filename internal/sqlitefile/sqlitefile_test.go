package sqlitefile

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readAll(path string) (map[string]string, error) {
	got := map[string]string{}
	err := Table(path, "cursordiskkv", func(rows []Row) error {
		clear(got)
		for _, r := range rows {
			k, err := r.Column(0)
			if err != nil {
				return err
			}
			v, err := r.Column(1)
			if err != nil {
				return err
			}
			got[string(k)] = string(v)
			if none, _ := r.Column(2); none != nil {
				return errors.New("a column that is not there")
			}
		}
		return nil
	})
	return got, err
}

// What SQLite wrote (testdata/make.py) reads back whole: a table of many
// pages, values that go on in other pages, and the changes that are only in the
// write-ahead log.
func TestTable(t *testing.T) {
	want := map[string]string{"key:8": "written again", "no value": "", "long": strings.Repeat("字", 5000)}
	for i := range 200 {
		if k := fmt.Sprintf("key:%d", i); i != 7 && i != 8 {
			n := 1
			if i%40 == 0 {
				n = 300
			}
			want[k] = strings.Repeat(fmt.Sprintf("value %d ", i), n)
		}
	}
	for n := 440; n < 1600; n += 20 {
		want[fmt.Sprintf("size:%d", n)] = strings.Repeat("x", n)
	}
	for _, name := range []string{"log.sqlite", "plain.sqlite"} {
		got, err := readAll(filepath.Join("testdata", name))
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if len(got) != len(want) {
			t.Errorf("%s has %d rows, want %d", name, len(got), len(want))
		}
		for k, v := range want {
			if g, ok := got[k]; !ok || g != v {
				t.Errorf("%s: %s = %.40q (%v), want %.40q", name, k, g, ok, v)
			}
		}
	}
}

// copyDB is a database whose bytes a test changes.
func copyDB(t *testing.T, name string, change func(db, log []byte) (dbOut, logOut []byte)) string {
	t.Helper()
	db, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(filepath.Join("testdata", name+"-wal"))
	db, log = change(db, log)
	path := filepath.Join(t.TempDir(), name)
	for p, b := range map[string][]byte{path: db, path + "-wal": log} {
		if b != nil {
			if err := os.WriteFile(p, b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return path
}

// A transaction that is not all there did not happen; the ones before it did.
func TestTableOfAnUnfinishedLog(t *testing.T) {
	whole, _ := readAll("testdata/log.sqlite")
	for name, change := range map[string]func(log []byte) []byte{
		"cut short": func(log []byte) []byte { return log[:len(log)-100] },
		"half written": func(log []byte) []byte {
			copy(log[len(log)-50:], make([]byte, 50))
			return log
		},
		"another log's": func(log []byte) []byte {
			log[len(log)-512-24+8]++
			return log
		},
	} {
		path := copyDB(t, "log.sqlite", func(db, log []byte) ([]byte, []byte) { return db, change(bytes.Clone(log)) })
		got, err := readAll(path)
		if err != nil || len(got) != len(whole)-1 || got["key:8"] != "written again" || got["long"] != "" {
			t.Errorf("%s: %d rows, %v", name, len(got), err)
		}
	}
	before := copyDB(t, "log.sqlite", func(db, _ []byte) ([]byte, []byte) { return db, nil })
	if got, err := readAll(before); err != nil || len(got) != 258 || got["key:8"] != "value 8 " {
		t.Errorf("without its log: %d rows, %v", len(got), err)
	}
}

// Whatever is in the file, there is an answer and no crash.
func TestTableOfABrokenFile(t *testing.T) {
	if _, err := readAll(filepath.Join(t.TempDir(), "none")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("no file: %v", err)
	}
	if err := Table("testdata/plain.sqlite", "missing", func([]Row) error { return nil }); err == nil {
		t.Error("a table that is not there")
	}
	for name, change := range map[string]func(db []byte) []byte{
		"empty": func([]byte) []byte { return []byte{} },
		"text":  func([]byte) []byte { return bytes.Repeat([]byte("words "), 1000) },
		"cut":   func(db []byte) []byte { return db[:len(db)/2] },
		// Page 1 of a table's tree that names itself.
		"loop": func(db []byte) []byte {
			copy(db[100:], []byte{5, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1})
			return db
		},
	} {
		path := copyDB(t, "plain.sqlite", func(db, _ []byte) ([]byte, []byte) { return change(db), nil })
		if _, err := readAll(path); err == nil {
			t.Errorf("%s reads as a database", name)
		}
	}
	// A row whose head has no length, or is shorter than its own length.
	for _, head := range []byte{0, 0x80} {
		path := copyDB(t, "plain.sqlite", func(db, _ []byte) ([]byte, []byte) {
			db[bytes.Index(db, []byte("\x1d\x00no value"))-1] = head // the length of the head, its two types, the key
			return db, nil
		})
		if _, err := readAll(path); err == nil {
			t.Errorf("a head of length %#x reads", head)
		}
	}
	for at := 0; at < 40000; at += 97 {
		path := copyDB(t, "plain.sqlite", func(db, _ []byte) ([]byte, []byte) { db[at] ^= 0xff; return db, nil })
		_, _ = readAll(path)
	}
}

// The program writes while the rows are read: they are read again.
func TestTableStartOver(t *testing.T) {
	path := copyDB(t, "plain.sqlite", func(db, log []byte) ([]byte, []byte) { return db, nil })
	starts := 0
	err := Table(path, "cursorDiskKV", func([]Row) error {
		switch starts++; starts {
		case 1:
			later := time.Now().Add(time.Second)
			return os.Chtimes(path, later, later)
		case 2:
			return os.WriteFile(path+"-wal", bytes.Repeat([]byte("x"), 40), 0o600)
		}
		return nil
	})
	if err != nil || starts != 3 {
		t.Errorf("%d starts, %v", starts, err)
	}
}

func FuzzTable(f *testing.F) {
	db, _ := os.ReadFile("testdata/plain.sqlite")
	f.Add(db[:20000], []byte{})
	f.Fuzz(func(t *testing.T, db, log []byte) {
		path := filepath.Join(t.TempDir(), "db")
		_ = os.WriteFile(path, db, 0o600)
		_ = os.WriteFile(path+"-wal", log, 0o600)
		_, _ = readAll(path)
	})
}
