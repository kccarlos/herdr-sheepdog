"""Makes log.sqlite with its -wal, and plain.sqlite (sqlitefile_test.go has what is in them)."""
import pathlib, shutil, sqlite3, sys, tempfile

here = pathlib.Path(sys.argv[1])


def value(i):
    return (f"value {i} " * (1 if i % 40 else 300)).encode()


def make(name, page, wal):
    with tempfile.TemporaryDirectory() as d:
        src = pathlib.Path(d) / "db"
        db = sqlite3.connect(src, isolation_level=None)
        db.execute(f"PRAGMA page_size={page}")
        db.execute(f"PRAGMA journal_mode={'wal' if wal else 'delete'}")
        db.execute("PRAGMA wal_autocheckpoint=0")
        db.execute("CREATE TABLE other (a)")
        db.execute("CREATE TABLE cursorDiskKV (key TEXT UNIQUE ON CONFLICT REPLACE, value BLOB)")
        db.execute("BEGIN")
        for i in range(200):
            db.execute("INSERT INTO cursorDiskKV VALUES (?, ?)", (f"key:{i}", value(i)))
        # Around the sizes where a value goes on in one more page.
        for n in range(440, 1600, 20):
            db.execute("INSERT INTO cursorDiskKV VALUES (?, ?)", (f"size:{n}", b"x" * n))
        db.execute("COMMIT")
        if wal:
            db.execute("PRAGMA wal_checkpoint(TRUNCATE)")
        db.execute("DELETE FROM cursorDiskKV WHERE key = 'key:7'")
        db.execute("INSERT INTO cursorDiskKV VALUES ('key:8', 'written again')")
        db.execute("INSERT INTO cursorDiskKV VALUES ('no value', NULL)")
        db.execute("INSERT INTO cursorDiskKV VALUES ('long', ?)", ("字" * 5000,))
        shutil.copy(src, here / f"{name}.sqlite")
        if wal:
            shutil.copy(f"{src}-wal", here / f"{name}.sqlite-wal")
        db.close()


make("log", 512, True)
make("plain", 1024, False)
