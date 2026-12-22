// Makes a one-time link that starts a sign-in, with your own Wrangler login and no password:
//   node open-request.mjs <gateway url> [studio-7f3a|laptop-2c9e] [claude|claude-link|grok]
//   node open-request.mjs <gateway url> log        prints the step log instead
// Open the link in the browser that should connect. It works once, for 15 minutes.
// Needs `wrangler` on the PATH. Only the hash of the random id leaves this computer.
import { execFile } from "node:child_process";
import { createHash, randomBytes } from "node:crypto";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

export async function makeLink(base, kind, fields = {}, { minutes = 15, id = randomBytes(32).toString("hex") } = {}) {
  const key = kind + ":" + createHash("sha256").update(id).digest("hex");
  const value = JSON.stringify({ ...fields, expires: Date.now() + minutes * 60_000 });
  const where = new URL(base).hostname === "127.0.0.1" ? "--local" : "--remote";
  await promisify(execFile)("wrangler", ["kv", "key", "put", key, value, "--binding", "OAUTH_KV", where, "--ttl", "900"], { cwd: fileURLToPath(new URL(".", import.meta.url)) });
  return `${new URL(base).origin}/${kind}/${id}`;
}
export async function readLog(base) {
  const r = await fetch(await makeLink(base, "log"));
  if (!r.ok) throw new Error("the log is not ready: try again in a minute");
  return r.text();
}
if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const [base, computer = "studio-7f3a", assistant = "claude"] = process.argv.slice(2);
  console.log(computer === "log" ? await readLog(base) : await makeLink(base, "start", { computer, assistant }));
}
