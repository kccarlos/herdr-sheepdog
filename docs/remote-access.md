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
A phone's browser stays at the address you chose.

## Pair a phone or a browser

First turn on **phone access**: the Phone row of `sheepdog setup`. It is off by
default. Only paired devices get in, over an encrypted link
([what protects it](data.md#who-can-reach-sheepdog)). Then use that row, or run:

```sh
sheepdog pair
```

While phone access is off, `sheepdog pair` asks what to pair. Choose a phone, and
it asks to turn phone access on (Enter means no); a yes restarts sheepdog, ending
a voice conversation. Then scan the code, and choose on the phone:

- **Have the Sheepdog app** (iPhone, iPad)? Scan the code [in the app](phone.md#pair).
  It pairs at once and tries every address: on your Wi-Fi, and away with Tailscale.
- **If not, point the phone's camera at it** and open the link. On an iPhone or iPad
  the page asks whether to use the browser or to get the app; elsewhere the browser
  goes straight on.

A browser opens one address. With Wi-Fi and Tailscale on this computer you are asked
which: **on this Wi-Fi**, or **anywhere, with Tailscale**, for which the phone needs
the Tailscale app, switched on. Wi-Fi is the default, or Tailscale once it has
[a real certificate](#a-real-certificate-for-browsers).

The browser warns you, because the certificate is sheepdog's own: accept it
([steps for each browser](browser.md#open-it)). The setup page then names the
device that connected. Not yours? **Remove it**. A code works once, for 10
minutes; revoke any listed device that is not yours.

- **A browser stays at the address the code opened.** To use it away from home too,
  choose Tailscale. To change later, scan a new code with the other choice; the phone
  is then listed twice. The app needs no second code: each one holds all addresses
  the computer has at that moment.
- **No Tailscale choice?** Tailscale is not running on this computer
  ([set it up](#away-from-home-tailscale)).
- **The browser on this computer:** `/factory` asks for a code when you first
  change something. On a Mac choose **Pair browser…** in
  [Sheepdog.app](mac.md#sheepdogapp) (a short code, 5 minutes, no phone access
  needed); elsewhere run `sheepdog pair --browser here` in a terminal and
  open the link it prints, or paste it (also 5 minutes, without phone access).

## Remove a device

`sheepdog devices` lists what is paired with this computer, and
`sheepdog devices --remove DEVICE` takes one off, for example a lost phone. It
disconnects at once. The setup page's Phone row does the same.

## Show screen away from home

[Show screen](show-screen.md) connects straight to your Mac: TCP 5900, and for
High Performance also UDP 5900 to 5902 and a direct (not relayed) Tailscale path.

## Through a router

If the computer cannot run Tailscale but your router can:

- **Subnet routing:** nothing to do.
- **Port forward:** add the router's address to `web.advertise` in
  [config.md](config.md#web) (`["100.101.1.1:7777"]`) and show a new code. A
  phone's browser opens it only when the computer has no such address of its own.

## A real certificate for browsers

To drop the browser warning, tick **Get rid of the warning with Tailscale**
under the code in the Phone row, before you pair: a browser paired at the old
address must scan again. First turn on HTTPS certificates on the **DNS** page of
the Tailscale admin console; without that the switch says so and stays off.
**The computer's and tailnet's names become public**, in certificate
transparency logs. The app does not need it.

## Stay safe

- **Never expose the port to the internet:** no port forwarding, no public
  tunnel (`tailscale funnel reset`).
- On public Wi-Fi, pair browsers over Tailscale.
- To turn phone access off, press **Turn phone access off** on the setup page.
- [What protects the connection](data.md#who-can-reach-sheepdog).

## The phone shell

**Shell from your phone** on the setup page is on by default. Off, the app has no
shell or attachments and adds no files to plans; the read-only file browser stays.

## Troubleshooting

| You see | Fix |
|---|---|
| Works at home, not away | Tailscale on both, same account, then scan a new code. |
| The code has no Tailscale address | Start Tailscale, then show a new code. |
| The phone's browser cannot open the page | Join the same Wi-Fi, or choose **Anywhere, with Tailscale** and scan again. |
| App says Offline at home | Check `sheepdog status`, then scan a new code. |
| The Tailscale code opens a blank page in Safari | [Use the Wi-Fi code, or change one iOS setting](troubleshooting.md#iphone-and-ipad-app). |
| Guest or office Wi-Fi blocks it | It isolates devices. Use Tailscale. |

More in [troubleshooting](troubleshooting.md#iphone-and-ipad-app).
