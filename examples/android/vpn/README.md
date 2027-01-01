# Fern VPN

This app blocks names, such as those of ads and trackers, with lists that the person gives it. It is also a firewall for the apps of the phone. It does both with no server, and it can also connect the phone to a WireGuard server. The protocol, the firewall, the block lists and the packet loop are Fern code, and the app has no Java source.

## What it does

- With no server and no firewall, only the DNS questions of the phone go to the app. All other traffic takes its usual way.
- The page "Firewall" has two switches for each app: one for Wi-Fi and one for mobile data. The phone refuses each connection of an app on a network that is off.
- The page "Connections" shows each new connection: its app, its name or address, its port, and whether the firewall stopped it. This list is off until the person turns it on, and the app does not save it.
- The questions that no list blocks go to the servers of the network, or to a server with encrypted DNS (DNS over HTTPS). The page gives three public servers, and it takes the link of a different one.
- It takes a WireGuard configuration from a file or from the clipboard. A different app can also share one. The app then shows its server, and asks before it adds the tunnel.
- It keeps many tunnels, and the switch turns the chosen one on. A Quick Settings tile does the same from any app.
- It shows the state of the connection and the bytes in each direction.
- All apps can use the VPN, or only the apps of a list, or all apps but those of the list.
- A block list is a hosts file, one name for each line, or the domain rules of an ad blocker. The app reads it from a file or downloads it from a link. The app comes with no list and no link.
- It works as the always-on VPN of Android, also with "Block connections without VPN".

For the QR code of a provider, scan the code with Fern Scan, and copy its text.

## How it works

`VpnService` gives the app a descriptor. Each read of it gives one IP packet of the phone, and each write gives one IP packet to the phone. A process of its own moves the packets, so the window does not slow them down. It sends many packets with one system call, and the kernel joins the packets that arrive.

With no server, the interface has a route for one address, and Android uses this address as its DNS server. At most 32 questions wait for an answer at one time. For the servers of the network, the process gives the message to the DNS service of Android as it is.

The firewall needs each packet of the apps, so the interface then has a route for each address. The first packet of a connection waits. The process asks the app, and the app asks Android which app has the connection. Then the packet goes on, or the phone gets a refusal. The next packets of the connection do not ask again. New rules and a change of the network count at once, also for a connection that is open.

With a tunnel, the packets that go on are in the tunnel. With no server, the process ends each connection itself with the TCP stack of `std/tcp/conn`. It opens a socket to the same place, and moves the bytes between the two. The other apps are in the interface only for a block list, a DNS server or the page "Connections". Without these, they take their usual way, and the firewall costs them no battery.

The clock of the protocol is `CLOCK_BOOTTIME`, which runs while the phone sleeps. A key that became too old during the sleep is not used after it.

The app itself stays outside the VPN, because its messages to the server carry the tunnel. A change of the settings opens the new interface before it closes the old one. So no packet goes past the VPN between them.

When the phone asks for the address of a blocked name, the app answers "no such name" itself. The question does not go to a server. The app keeps a hash of 64 bits for each name of a list, not the name itself.

## What it keeps

The configurations hold private keys. The app encrypts them and the other settings with a key of the Android Keystore, and it has no backup. It sends the traffic of the apps, the DNS questions, and the requests for the lists. It sends nothing else, and it does not read the bytes of a connection.

## Limits

- An app that uses its own encrypted DNS goes past the lists. "Private DNS" of Android goes past them when the person gave it the name of a server. In a tunnel, it also goes past them when the DNS server of the tunnel offers encrypted DNS.
- The lists see questions over UDP. They do not see a question over TCP. With no server, a question over TCP gets no answer.
- Android asks the DNS questions for all apps. So an app that the firewall stops can still ask for the address of a name.
- An app that the firewall stops uses the VPN on each network, also when the list of the apps leaves it out.
- Packets to a group of devices on the same network, such as those that find a printer, go past the firewall. With no server, a ping through the interface gets a refusal.
- While a rule is active on the network of the phone, a ping gets a refusal. A packet whose app Android does not know also gets one.
- The commands of `wg-quick`, such as `PostUp`, have no effect on a phone. The page of the tunnel names them.
- This page gives no speed and no battery use, because no test on a phone exists yet.

## The files

| File | What it has |
|---|---|
| `settings.fern` | The tunnels, the apps and the lists that the app keeps. |
| `names.fern` | The set of the blocked names, and the forms of a list. |
| `questions.fern` | The DNS question in an IP packet, and the packet with the answer. |
| `fence.fern` | The rules of the firewall, and the messages about them between the app and the process. |
| `gate.fern` | The firewall: whose each connection is, and the packets that wait for the answer. |
| `filter.fern` | The work on each packet before it goes to a network: the lists, the firewall and the counters. |
| `core.fern` | The work on each packet of a tunnel, with no I/O. |
| `pump.fern` | The process that moves the packets of a tunnel. |
| `direct.fern` | The process for a phone with no server: the DNS questions and the packets. |
| `proxy.fern` | The far end of each connection with no server, and its socket. |
| `upstream.fern` | The servers that answer those questions. |
| `page.fern` | The program of `std/android/ui`: its state, its pages, and what it asks of the phone. |
| `app.fern` | The phone: the Java classes of the app, the interface, the tile and the Keystore. |
| `disk.fern` | The write of a whole file. |
| `peer.fern` | A WireGuard server for the check on the emulator. |
| `wire.fern` | A phone for the tests: its packets and its interface. |

## Tests

`internal/testing/e2e/android_vpn_app_test.go` runs `core_test.fern`, `gate_test.fern`, `proxy_test.fern`, `pump_test.fern`, `direct_test.fern` and `page_test.fern` on the host, and it checks the APK. With `VPN_UI_PNG` set to a directory, `page_test.fern` writes each page there as a PNG file.

The Android CI lane runs `emulator_check.py`. It requires that a blocked name has no address, with no server and in a tunnel. It closes the network for one app, and requires that a connection of this app fails while one of a different app works. It also connects the emulator to `peer.fern`, and sends pings through the tunnel.
