# 0023. The pairing code opens a page on sheepdog.top first

Design record · Proposed on 2026-12-23, no code yet; a security review comes first · Code claims checked against main at 9dbc9681b and #1290; what is not proved says so

The QR code opens `https://sheepdog.top/pair` instead of the computer's own address. There the person picks the app or this browser, before any certificate warning. When it is built, this replaces what [0008-security.md](0008-security.md) says in 4.1 about the link's address and in 4.1.2 about the choice.

## 1. In short

1. **One code, three outcomes.** Camera with the app installed: the app opens. Camera without it: the page. The app's own scanner: exactly as today.
2. **It adds a trust we do not have today.** The code's secret passes through a page of ours, in the phone. An honest page sends it nowhere; whoever takes over the site could make it leak.
3. **The page is one static file** that asks nothing of the network, stores nothing and leads only to private addresses.
4. **The direct code stays**, for a phone without internet, a site that is down, or a person who does not want our page in between.
5. **Verdict: worth it, by a small margin** (section 8), if the owner accepts point 2.

## 2. What the person sees

| Scans with | Has the app | Sees |
|---|---|---|
| the Sheepdog app | yes | no change: the app never opens the link, it reads what follows the `#` |
| the web app's scanner | – | no change, for the same reason |
| the phone's camera | yes | the app opens and asks "Pair with Studio Mac?" |
| the phone's camera | no | the page below |

The page, on an iPhone or iPad:

> **Pair with "Studio Mac"**
> 192.168.1.20 · on the same Wi-Fi only
> Go on only if this code is on **your own computer's screen** right now. Never from a link somebody sent you.
>
> **Get the app** – from TestFlight. Then scan the same code again.
> **I have the app** – opens it.
> **Use this browser** – "Your browser will warn you once, because your computer made its own certificate. That is expected at *192.168.1.20*." With the steps for this browser, then **Go on**.

- On Android and computers there is only **Use this browser**.
- With a real Tailscale certificate there is no warning, so the page does not speak of one. With a Tailscale address it says that the phone needs Tailscale, switched on.
- After **Go on**, `/voice` on the computer pairs at once and does not ask the same choice again.
- **Coming back from TestFlight** the page may be gone, and it keeps nothing. So it says beforehand to scan again. The code works for 10 minutes; after that the computer shows a new one.

**The app opens at once when it is installed.** iOS decides that before our page loads. Who has the app but wants the browser uses the direct code, or scans inside the web app.

## 3. The link

```
https://sheepdog.top/pair#pair=1&d=…&n=…&k=…&e=…&u=…&u=…&b=192.168.1.20:7777
```

- Only the part before `#` changes, and `b` is new: the address the browser goes to. It is the Wi-Fi or Tailscale address that #1290 or the person picks. `u` cannot say it: its order is the app's. A link with `b` also tells `/voice` that the choice was made.
- **The computer makes this link only if `b` is private:** 10/8, 172.16/12, 192.168/16, Tailscale's 100.64/10, or a `*.ts.net` name. For anything else (`web.advertise` with a public name) it shows the direct link. The page refuses every other `b` by the same rule; one shared list of examples tests both sides.
- **The direct link**, `https://192.168.1.20:7777/voice#pair=1&…`, stays: `sheepdog pair --browser lan` or `tailscale`, the link printed for pasting, and "Phone without internet?" under the code on the setup page. Both links carry the same one-time code.
- A typical link grows from 194 to 210 characters. That still fits the same QR size (213 at our error correction), but a longer computer name makes it one step larger: check the panel's small popup.

## 4. How the code stays out of servers, logs and history

| Where it could end up | What keeps it out |
|---|---|
| The request, GitHub's logs | browsers do not send what follows `#`. GitHub does see the visitor's IP address, as on every page of the site; [privacy.md](../../docs/privacy.md) has to say so |
| `Referer` | never holds the fragment; `no-referrer` and `rel="noreferrer"` hide the page too |
| The address bar and history | the page's first act is to read the fragment and remove it (`history.replaceState`), as `/voice` does. **Not proved:** a browser may note the first address before the script runs, and one that syncs history may send it to its maker. The same holds for today's link |
| Storage | none: no cookie, no `sessionStorage`, no service worker |
| Other scripts | none: one file with its own style and script inside, not the site's layout or `app.js` |
| The app's log | `SessionViewModel.open(url:)` logs a link it cannot read, in full and public. **Must change** to leave out what follows the `#` |

**Content policy.** `default-src 'none'`, the hashes of the one script and one style, `img-src data:`, `base-uri 'none'`, `form-action 'none'`. The site is on GitHub Pages, which lets us set no response headers, so the policy is a `<meta>` tag. That tag cannot forbid framing; the page shows nothing when it is framed. The policy stops a mistake of ours from loading or sending something. **It does not stop someone who controls the site**, who would just change it.

## 5. What can go wrong

### Someone takes over the site or its DNS

This means our GitHub account, the repository's deploy, the Cloudflare account or the registrar. **Today the code never touches anything of ours; that ends for everyone who scans with a camera and gets the page.** The changed page could:

1. **Steal the code.** Whoever uses it first is a paired device: it reads the agents' work, answers their questions and, if the shell switch is on, has a shell. They must also **reach the computer**: be on the same Wi-Fi or tailnet, or find it opened to the internet by the user's router.
2. **Send the person to a different computer,** with the right name on it. They get nothing from the real computer, but hear and read what the person tells the false one.
3. **Turn off opening the app from the camera,** by changing Apple's association file. Then people with the app see the false page too.

What limits it, honestly:

| Limit | How much it helps |
|---|---|
| Works once | the real phone then hears "already used", and the computer names the device that paired. But "already used" also happens innocently |
| 10 minutes | enough for a program; a person who goes to TestFlight leaves the code open for most of that time |
| Same network | the strongest limit: an attacker far away gets nothing, **unless** the computer is reachable from the internet |
| New-device message | goes to the **other** paired devices, so nobody gets it for the first one, which is when this page is used most |
| The app's scanner and the direct code | never touch the page |

The site already tells people which install command to run, so a takeover already hurts new users, and worse. What is new: it reaches people who installed long ago and pair another device.

**To do in the accounts before the first release with this page** (checked on 2026-12-23: DNSSEC and CAA are not set, and GitHub's API shows no verified domain): verify the domain for GitHub Pages, so that no other account can claim it; DNSSEC; a CAA record. Also passkeys or hardware keys for GitHub, Cloudflare and the registrar (not checked).

### A made-up link to our page

Anybody can write `https://sheepdog.top/pair#…` with their own address and the name "Studio Mac". It looks better than a link to a bare IP address, because it is our name.

- **Nothing of the victim's computer is at risk:** the link holds the attacker's code, not the victim's. The danger is a person who talks to, or types into, somebody else's computer.
- **Only private addresses** work, so the page is no springboard to any website. **What is left:** the attacker's own network, and `*.ts.net` names, which Tailscale Funnel can open to the internet. We cannot tell those apart, and leaving out `*.ts.net` would lose the one way without a warning.
- **The name is only what the link says.** The page puts it in quotes, as plain text, at most 60 characters, without control or direction marks, and always with the address. No page can prove whose computer it is; only the person can, by looking at the screen the code is on. Hence the sentence above the buttons.
- **The app never pairs by itself.** A link opens the question "Pair with …?", as `sheepdog://` links do today. That question must show the address too; today it shows only the name.

### Private addresses in the link

The link names the computer, its private addresses and its id. That is so today, too. They stay in the fragment and reach no server. A photo of the code shows them, as before.

### No internet, or the site is down

The camera shows the browser's error page, which we cannot change. So the words beside the code say it beforehand: "Phone without internet? Scan it in the app, or show the direct code." Both scanners and the direct code need no internet.

## 6. Platforms

| Case | What happens |
|---|---|
| **Android, Chrome** | the page, then the computer by an ordinary link. Chrome's new permission for local addresses is described for requests and frames, not for a page the person opens; **not proved** on a phone, test it |
| **iPhone with Chrome as its browser** | the camera should still open the app; **not proved** |
| **An older app** | its scanner reads the new code (it takes any `https://` link with our fragment). Its camera way shows the page, where **I have the app** works. No code is written for this |
| **An older computer** | shows the direct link; the new app reads it |
| **A self-built app** | cannot open from the camera: the association file names our team only. Its scanner and **I have the app** work. The new entitlement needs a line in [ios/README.md](../../ios/README.md), next to the push one |
| **Mac app, Herdr panel and layout, `/debug`** | show the new code without a change of their own, since they draw what the computer gives them |

## 7. The smallest version

**What the site must serve**

- `/pair`, from `pair.html`: GitHub Pages answers it without a redirect (checked with another page). With `noindex`, and in no menu or sitemap.
- `/.well-known/apple-app-site-association`, no redirect: our app id and the path `/pair`. **Today's deploy would leave it out without a word:** `upload-pages-artifact` v4 skips names that begin with a dot. Version 5 has `include-hidden-files`. GitHub sends the file with a general content type; Apple's page asks for none, but that Apple's servers take it is **not proved**.

**Order.** Apple fetches the file within 24 hours, and phones look again about once a week. So: (1) publish page and file by a manual site deploy, (2) check that Apple's copy is there and a test build opens from the camera, (3) then release computer and app together. Later, the site must keep serving `/pair` for as long as computers show it.

| Part | Lines, about |
|---|---|
| The page: words, style, script | 140 |
| Site build and deploy: policy hashes, association file, artifact version | 50 |
| Computer: the link, the private-address rule, `direct` on `GET /api/pair`, `sheepdog pair` | 80 |
| Setup page: the line and its switch | 25 |
| `/voice`: no second choice after the page | 10 |
| App: entitlement, address in the question, log line | 15 |
| **Code** | **320** |
| Tests | 220 |
| User docs, privacy page, contract | 60 |

**Not in it:** a setting to turn the page off for good, an App Clip, translations, a page of one's own for self-hosters, counting visits.

**Test plan**

- **Page, in node:** the fragment is gone before anything else runs; no storage and no request; every `b` outside the rule is refused (user info, a path, `192.168.1.20.example.com`, a decimal IP, IPv6, a public name); a name with markup or direction marks stays text; framed, it shows nothing.
- **Site build:** the policy's hashes match the file; the association file is in the artifact; `/pair` is not in the sitemap.
- **Computer, in Go:** the same example list; a public `b` gives the direct link; `--browser` and `direct` too; the link parses back.
- **App:** the parser reads the new link; an `https` link ends in the question, never in a pairing; an unreadable link is not logged with its fragment.
- **Browser check** (`scan.sh`): the built page on a local address, through to a paired `/voice`, with every request recorded and none holding the code.
- **By hand, once:** iPhone with and without the app, Safari and Chrome; Android Chrome; airplane mode; a self-built app; the panel's small popup.

Each test is seen failing with its fault put back.

## 8. Is it worth it?

**For it.** A person without the app who points the camera at the code meets a certificate warning before anything of Sheepdog, only to learn that there is an app to get. That is the first minute for most iPhone users. And today an installed app cannot open from the camera at all, because an IP address cannot have a Universal Link.

**Against it.** The app's scanner never had the problem. Since #1279 the words beside the code already explain the warning and the page on the computer offers the same choice. In the browser way the warning still comes; it is only announced better. The price is a new trust, internet needed for the usual camera way, a release order to keep, and one more page that must never break.

| Alternative | Why not |
|---|---|
| **Keep today's page on the computer** | the safest, and no work. The warning still comes first. This is the answer if the owner does not want the new trust |
| **Put "Get the app" next to the code** (a TestFlight link and its own code on the setup page and in the terminal) | about 40 lines, no new trust, solves most of the first minute. But two codes, which the owner does not want, and the camera still does not open the app |
| **A page that never gets the secret** (the person types a short code on the computer's page) | the safest page, but typing, and the owner does not want digit codes. The app's scanner needs the secret in the same QR code |
| **Our own Worker, or `pair.sheepdog.top`** | real headers and an origin apart from the website. One more thing to run, and the same power for whoever takes over the DNS. Take it if the reviewer finds the `<meta>` policy too weak |

**Recommendation:** build it, with the direct code and the account work of section 5 in the same release. Without those two, keep today's page.

## 9. What the owner decides

1. **Is it all right that pairing with the camera now depends on our website being ours?** If somebody took over sheepdog.top, they could take the pairing code of people who are pairing at that moment, and get into those computers they can reach (same Wi-Fi or Tailscale, or open to the internet). The app's own scanner stays free of this. *Recommended: yes, once the domain is secured as in section 5.*
2. **With the app installed, may the camera always open the app, without asking "app or browser"?** iOS does it before our page can ask. Who wants the browser then uses the direct code. *Recommended: yes.*
