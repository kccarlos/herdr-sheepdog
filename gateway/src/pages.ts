// The few pages a person sees. Every value that is not ours goes through esc.

export const esc = (s: string) => s.replace(/[&<>"']/g, (c) => "&#" + c.charCodeAt(0) + ";");

export function page(status: number, title: string, body: string, headers = new Headers()): Response {
  headers.set("Content-Type", "text/html; charset=utf-8");
  headers.set("Cache-Control", "no-store");
  headers.set("Referrer-Policy", "no-referrer");
  headers.set("X-Frame-Options", "DENY");
  // No form-action: Chrome would apply it to the redirect back to the assistant too.
  headers.set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'");
  return new Response(
    `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>${title} · Sheepdog</title>
<style>:root{color-scheme:light dark}body{font:1.1rem system-ui;max-width:34em;margin:2em auto;padding:0 1em}button{font:inherit;margin:.3em .3em .3em 0;padding:.4em 1em}.n{font-size:3rem;font-weight:700;margin:0}</style>
<h1>${title}</h1>${body}</html>`,
    { status, headers },
  );
}

/** Why a sign-in was refused, or how its request ended: what the person reads. */
export const REFUSED = {
  none: "Open Sheepdog, press Connect an assistant, then come back.",
  used: "This request was already used. If you still need it, open Sheepdog and press Connect an assistant.",
  declined: "Nothing was connected. To try again, open Sheepdog and press Connect an assistant.",
  link: "This link works once, for 15 minutes. Open Sheepdog and press Connect an assistant for a new one.",
  browser: "This sign-in was not started in this browser. In Sheepdog, press Signing in somewhere else, then press Connect in the assistant again.",
  again: "This page is too old, was loaded again, or the browser does not accept cookies. Allow cookies for this page, then start again in Sheepdog.",
  two: "Two sign-ins arrived, so we stopped. Start again, and only use a page you opened yourself. If it keeps happening, sign in from the browser that opened Sheepdog's link.",
  number: "The number was wrong three times. Start again in Sheepdog.",
  client: "This sign-in is not from the assistant you chose in Sheepdog, or that assistant has changed how it signs in and this gateway does not know the new way yet. Nothing was connected.",
  invalid: "This page has expired or was already used. Press Connect in the assistant again.",
  unreadable: "The assistant could not be checked just now. Start again in Sheepdog. If this stays, the assistant has changed how it signs in and this gateway does not know the new way yet.",
  blocked: "This connection was blocked by whoever runs this gateway.",
  pages: "This page was opened 10 times today. Wait a day, or start again in Sheepdog and sign in from the browser that opened its link.",
} as const;
export type Refusal = keyof typeof REFUSED;

/** Carries the reason to the Worker's log line, which takes it off. */
export const REASON = "Sheepdog-Reason";
export const refuse = (why: Refusal, status = 403) => page(status, "Not connected", `<p>${REFUSED[why]}</p>`, new Headers({ [REASON]: why }));

export function startPage(assistant: string, computer: string, goesOn: boolean): Response {
  const body = `<p>Do this in the browser where you use ${esc(assistant)}.</p><form method="post"><button>Continue${goesOn ? " to " + esc(assistant) : ""}</button></form>`;
  return page(200, `Connect ${esc(assistant)} to ${esc(computer)}`, body);
}

/** For an assistant without an install link. A field to select from, because our pages run no scripts. */
export function addressPage(assistant: string, address: string, where: string, headers: Headers): Response {
  const body = `<p>Copy this address:</p><p><input readonly aria-label="Address" value="${esc(address)}" style="font:inherit;width:100%;box-sizing:border-box"></p><p>${esc(where)}</p><p>If it asks for a name, type Sheepdog. Then sign in from there within 15 minutes, in this browser.</p>`;
  return page(200, `Add Sheepdog to ${esc(assistant)}`, body, headers);
}

/** With a number: the browser has not proven itself, so the person types the number in Sheepdog, and Continue waits for that. */
export function allowPage(assistant: string, computer: string, host: string, handle: string, headers: Headers, replaces: boolean, number?: string, early = false): Response {
  return page(
    200,
    `Connect ${esc(assistant)} to ${esc(computer)}?`,
    `${early ? "<p><strong>The number has not arrived from Sheepdog yet.</strong></p>" : ""}${number ? `<p>Type this number in Sheepdog on ${esc(computer)} and press Allow there:</p><p class="n">${number}</p><p>Then press Continue here.</p><p>Did someone send you this page? Press <strong>Not this one</strong>.</p>` : ""}<p>The answer goes to <strong>${esc(host)}</strong>.${replaces ? ` ${esc(assistant)} is connected already. This replaces that connection.` : ""}</p>
<form method="post"><input type="hidden" name="handle" value="${esc(handle)}">
<button name="decision" value="allow">${number ? "Continue" : "Allow"}</button><button name="decision" value="no">Not this one</button></form>`,
    headers,
  );
}
