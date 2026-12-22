# Remote access

**Reach sheepdog from your phone, at home or away, without opening it to the internet.**

By default sheepdog listens on `127.0.0.1`, which only this computer can
reach. Turning on **phone access** (the Phone row of `sheepdog setup`, or
`SHEEPDOG_WEB_BIND=0.0.0.0`) makes it reachable from your phone, encrypted
and for paired devices only.

## Pair a phone or a browser

Turn on phone access first: it is off by default, so nothing but the computer
itself can reach Sheepdog ([phone.md](phone.md#pair), step 1). Then show a
pairing code on the computer, on the setup page or with:

```sh
sheepdog pair
```

While phone access is off, `sheepdog pair` in a terminal asks whether to turn it
on. Enter means no. On a yes it restarts sheepdog, which ends a voice
conversation in progress, and shows the code.

Both ask what you will use on the phone:

| You choose | Works | How |
|---|---|---|
| **Sheepdog app** (iPhone, iPad) | On your Wi-Fi, and away with Tailscale | Scan the code in the app ([phone.md](phone.md#pair)) |
| **Phone's browser**, same Wi-Fi | Only on this Wi-Fi | Point the camera at the code and open the link |
| **Phone's browser**, anywhere with Tailscale | At home and away | The same, with Tailscale on the phone too |

- **A browser stays at the address the code opened.** To use it both ways,
  choose Tailscale. To change later, scan a new code with the other choice; the
  phone is then listed twice.
- **The browser warns you** about the certificate, because it is sheepdog's
  own. In Chrome: Advanced, then Proceed. In Safari: Show Details, then visit
  this website. In Firefox: Advanced, then Accept the Risk and Continue. [A Tailscale certificate](#a-real-certificate-for-browsers)
  removes the warning.
- **No Tailscale choice?** Tailscale is not running on this computer
  ([set it up](#away-from-home-tailscale)).
- **The browser on this computer, for `/factory`:** the page works without
  pairing until you answer, start, stop or change something. Then it asks for a
  code. On a Mac, choose **Pair browser…** in **Sheepdog.app**'s menu
  ([mac.md](mac.md#sheepdogapp)): it shows a short code for 5 minutes, which
  works only on this computer and needs no phone access. Anywhere, also on
  Linux, run `sheepdog pair` in a terminal and paste the link it prints (it
  asks to turn phone access on first).

Every code holds the computer's Tailscale address first (when Tailscale is
running), then its Wi-Fi/LAN address (a private 192.168.x, 10.x or
172.16-31.x address; VPN, proxy and container addresses are left out), and
the fingerprint of its certificate. With no Tailscale it holds the Wi-Fi
address only, so the phone must be on the same Wi-Fi.

The iPhone app tries every address and uses the first that answers with the
computer's certificate, and it remembers the winner separately for Wi-Fi and
for cellular. So with Tailscale on both, the phone uses the Wi-Fi address at
home and the Tailscale address away from home, and switches by itself
([phone.md](phone.md#how-the-app-finds-your-computer)).

**A code works once and expires after 10 minutes.** Showing a new one
replaces it. The setup page lists every paired device; if one is not
yours, revoke it there.

## Away from home: Tailscale

[Tailscale](https://tailscale.com) gives your computer and phone a private
network, with no router settings and no public address.

1. Install Tailscale on the computer and on the phone.
2. Sign into the **same account** on both.
3. Show a new code and scan it. The code now includes the computer's
   Tailscale address. (An old code does not.)

The setup page shows the computer's addresses in the Phone row, under **More**.

## Show screen away from home

**Show screen** in the iPhone and iPad app connects straight to the Mac's own
Screen Sharing, not through sheepdog, so it has its own network needs. TCP
5900 must reach the Mac. For High Performance, UDP 5900 to 5902 must reach it
too, and over Tailscale the path must be direct; otherwise the app switches to
Standard by itself, slower and with no Mac sound. At home on the same Wi-Fi it
needs nothing more. See [show-screen.md](show-screen.md).

## Through a router

A work computer that cannot run Tailscale can still be reached through a
router that does (OpenWrt, GL.iNet and the like):

- **Subnet routing** (the router shares your home network with the
  tailnet): nothing to do. The Wi-Fi address in the code works away from
  home.
- **A port forward** from the router's own address: the computer cannot
  know that address. Add it to `web.advertise` in
  [config.md](config.md) (for example `["100.101.1.1:7777"]`) and show
  a new code. A phone's browser opens it only when the computer has no such
  address of its own.

The app checks the computer by its certificate's fingerprint, never by
its address, so any path to the computer works.

## A real certificate for browsers

A browser on another computer shows a certificate warning the first time
it opens sheepdog, because the certificate is sheepdog's own. With
Tailscale on this computer you can avoid that: on the setup page, in the Phone row,
choose **Phone's browser** and **Anywhere, with Tailscale**, then turn on **Get rid of
the warning**, before you pair: a browser paired at the old address must scan again.
sheepdog then asks Tailscale
for a real certificate for this computer's Tailscale name
(`<machine>.<tailnet>.ts.net`), and the code for a browser with Tailscale opens
that name.

- **It is off by default, because the name becomes public:** every such
  certificate is logged in public certificate transparency logs, with
  this computer's name and your tailnet's name.
- It needs HTTPS certificates turned on for your tailnet (Tailscale admin
  console, DNS page). If they are off, the switch says so and stays off.
- The iPhone app does not need it and does not use it: it keeps checking
  sheepdog's own certificate by its fingerprint.

## Security

- **Everything off this computer is encrypted.** sheepdog serves TLS on its
  usual port with its own certificate, made on first start and valid for
  a year.
  Plain HTTP answers only this computer itself (`127.0.0.1`): the local
  setup, voice, debug and factory pages.
- **Each device has its own key.** The iPhone keeps it in the Secure
  Enclave, a browser in its own storage; it never leaves the device. There
  is no shared password: a photo of an old pairing code is worthless.
- **The setup page lists every paired device** with its last contact.
  **Revoke** cuts one off at once. **Disconnect all devices** cuts off every
  device; each scans a new code to come back. **Reset pairing** does that
  and also replaces the certificate, for when you suspect someone copied
  this computer's files.
- **Setup, debug and internal pages answer only this computer:** the setup
  page, `/debug`, the endpoints behind `sheepdog factory`, pairing codes and
  the herdr hooks. From a phone they answer `403`.
- **`/voice` and `/factory` open on any device that reaches the port, but show
  nothing until its browser is paired.** A paired browser can do there what the
  iPhone app can: answer asks, start and stop projects. A setting still changes
  only when you answer its **Save** card.
- **Never expose the port to the open internet:** no port forwarding to
  the internet, no public tunnel, no `0.0.0.0` on a machine with a public
  address.
- **A browser on a hostile network** cannot check the certificate the way
  the app does. On public Wi-Fi, pair browsers over Tailscale.

To turn phone access off, press **Turn phone access off** on the setup page, or
run `sheepdog setup --non-interactive --phone-access off`: the daemon returns to
loopback. Both ask the running daemon afterwards. If it still listens on your
network, they say so and why, usually a `SHEEPDOG_WEB_BIND` set where sheepdog is
started: remove it there and run `sheepdog restart`.

## The phone shell

The iPhone app can open a plain shell in a project folder ("Open shell
here" in an agent's ⋯ menu). **Shell from your phone** on the setup page
switches it for every paired device of this computer; it is on by default
and takes effect at once (`web.shell` in [config.md](config.md)).
Turned off, the app hides the shell, attachments and wrap-up commands;
agent windows, git changes and the read-only file browser still work
(with `.env`, `.ssh`, private keys and other sensitive filenames hidden in
code).

A reverse proxy on the computer itself (such as `tailscale serve` or `caddy`
forwarding to `127.0.0.1`) still requires a paired device: loopback requests
carrying `X-Forwarded-*` or `Forwarded` headers do not get automatic local
access, and `/setup`, `/debug`, the endpoints behind `sheepdog factory`
and pairing codes stay reachable only directly
at `http://127.0.0.1:7777` on the computer. Paired devices (`sds_` session
tickets and paired browsers) keep working through private proxies. Public
tunnels such as Tailscale Funnel are refused (`tailscale funnel reset`); never
put a public tunnel in front of sheepdog (see above).

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| The phone's browser cannot open the page | The phone is on another network, or Tailscale is off on it. Choose the other way on the setup page and scan again. |
| "This code was already used or has expired" | Codes work once, for 10 minutes. Show a new code and scan it. |
| App says "Scan the pairing code again" | The computer's certificate changed (sheepdog reinstalled, or Reset pairing) or this phone was revoked. Show a new code and scan it. If you did neither, do not continue on that network. |
| App says Offline at home | The computer's address changed or the daemon is down. `sheepdog status`; scan a new code. |
| Works at home, not away | Tailscale is not on both devices, or they use different accounts. Scan a fresh code after fixing. |
| The pairing code has no Tailscale address | Tailscale was not running when you paired. Start it, then show a new code. |
| The browser warns about the certificate | Expected: sheepdog makes its own certificate. Check you opened the address from the code. |
| `sheepdog status` shows `0 registered` phones | Normal until a phone has connected and allowed notifications. |
| `403` opening `/setup` from the phone | By design. Open `http://127.0.0.1:7777/setup` on the computer. |
| Corporate or guest Wi-Fi blocks it | These networks often isolate devices. Use Tailscale. |
| Show screen can't reach the Mac, or the picture can't get through | Show screen needs TCP 5900 to the Mac; High Performance also needs UDP 5900 to 5902 and, over Tailscale, a direct path, else the app uses Standard. Each error page in the app names its fix ([show-screen.md](show-screen.md#when-it-does-not-connect)). |

`sheepdog doctor` checks the bind and the port.
