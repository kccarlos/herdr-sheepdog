# Away from home

**Reach sheepdog from your phone anywhere, without opening it to the internet.**

## Away from home: Tailscale

[Tailscale](https://tailscale.com) gives your computer and phone a private
network, with no router settings and no public address.

1. Install Tailscale on the computer and the phone.
2. Sign in to the **same account** on both.
3. [Pair](#pair-a-phone-or-a-browser) with a new code. (An old code has no
   Tailscale address.)

At home the app uses Wi-Fi, away it uses Tailscale, and it switches by itself.

## Pair a phone or a browser

First turn on **phone access**: the Phone row of `sheepdog setup`. It is off by
default. Only paired devices get in, over an encrypted link
([what protects it](data.md#who-can-reach-sheepdog)). Then use that row, or run:

```sh
sheepdog pair
```

While phone access is off, `sheepdog pair` asks to turn it on (Enter means no);
a yes restarts sheepdog, ending a voice conversation.

- **iPhone or iPad:** scan the code in the [Sheepdog app](phone.md#pair).
- **Android, a laptop or any browser:** scan it with the camera or open the
  link. Accept the certificate warning once ([browser.md](browser.md)). The link
  uses Tailscale when the computer has it: keep it on that device too.
- **The browser on this computer:** `/factory` asks for a code when you first
  change something. On a Mac choose **Pair browser…** in
  [Sheepdog.app](mac.md#sheepdogapp) (a short code, 5 minutes, no phone access
  needed); elsewhere paste the link `sheepdog pair` prints.

**A code works once, for 10 minutes.** The setup page lists paired devices:
**Revoke** any that are not yours.

## Show screen away from home

[Show screen](show-screen.md) connects straight to your Mac: TCP 5900, and for
High Performance also UDP 5900 to 5902 and a direct (not relayed) Tailscale path.

## Through a router

If the computer cannot run Tailscale but your router can:

- **Subnet routing:** nothing to do.
- **Port forward:** add the router's address to `web.advertise` in
  [config.md](config.md#web) (`["100.101.1.1:7777"]`) and show a new code.

## A real certificate for browsers

To drop the browser warning, turn on **Tailscale certificate for browsers** on
the setup page (Phone row, **More**). First turn on HTTPS certificates on the
**DNS** page of the Tailscale admin console; without that the switch says so and
stays off. **The computer's and tailnet's names become public**, in certificate
transparency logs. The app does not need it.

## Stay safe

- **Never expose the port to the internet:** no port forwarding, no public
  tunnel (`tailscale funnel reset`).
- On public Wi-Fi, pair browsers over Tailscale.
- To turn phone access off, press **Turn phone access off** on the setup page.
- [What protects the connection](data.md#who-can-reach-sheepdog).

## The phone shell

**Shell from your phone** on the setup page is on by default. Off, the app has no
shell or attachments; the read-only file browser stays.

## Troubleshooting

| You see | Fix |
|---|---|
| Works at home, not away | Tailscale on both, same account, then scan a new code. |
| The code has no Tailscale address | Start Tailscale, then show a new code. |
| Setup page stays on "Waiting for the phone…" | Put the phone on the same Wi-Fi, or use Tailscale. |
| App says Offline at home | Check `sheepdog status`, then scan a new code. |
| Guest or office Wi-Fi blocks it | It isolates devices. Use Tailscale. |

More in [troubleshooting](troubleshooting.md#iphone-and-ipad-app).
