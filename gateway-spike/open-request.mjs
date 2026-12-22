// Prints a one-time link that starts a sign-in without typing the password:
//   node open-request.mjs <gateway url> <password file> [studio-7f3a|laptop-2c9e] [claude|claude-link|grok]
// Open it in the browser that should connect. It works once, for 15 minutes.
import { readFileSync } from "node:fs";
const [base, file, computer = "studio-7f3a", assistant = "claude"] = process.argv.slice(2);
const body = new URLSearchParams({ password: readFileSync(file, "utf8").trim(), computer, assistant });
const r = await fetch(new URL("/new", base), { method: "POST", body });
if (!r.ok) { console.error("refused: " + r.status); process.exit(1); }
process.stdout.write(await r.text());
