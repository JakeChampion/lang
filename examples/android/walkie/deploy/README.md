# A host for the room server

These files run only the room server of the walkie-talkie. Caddy gets and renews the certificate.

You need these items:

- An Ubuntu 24.04 host with a public IPv4 address.
- A CPU with ARMv8.2 and crypto, AMD Zen or later, or Intel Ice Lake or later. `setup.sh` checks this.
- A DNS name.

1. Build the bundle: `make build`, then `examples/android/walkie/deploy/bundle.sh`. The bundle is `build/walkie-rooms.tar.gz`.
2. Add a DNS A record for the name, with the IPv4 address of the host. Do not use an HTTP proxy, because it blocks the voice.
3. Open TCP 80, TCP 443, TCP 47130 and UDP 47130. Open them at the provider too.
4. Copy the bundle to the host, and unpack it.
5. As root, run `sh walkie-rooms/setup.sh NAME`. It installs Docker and starts the server.
6. From a different computer, run `python3 walkie-rooms/check.py NAME`. It must show two `ok` lines.

The room server restarts until Caddy has the certificate. This takes about a minute.
To see a problem, run `docker compose logs caddy walkie` in the directory of the bundle.
