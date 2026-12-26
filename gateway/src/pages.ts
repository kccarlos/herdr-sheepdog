// The few pages a person sees. Every value that is not ours goes through esc.
import WORDMARK from "../../web/static/wordmark.svg";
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
<p class="mark">${LOGO}${WORDMARK}</p><main>${top}<h1>${title}</h1>${body}</main></html>`,
    { status, headers },
  );
}

/** Who asks, Sheepdog between them, and which computer. The title says the same in words. */
const way = (assistant: string, computer: string) => `<div class="way" aria-hidden="true"><span>${esc(assistant)}</span><i></i>${LOGO}<i></i><span>${esc(computer)}</span></div>`;

/** The short form of what web/static/assistants.js says before a sign-in is opened: change both together. */
const GIVES = `<dl><div><dt>Gets</dt><dd>The names of this computer, your folders, agents and factory projects, their state and since when, what kind of thing waits for you, and whether a factory project runs in a folder. For a plan it sent, also how far it is: after you start it, the agent's state, or each task's title, step and pull request link.</dd></div>
<div><dt>Can</dt><dd>Send you a plan, and the files the plan lists. It waits in Sheepdog until you press Start or Decline.</dd></div>
<div><dt>Never</dt><dd>Your screens, commands or questions.</dd></div>
<div><dt>Cannot</dt><dd>Start, approve or answer anything.</dd></div>
<div><dt>On the way</dt><dd>It passes through this gateway, which reads it in passing and stores no questions, answers, plans or files. Its code is open source.</dd></div></dl>`;

// The row of the setup page.
const START = "start in Sheepdog, under AI personal assistants.";

/** Why a sign-in was refused, or how its request ended: what the person reads. */
export const REFUSED = {
  none: "To connect, " + START,
  used: "This request was already used. If you still need it, " + START,
  declined: "Nothing was connected. To try again, " + START,
  link: "This link works once, for 15 minutes. For a new one, " + START,
  browser: "This sign-in was not started in this browser. Start again in Sheepdog, and open its link here, in the browser where you are signed in to your AI personal assistant. Did you do that already? Then allow cookies for this page first.",
  client: "This sign-in is not from the AI personal assistant you chose in Sheepdog, or it has changed how it signs in and this gateway does not know the new way yet. Nothing was connected.",
  id: "Muse sent another Client ID than ours. Connect again in Muse and type sheepdog as the Client ID. Nothing was connected.",
  invalid: "This page has expired or was already used. Press Connect in your AI personal assistant again.",
  unreadable: "Your AI personal assistant could not be checked just now. Start again in Sheepdog. If this stays, it has changed how it signs in and this gateway does not know the new way yet.",
} as const;
export type Refusal = keyof typeof REFUSED;

const TITLE: Record<Refusal, string> = {
  none: "No sign-in is open",
  used: "This sign-in is finished",
  declined: "You pressed “Not this one”",
  link: "This link has ended",
  browser: "Open Sheepdog’s link here",
  client: "We don’t know this sign-in",
  id: "Check the Client ID",
  invalid: "Press Connect once more",
  unreadable: "We could not check who asks",
};

/** For programs. */
export const text = (status: number, s: string) => new Response(s + "\n", { status });

/** Carries the reason to the Worker's log line, which takes it off. */
export const REASON = "Sheepdog-Reason";
export const refuse = (why: Refusal, status = 403) => page(status, TITLE[why], `<p class="c">${REFUSED[why]}</p>`, new Headers({ [REASON]: why }));

export function startPage(assistant: string, computer: string, goesOn: boolean): Response {
  // Claude shows no form to someone at this limit, and says nothing. The link is used up by then.
  const limit = assistant === "Claude" ? '<p class="c">No form opens in Claude? Claude Free allows one custom connector. Remove the old one under Plugins, then get a new link from Sheepdog.</p>' : "";
  const body = `<p class="c">Do this in the browser where you use ${esc(assistant)}.${goesOn ? "" : " If you use the app, take your default browser."}</p>${limit}<p class="need">Go on only if you opened this from Sheepdog just now. Did someone else send you this link? Close this page.</p><form method="post"><button>Continue${goesOn ? " to " + esc(assistant) : ""}</button></form>`;
  return page(200, `Connect ${esc(assistant)} to ${esc(computer)}`, body, undefined, way(assistant, computer));
}

/** What to do, and what to copy for it. */
export type Step = [text: string, copy?: string];

export const SIGN_IN: Step = ["Sign in from there within 15 minutes. The sign-in page must open in this browser."];

/** For an assistant without an install link. One press selects all there is to copy, because our pages run no scripts. */
export function addressPage(assistant: string, computer: string, steps: Step[], headers: Headers): Response {
  const body = `<ol>${steps.map(([text, copy]) => `<li>${esc(text)}${copy ? `<code>${esc(copy)}</code>` : ""}</li>`).join("")}</ol>`;
  return page(200, `Add Sheepdog to ${esc(assistant)}`, body, headers, way(assistant, computer));
}

export function allowPage(assistant: string, computer: string, host: string, handle: string, headers: Headers, replaces: boolean, after = ""): Response {
  return page(
    200,
    `Connect ${esc(assistant)} to ${esc(computer)}?`,
    `${GIVES}<p class="c">The answer goes to <strong>${esc(host)}</strong>.${replaces ? ` ${esc(assistant)} is connected already. This replaces that connection.` : ""}</p><p class="need">Go on only if you added this connector yourself, with the address from Sheepdog.</p>${after && `<p class="c">${esc(after)}</p>`}
<form method="post"><input type="hidden" name="handle" value="${esc(handle)}">
<button name="decision" value="allow">Allow</button><button name="decision" value="no">Not this one</button></form>`,
    headers,
    way(assistant, computer),
  );
}
