"""Makes the grokstore folder: one session of Grok Build 2 as it goes on (first, more) and after
Grok has summed it up (compacted), each a session.sqlite with its meta.json. Written by hand; no real
session."""
import base64, hashlib, json, pathlib, sqlite3, sys

out = pathlib.Path(sys.argv[1]) / "grokstore"
PNG = base64.b64encode(b"\x89PNG\r\n\x1a\nnot much of a picture").decode()


def text(s):
    return {"type": "text", "text": s}


def call(i, name, **args):
    return {"type": "tool-call", "toolCallId": i, "toolName": name, "args": args}


def result(i, name, value, failed=False):
    # Grok 2 says on the message, not on the part, that a tool failed.
    return {"role": "tool", "content": [{"type": "tool-result", "toolCallId": i, "toolName": name, "result": value}], "providerOptions": {"cursor": {"highLevelToolCallResult": {"isError": failed}}}}


first = [
    {"role": "system", "content": "You are Grok."},
    {"role": "user", "content": [text("<user_info>\nOS: darwin\n</user_info>")]},
    {"role": "user", "content": "<open_files>\ntotal.go\n</open_files>"},
    {"role": "user", "content": [text("<timestamp>now</timestamp>\n<user_query>\nFix the total.\n</user_query>"), {"type": "image", "image": PNG, "mimeType": "image/png"}]},
    {"role": "assistant", "id": "1", "content": [{"type": "reasoning", "text": "Rounding, maybe."}, text("Looking."), call("a", "Shell", command="go test ./..."), call("b", "StrReplace", path="/work/calc/total.go", old_string="x", new_string="y")]},
    result("a", "Shell", "Exit code: 1\nFAIL", failed=True),
]
more = first + [
    result("b", "StrReplace", {"ok": True}),
    {"role": "assistant", "content": [text("The total now rounds half up.")]},
]
compacted = [
    first[0],
    {"role": "user", "content": "What was said so far. " * 100, "providerOptions": {"grok": {"isSummary": True}}},
    {"role": "user", "content": "<user_query>And the tax?</user_query>"},
    {"role": "assistant", "content": "Also?"},
    {"role": "user", "content": "yes"},
    {"role": "assistant", "content": "Now?"},
    {"role": "user", "content": "yes"},
]


def varint(n):
    b = b""
    while n > 127:
        b, n = b + bytes([n & 127 | 128]), n >> 7
    return b + bytes([n])


def field(number, data):
    return varint(number << 3 | 2) + varint(len(data)) + data


def make(name, messages):
    d = out / name
    d.mkdir(parents=True, exist_ok=True)
    (d / "session.sqlite").unlink(missing_ok=True)
    db = sqlite3.connect(d / "session.sqlite")
    db.execute("PRAGMA page_size=1024")
    db.execute("CREATE TABLE ItemTable (key TEXT UNIQUE ON CONFLICT REPLACE, value BLOB)")
    db.execute("CREATE TABLE cursorDiskKV (key TEXT UNIQUE ON CONFLICT REPLACE, value BLOB)")

    def put(data):
        h = hashlib.sha256(data)
        db.execute("INSERT INTO cursorDiskKV VALUES (?, ?)", ("agentKv:blob:" + h.hexdigest(), data))
        return h.digest()

    # The root: the messages, a turn in a form of its own, and fields that name no blob.
    root = b"".join(field(1, put(json.dumps(m, ensure_ascii=False).encode())) for m in messages)
    root += varint(3 << 3) + varint(1234) + field(8, put(field(1, b"a turn"))) + field(9, b"file:///work/calc") + field(12, b"\xff" * 32) + field(13, put(json.dumps(messages[-1]).encode()))
    root = put(root)
    db.execute("INSERT INTO cursorDiskKV VALUES ('agentHost:prompt:1', '{}')")
    db.commit()
    db.close()
    (d / "meta.json").write_text(json.dumps({"title": "Calc", "origin": "host-native", "latestRootBlobIdHex": root.hex()}) + "\n")


make("first", first)
make("more", more)
make("compacted", compacted)
