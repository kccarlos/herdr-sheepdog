# 0003. Never resume a resumed Gemini Live session

Design record · Implemented · Not verified since 2026-11-25 (split out of the old design overview on 2026-12-17)

Decided 2026-10-04 (#139). The code is `internal/voice/gemini/handle.go`.

## Finding and decision

Daemon logs showed sharp drops in prompt tokens after a session resume.
A canary (`cmd/livecanary`, about 35 runs, eight spoken facts) found the
cause: **a resumption handle issued by a connection that was itself
resumed restores only that connection's own content.** The first resume
is lossless; the second and later ones lose everything inherited. The
"chain" arm with a turn after each resume recalled 0 of 8 facts in 9 of
9 runs. The logs fit: 7 of 7 first resumes kept their tokens (ratio 1.00
to 1.35); 23 later resumes had a median ratio of 0.73
([eval/reports/2026-10-04-live-resume-context.md](../eval/reports/2026-10-04-live-resume-context.md)).

The fix (#139): the daemon never resumes a resumed session. Each handle
carries the generation of the connection that issued it, and only a
generation-0 handle is used. Otherwise the daemon opens a fresh session
re-seeded from the recap, the last 8 briefings and the roster briefing.
On the bench scenario `resume-recall-twice`, both facts were recalled in
5 of 5 runs with the fix and 2 of 3 on main
([eval/reports/2026-10-04-live-resume-context.md](../eval/reports/2026-10-04-live-resume-context.md)). The same work
corrected the notes: the server sends a new handle after every completed
turn, not only after setup ([gemini-live.md](../reference/vendors/gemini-live.md),
§7).
