# 0023. Pairing does not go through sheepdog.top

Design record · Decided against on 2026-12-23, not built · Code claims checked against main at 22ac71a3d; what is not proved says so

**The idea.** The pairing QR code would open `https://sheepdog.top/pair` instead of the computer's own address. There the person would pick the app or this browser, before any certificate warning, and then go on to the computer. The security reasoning below was reviewed twice; it is kept for the next time somebody has this idea.

## 1. The decision

**The phone's camera keeps opening the computer's own address**, as [0008-security.md](0008-security.md) section 4 describes.

- **Why not.** It is one more hop, and a new trust in our website, only to announce the browser's warning better: in the browser way the warning still comes. The page on the computer already offers the same choice, app or browser. A real certificate through Tailscale ([remote-access.md](../../docs/remote-access.md#a-real-certificate-for-browsers)) takes the warning away instead of explaining it.
- **When to look again.** If many people give up at the warning. Sheepdog counts nothing, so that would show in what people write to us.

## 2. What the page would have been

One static file on the website, with three buttons on an iPhone or iPad: **Get the app** (TestFlight), **I have the app** (today's `sheepdog://pair` link) and **Use this browser** (the steps for the warning, then on to the computer). Android and computers would get only the last.

```
https://sheepdog.top/pair#pair=1&d=…&n=…&k=…&e=…&u=…&u=…&b=192.168.1.20:7777
```

- Only the part before `#` would change, and `b` be added: the address the browser goes to. The scanners in the app and in the web app would read this code as they read today's.
- A direct code, `sheepdog pair --direct`, would stay for a phone without internet or a site that is down.
- About 290 lines of code, 190 of tests and 60 of docs.

## 3. How the code would stay out of servers, logs and history

| Where it could end up | What would keep it out |
|---|---|
| The request and GitHub's logs | browsers do not send what follows `#`. GitHub would see the visitor's IP address |
| `Referer` | never holds the fragment |
| The address bar and history | the page would first read the fragment and remove it (`history.replaceState`), also after `hashchange`. **Not proved:** a browser may note the first address before that, and one that syncs history may send it to its maker. The same holds for today's link |
| Storage | this tab only, for 10 minutes, as `web/voice/gate.js` does today |
| Other scripts | none: one file with its own style and script, and a strict content policy. GitHub Pages lets us set no headers, so that would be a `<meta>` tag. It stops our own mistakes, **not someone who can change the page** |

## 4. What could go wrong

### Somebody changes the page

Today the code never touches anything of ours. With the page it would, for everybody who pairs with the camera.

**Who could:** whoever takes over our GitHub or Cloudflare account or the domain, **and anybody, or any token, that can push to `main` and start a site deploy**. A required reviewer on the deploy would cost a click each time and not stop a token that acts as the owner.

**What they could do**

1. **Take the code.** Whoever uses it first is a paired device: it reads the agents' work, answers their questions and, if the shell switch is on, has a shell. But it must also **reach the computer**: from the same Wi-Fi or tailnet, or because the user's router opens it to the internet.
2. **Send the person to another computer** with the right name on it, which then hears and reads what the person tells it.

**What would limit it**

| Limit | How much it helps |
|---|---|
| Same network | the strongest: somebody far away gets nothing, unless the computer is open to the internet |
| Works once, for 10 minutes | the real phone then hears "already used", and the computer names the device that paired. A program is fast enough, though |
| New-device message | goes to the **other** paired devices, so nobody gets it for the first one |
| The scanners and the direct code | never touch the page |

**It would have no end and no off switch.** Installed computers would show the link until they are updated: the domain would have to stay ours for as long, and stopping would take a release. A changed site can already hurt new users, through the install command it shows; the page would add the people who installed long ago.

### A made-up link to the page

Anybody could write such a link, with their own computer's address and the name "Studio Mac". It would hold the sender's code and nothing of the victim's computer; the danger is talking to somebody else's computer.

- **The page would go only to private addresses:** 10/8, 172.16/12, 192.168/16, Tailscale's 100.64/10, and `*.ts.net` names except on ports 443, 8443 and 10000, the only ones Tailscale Funnel can open to the internet. The target would be built from a parsed host and port, never from the text. So it would be no springboard to other websites.
- **The name is only what the link says.** Only the person can know whose computer it is, by looking at the screen the code is on.
- **The app** asks before it pairs. For a link from outside, its question shows every address and marks the public ones, and a link with a new security key does not replace a computer the app already knows (#1298).

## 5. Other ways, if it comes up again

| Way | Note |
|---|---|
| **A second code for TestFlight beside the first** | about 40 lines and no new trust, but two codes, which the owner does not want |
| **A page that never gets the secret,** and a short code typed on the computer's page | no trust in the site, but the owner does not want digit codes |
| **A Universal Link,** so that the camera opens the installed app | needs Apple's association file on the website and a new entitlement. An IP address cannot have one, so it needs a code that opens our domain, and has the trust problem of section 4 |

If the page is ever built after all, the accounts come first: the domain verified for GitHub Pages, DNSSEC, a CAA record, automatic renewal and a registrar lock.
