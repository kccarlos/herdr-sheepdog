// The few pages a person sees. Every value that is not ours goes through esc.
import { DOG, LOGO, STYLE } from "./look";

export const esc = (s: string) => s.replace(/[&<>"']/g, (c) => "&#" + c.charCodeAt(0) + ";");

/** top: what stands above the title. A refusal has the dog that asks. */
export function page(status: number, title: string, body: string, headers = new Headers(), top = DOG): Response {
  headers.set("Content-Type", "text/html; charset=utf-8");
  headers.set("Cache-Control", "no-store");
  headers.set("Referrer-Policy", "no-referrer");
  headers.set("X-Frame-Options", "DENY");
  // Pictures only from inside the page itself (data:), so nothing is loaded from anywhere.
  // No form-action: Chrome would apply it to the redirect back to the assistant too.
  headers.set("Content-Security-Policy", "default-src 'none'; img-src data:; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'");
  return new Response(
    `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>${title} · Sheepdog</title>
<style>${STYLE}</style>
<p class="mark">sheepdog</p><main>${top}<h1>${title}</h1>${body}</main></html>`,
    { status, headers },
  );
}

/** Who asks, Sheepdog between them, and which computer. The title says the same in words. */
const way = (assistant: string, computer: string) => `<div class="way" aria-hidden="true"><span>${esc(assistant)}</span><i></i>${LOGO}<i></i><span>${esc(computer)}</span></div>`;

/** The short form of what web/static/assistants.js says before a sign-in is opened: change both together. */
const GIVES = `<dl><div><dt>Gets</dt><dd>The names of this computer, your folders, agents and factory projects, their state and since when, what kind of thing waits for you, and whether a factory project runs in a folder. For a plan it sent, also how far it is: after you start it, the agent's state, or each task's title, step and pull request link.</dd></div>
<div><dt>Can</dt><dd>Send you a plan. It waits in Sheepdog until you press Start or Decline.</dd></div>
<div><dt>Never</dt><dd>Your screens, commands or questions.</dd></div>
<div><dt>Cannot</dt><dd>Start, approve or answer anything.</dd></div>
<div><dt>On the way</dt><dd>It passes through this gateway. Whoever runs it can read it.</dd></div></dl>`;

// The row of the setup page.
const START = "start in Sheepdog, under AI personal assistants.";

/** Why a sign-in was refused, or how its request ended: what the person reads. */
export const REFUSED = {
  none: "To connect, " + START,
  used: "This request was already used. If you still need it, " + START,
  declined: "Nothing was connected. To try again, " + START,
  link: "This link works once, for 15 minutes. For a new one, " + START,
  browser: "This sign-in was not started in this browser. Start again in Sheepdog, and open its link in this browser.",
  again: "This page is too old, was loaded again, or the browser does not accept cookies. Allow cookies for this page, then start again in Sheepdog.",
  two: "Two sign-ins arrived, so we stopped. Start again, and only use a page you opened yourself. If it keeps happening, sign in from the browser that opened Sheepdog's link.",
  number: "The number was wrong three times. Start again in Sheepdog.",
  client: "This sign-in is not from the AI personal assistant you chose in Sheepdog, or it has changed how it signs in and this gateway does not know the new way yet. Nothing was connected.",
  id: "Muse sent another Client ID than ours. Connect again in Muse and type sheepdog as the Client ID. Nothing was connected.",
  invalid: "This page has expired or was already used. Press Connect in your AI personal assistant again.",
  unreadable: "Your AI personal assistant could not be checked just now. Start again in Sheepdog. If this stays, it has changed how it signs in and this gateway does not know the new way yet.",
  blocked: "This connection was blocked by whoever runs this gateway.",
  pages: "This page was opened 10 times today. Wait a day, or start again in Sheepdog and sign in from the browser that opened its link.",
} as const;
export type Refusal = keyof typeof REFUSED;

const TITLE: Record<Refusal, string> = {
  none: "No sign-in is open",
  used: "This sign-in is finished",
  declined: "You pressed “Not this one”",
  link: "This link has ended",
  browser: "Not the same browser",
  again: "This page no longer works",
  two: "We stopped, to be safe",
  number: "That was not the number",
  client: "We don’t know this sign-in",
  id: "Check the Client ID",
  invalid: "Press Connect once more",
  unreadable: "We could not check who asks",
  blocked: "This connection is blocked",
  pages: "Opened too often today",
};

/** Carries the reason to the Worker's log line, which takes it off. */
export const REASON = "Sheepdog-Reason";
export const refuse = (why: Refusal, status = 403) => page(status, TITLE[why], `<p class="c">${REFUSED[why]}</p>`, new Headers({ [REASON]: why }));

export function startPage(assistant: string, computer: string, goesOn: boolean): Response {
  const body = `<p class="c">Do this in the browser where you use ${esc(assistant)}.${goesOn ? "" : " If you use the app, take your default browser."}</p><p class="need">Go on only if you opened this from Sheepdog just now. Did someone else send you this link? Close this page.</p><form method="post"><button>Continue${goesOn ? " to " + esc(assistant) : ""}</button></form>`;
  return page(200, `Connect ${esc(assistant)} to ${esc(computer)}`, body, undefined, way(assistant, computer));
}

/** What to do, and what to copy for it. */
export type Step = [text: string, copy?: string];

/** For an assistant without an install link. One press selects all there is to copy, because our pages run no scripts. */
export function addressPage(assistant: string, computer: string, steps: Step[], headers: Headers): Response {
  const all: Step[] = [...steps, ["Sign in from there within 15 minutes. The sign-in page must open in this browser."]];
  const body = `<ol>${all.map(([text, copy]) => `<li>${esc(text)}${copy ? `<code>${esc(copy)}</code>` : ""}</li>`).join("")}</ol>`;
  return page(200, `Add Sheepdog to ${esc(assistant)}`, body, headers, way(assistant, computer));
}

/** With a number: the browser has not proven itself, so the person types the number in Sheepdog, and Continue waits for that. */
export function allowPage(assistant: string, computer: string, host: string, handle: string, headers: Headers, replaces: boolean, number?: string, early = false): Response {
  return page(
    200,
    `Connect ${esc(assistant)} to ${esc(computer)}?`,
    `${early ? '<p class="need" role="alert"><strong>The number has not arrived from Sheepdog yet.</strong></p>' : ""}${number ? `<ol><li>Type this number in Sheepdog on ${esc(computer)} and press Allow there:<p class="n">${number}</p></li><li>Then press Continue here.</li></ol><p class="need">Did someone send you this page? Press <strong>Not this one</strong>.</p><details><summary>What ${esc(assistant)} gets</summary>${GIVES}</details>` : GIVES}<p class="c">The answer goes to <strong>${esc(host)}</strong>.${replaces ? ` ${esc(assistant)} is connected already. This replaces that connection.` : ""}</p><p class="need">Go on only if you added this connector yourself, with the address from Sheepdog.</p>
<form method="post"><input type="hidden" name="handle" value="${esc(handle)}">
<button name="decision" value="allow">${number ? "Continue" : "Allow"}</button><button name="decision" value="no">Not this one</button></form>`,
    headers,
    way(assistant, computer),
  );
}
