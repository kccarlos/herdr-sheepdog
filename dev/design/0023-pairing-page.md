# 0023. The pairing code opens a page on sheepdog.top first

Design record · Proposed on 2026-12-23, no code yet; changed after a first security review · Code claims checked against main at 9dbc9681b and #1290; what is not proved says so

The QR code opens `https://sheepdog.top/pair` instead of the computer's own address. There the person picks the app or this browser, before any certificate warning. When it is built, this changes [0008-security.md](0008-security.md): the threat model in section 1 gains the website, and 4.1 and 4.1.2 the new address and choice.

## 1. In short

1. **One code for everything.** The camera opens the page. The scanners in the app and in the web app read the same code without opening it: nothing changes there.
2. **It adds a trust we do not have today.** The code's secret passes through a page of ours, in the phone. The page sends it nowhere, but whoever can change the page could.
3. **The page is one static file** that asks nothing of the network and leads only to private addresses.
4. **The direct code stays**, for a phone without internet, a site that is down, or a person who does not want our page in between.
5. **Verdict: worth it, by a small margin** (section 6).

## 2. What the person sees

On an iPhone or iPad:

> **Pair with "Studio Mac"**
> 192.168.1.20 · only on the same Wi-Fi
> Go on only if this code is on **your own computer's screen** right now. Never from a link somebody sent you.
>
> **Get the app** – from TestFlight. Then come back here.
> **I have the app** – opens it with today's `sheepdog://pair` link; the app asks before it pairs.
> **Use this browser** – "Your browser will warn you once, because your computer made its own certificate. That is expected at *192.168.1.20*." With the steps for this browser, then **Go on**.

- Android and computers get only **Use this browser**.
- With a real Tailscale certificate the page does not speak of a warning. With a Tailscale address it says that the phone needs Tailscale, switched on.
- After **Go on**, `/voice` on the computer pairs at once, without asking the same choice again.
- The code works for 10 minutes. After that the page says to show a new one.

## 3. The link

```
https://sheepdog.top/pair#pair=1&d=…&n=…&k=…&e=…&u=…&u=…&b=192.168.1.20:7777
```

- The part before `#` changes, and `b` is new: the address the browser goes to, as #1290 or the person picks it, Wi-Fi or Tailscale. A link with `b` also tells `/voice` that the choice was made.
- **Which `b` is allowed.** It is parsed into host and port, and the target is built from those parts, never from the text. The host is a plain IPv4 address in 10/8, 172.16/12, 192.168/16 or Tailscale's 100.64/10, or an ASCII `*.ts.net` name. A `*.ts.net` name on port 443, 8443 or 10000 is refused: only there can Tailscale Funnel open a computer to the internet.
- The computer and the page use the same rule, tested with one shared list. For any other address, such as a public name in `web.advertise`, the computer shows the direct link.
- **The direct link**, `https://192.168.1.20:7777/voice#pair=1&…`, comes with a flag of its own, `sheepdog pair --direct`, and with "Phone without internet?" under the code on the setup page. The link printed for pasting is always the direct one. `--browser lan` and `tailscale` go on choosing the address, for either link.
- A typical link grows from 194 to 210 characters. That fits the same QR size, but a longer computer name makes it one step larger: check the panel's popup.

## 4. How the code stays out of servers, logs and history

| Where it could end up | What keeps it out |
|---|---|
| The request and GitHub's logs | browsers do not send what follows `#`. GitHub sees the visitor's IP address, as on every page of the site; [privacy.md](../../docs/privacy.md) has to say so |
| `Referer` | never holds the fragment; `no-referrer` hides the page too |
| The address bar and history | the page first reads the fragment and removes it (`history.replaceState`), also when a second link opens in the same tab (`hashchange`). **Not proved:** a browser may note the first address before that, and one that syncs history may send it to its maker. The same holds for today's link |
| Storage | this tab only (`sessionStorage`), for 10 minutes, as `web/voice/gate.js` does today: iOS may drop the page while the person gets the app, and "Go back" on the certificate warning must not lose it. A newly scanned link replaces the kept one, and an expired one is deleted when found. No cookie, no service worker |
| Other scripts | none: one file with its own style and script inside, not the site's layout or `app.js` |

**Content policy.** `default-src 'none'`, the hashes of the one script and one style, `img-src data:`, `base-uri 'none'`, `form-action 'none'`. GitHub Pages lets us set no headers, so it is a `<meta>` tag. It stops our own mistakes from loading or sending something. **It does not stop someone who can change the page.**

## 5. What can go wrong

### Somebody changes the page

**Who can:** whoever takes over our GitHub or Cloudflare account or the domain, **and anybody, or any token, that can push to `main` and start a site deploy**, including those our agents work with. Nobody has to approve either. An installed computer goes on showing the link, so a change reaches people who installed long ago, within minutes.

**What they could do**

1. **Take the code.** Whoever uses it first is a paired device: it reads the agents' work, answers their questions and, if the shell switch is on, has a shell. But it must also **reach the computer**: from the same Wi-Fi or tailnet, or because the user's router opens it to the internet.
2. **Send the person to another computer** with the right name on it, which then hears and reads what the person tells it.

**What limits it**

| Limit | How much it helps |
|---|---|
| Same network | the strongest: somebody far away gets nothing, unless the computer is open to the internet |
| Works once, for 10 minutes | the real phone then hears "already used", and the computer names the device that paired. A program is fast enough, though |
| New-device message | goes to the **other** paired devices, so nobody gets it for the first one |
| The scanners and the direct code | never touch the page |

The website already gives people their install command, so a changed site can already hurt new users, and worse. New is that it reaches the others.

**Before the first release with this page**

- **Accounts:** verify the domain for GitHub Pages, DNSSEC, a CAA record (on 2026-12-23 the last two were not set, and GitHub's API showed no verified domain); automatic renewal and a registrar lock for the domain; passkeys or hardware keys for GitHub, Cloudflare and the registrar.
- **The deploy, one of two:** a required reviewer on the `github-pages` environment, or the risk accepted here in writing. A reviewer costs one click for every site deploy, also at each release, and does not stop a token that acts as the owner: it could approve too. This record proposes to accept it.

**There is no end and no off switch.** Computers show the link until they are updated, so the domain must stay ours for as long, and to stop using the page takes a release.

### A made-up link to our page

Anybody can write such a link, with their own computer's address and the name "Studio Mac".

- **Nothing of the victim's computer is in it:** it holds the sender's code. The danger is talking to somebody else's computer.
- **In the browser only private addresses work; in the app, the question protects the person.** So the page is no springboard to other websites. What is left is a computer on the same Wi-Fi or tailnet.
- **The name is only what the link says.** The page shows it in quotes, as plain text, at most 60 characters, without control or direction marks, always with the address. Only the person can know whose computer it is, by looking at the screen the code is on. Hence the sentence above the buttons.
- **The app** asks before it pairs. For a link from outside, its question shows every address and marks the public ones, and a link with a new security key does not replace a computer the app already knows (#1298). **Still to do:** in demo mode the app ignores a pairing link; it should say why nothing happens.

### No internet, or the site is down

The camera shows the browser's error page. So the words beside the code say beforehand: "Phone without internet? Scan it in the app, or show the direct code." The scanners and the direct code need no internet.

### Other platforms and versions

- **Android, Chrome:** an ordinary link to the computer. Chrome's permission for local addresses is described for requests and frames, not for a page the person opens; **not proved** on a phone.
- **Older apps** read the new code in their scanner, and **I have the app** works. **Older computers** show the direct link, which the new app reads. No code is written for either. **Self-built apps** work like ours.
- **Herdr panel, layout and `/debug`** draw what the computer gives them.

## 6. The smallest version, and is it worth it?

| Part | Lines, about |
|---|---|
| The page: words, style, script | 150 |
| Site build: policy hashes, `/pair` without menu, sitemap or index | 30 |
| Computer: the link, the address rule, `--direct`, `GET /api/pair` | 80 |
| Setup page and `/voice` | 30 |
| **Code** | **290** |
| Tests | 190 |
| User docs, privacy page, contract, 0008 | 60 |

**Order:** the page first, by a manual site deploy; then the computer. A release deploys the site only after itself, which would be too late for the page.

**Later, only if the extra tap annoys app owners:** a Universal Link, so that the camera opens the app without the page.

**For it.** Without the app, the camera leads to a certificate warning before anything of Sheepdog, only to say then that there is an app. **Against it.** The scanners never had the problem; since #1279 the words beside the code already explain the warning, and the page on the computer offers the same choice. In the browser way the warning still comes, only better announced. The price is the new trust, internet for the camera way, and one page that must never break.

| Alternative | Why not |
|---|---|
| **Keep today's page on the computer** | the safest, and no work. The warning still comes first. This is the answer if the owner does not want the new trust |
| **A second code for TestFlight beside the first** | about 40 lines and no new trust, but two codes, which the owner does not want |
| **A page that never gets the secret,** and a short code typed on the computer's page | the owner does not want digit codes |

**Recommendation:** build it, after the account work.

## 7. Test plan

- **Page, in node:** the fragment is gone before anything else runs, also after `hashchange`; the link is kept in this tab only and not after 10 minutes; no request is made; a name with markup or direction marks stays text.
- **The address rule, one list for page and computer:** user info, a path, a backslash, `%2e`, a trailing dot, `10.1`, leading zeros, a decimal address, IPv6, `192.168.1.20.example.com`, a public name, a missing or impossible port, a non-ASCII `.ts.net`, and `*.ts.net` on 443, 8443 and 10000 are all refused.
- **Computer, in Go:** an address outside the rule gives the direct link, and so does `--direct`; `--browser lan` does not; the link parses back.
- **Site build:** the policy's hashes match the file; `/pair` is not in the sitemap.
- **App:** the parser reads the new link.
- **Browser check** (`scan.sh`): from the built page to a paired `/voice`, with no request holding the code.
- **By hand, once:** iPhone with and without the app, also back from TestFlight and back from the warning; Android Chrome; airplane mode; the panel's popup.

Each test is seen failing with its fault put back.

## 8. What the owner decides

**May pairing with the phone's camera depend on our website?**

Whoever can change sheepdog.top could take the code of a person who is pairing at that moment, and get into that computer if they can also reach it (same Wi-Fi or Tailscale, or open to the internet). That is not only a thief of our accounts: every person and every agent that can push to `main` and start a site deploy can change the page, and nobody approves it. It lasts as long as computers in use show this code, and ending it takes a release. Scanning in the app and the direct code stay free of this.

*Recommended: yes, once the domain is secured as in section 5. A yes also accepts that pushing to `main` is enough.*
