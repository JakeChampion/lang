#!/usr/bin/env python3
"""Check a walkie-talkie room server from any computer: python3 check.py HOST

It opens a room, joins it, and sends one datagram through the voice relay in
each direction. It needs no packages. --ca FILE trusts another authority.
"""
import argparse
import hashlib
import hmac
import socket
import ssl
import struct
import sys


def request(host, port, context, line):
    with socket.create_connection((host, port), timeout=15) as raw:
        with context.wrap_socket(raw, server_hostname=host) as tls:
            tls.sendall(line.encode() + b'\n')
            reply = b''
            while b'\n' not in reply:
                part = tls.recv(256)
                if not part:
                    break
                reply += part
    return reply.decode().split()


class Member:
    def __init__(self, relay, token):
        self.token, self.count = bytes.fromhex(token), 0
        self.sock = socket.socket(relay[0], socket.SOCK_DGRAM)
        self.sock.settimeout(1)
        self.sock.connect(relay[1])

    def seal(self, kind, body):
        self.count += 1
        identity = hashlib.sha256(b'walkie relay id' + self.token).digest()[:8]
        data = bytes([kind]) + identity + struct.pack('>Q', self.count) + body
        return data + hmac.new(self.token, data, hashlib.sha256).digest()[:16]

    def send(self, data):
        try:
            self.sock.send(data)
        except ConnectionError:
            pass  # A closed port also shows as silence.

    def receive(self):
        """The next datagram, after an answer to each challenge of the relay."""
        while True:
            try:
                data = self.sock.recv(2048)
            except (TimeoutError, socket.timeout, ConnectionError):
                return None
            if data[:1] == b'\xf9':
                self.send(self.seal(250, data[9:]))
            else:
                return data


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('host')
    parser.add_argument('--ca')
    parser.add_argument('--port', type=int, default=47130)
    args = parser.parse_args()
    context = ssl.create_default_context(cafile=args.ca)
    try:
        opened = request(args.host, args.port, context, 'CREATE')
        if opened[:1] != ['ROOM']:
            sys.exit(f'FAIL  the server did not open a room: {" ".join(opened)}')
        joined = request(args.host, args.port, context, 'JOIN ' + opened[1])
        if joined[:1] != ['JOINED']:
            sys.exit(f'FAIL  the server did not join the room: {" ".join(joined)}')
    except ssl.SSLError as error:
        sys.exit(f'FAIL  certificate: {error}')
    except OSError as error:
        sys.exit(f'FAIL  TCP port {args.port}: {error}')
    print(f'ok    TCP port {args.port}: certificate, new room, join')
    family, _, _, _, address = socket.getaddrinfo(args.host, args.port, socket.AF_INET, socket.SOCK_DGRAM)[0]
    a, b = (Member((family, address), reply[-1]) for reply in (opened, joined))
    for _ in range(5):
        a.send(a.seal(248, b'from a'))
        b.send(b.seal(248, b'from b'))
        heard = [a.receive(), b.receive()]
        if heard == [b'from b', b'from a']:
            print(f'ok    UDP port {args.port}: the relay sends the voice both ways')
            return
    sys.exit(f'FAIL  UDP port {args.port}: no voice comes back. Open the port in the firewall of the server and of the provider')


if __name__ == '__main__':
    main()
