#!/usr/bin/env python3
"""A small object store that speaks the part of the S3 protocol that Fern
Files uses, for scripts/files-s3-check. It holds one bucket in memory.

It refuses a request whose Signature Version 4 is not the one that it
computes from the request, whose path is not encoded as the signature
needs, whose time is far from the time of this computer, or whose body
does not have the SHA-256 that the request tells.

usage: files-s3-server.py PORT BUCKET ACCESS_KEY SECRET REGION PAGE
"""
import base64
import datetime
import hashlib
import hmac
import sys
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import quote, unquote
from xml.sax.saxutils import escape

PORT, BUCKET, KEY, SECRET, REGION, PAGE = sys.argv[1:7]
objects = {}


def signature(date, method, uri, query, headers, payload):
    lines = "".join(f"{name}:{value.strip()}\n" for name, value in headers)
    names = ";".join(name for name, _ in headers)
    request = "\n".join([method, uri, query, lines, names, payload])
    scope = f"{date[:8]}/{REGION}/s3/aws4_request"
    to_sign = "\n".join(["AWS4-HMAC-SHA256", date, scope, hashlib.sha256(request.encode()).hexdigest()])
    key = ("AWS4" + SECRET).encode()
    for part in (date[:8], REGION, "s3", "aws4_request"):
        key = hmac.new(key, part.encode(), hashlib.sha256).digest()
    return hmac.new(key, to_sign.encode(), hashlib.sha256).hexdigest()


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, form, *args):
        sys.stderr.write(form % args + "\n")

    def reply(self, status, body=b"", headers=()):
        self.send_response(status)
        for name, value in headers:
            self.send_header(name, value)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(body)

    def refuse(self, status, code):
        sys.stderr.write(f"refused: {code}\n")
        self.reply(status, f"<Error><Code>{code}</Code></Error>".encode(), [("Content-Type", "application/xml")])

    def proven(self, body):
        """True when the request has the signature that this server computes."""
        raw_path, _, raw_query = self.path.partition("?")
        if quote(unquote(raw_path), safe="/-._~") != raw_path:
            self.refuse(403, "PathNotCanonical")
            return False
        auth = self.headers.get("Authorization", "")
        if not auth.startswith("AWS4-HMAC-SHA256 "):
            self.refuse(403, "AccessDenied")
            return False
        fields = dict(part.strip().split("=", 1) for part in auth[len("AWS4-HMAC-SHA256 "):].split(","))
        date = self.headers.get("x-amz-date", "")
        payload = self.headers.get("x-amz-content-sha256", "")
        signed = fields.get("SignedHeaders", "").split(";")
        if fields.get("Credential") != f"{KEY}/{date[:8]}/{REGION}/s3/aws4_request":
            self.refuse(403, "InvalidAccessKeyId")
            return False
        if signed != sorted(signed) or not {"host", "x-amz-date", "x-amz-content-sha256"} <= set(signed):
            self.refuse(403, "SignedHeadersNotCanonical")
            return False
        try:
            sent = datetime.datetime.strptime(date, "%Y%m%dT%H%M%SZ").replace(tzinfo=datetime.timezone.utc).timestamp()
        except ValueError:
            sent = 0
        if abs(sent - time.time()) > 900:
            self.refuse(403, "RequestTimeTooSkewed")
            return False
        if payload != "UNSIGNED-PAYLOAD" and payload != hashlib.sha256(body).hexdigest():
            self.refuse(400, "XAmzContentSHA256Mismatch")
            return False
        query = "&".join(sorted(raw_query.split("&"))) if raw_query else ""
        if query != raw_query:
            self.refuse(403, "QueryNotInOrder")
            return False
        headers = [(name, self.headers.get(name, "")) for name in signed]
        if not hmac.compare_digest(signature(date, self.command, raw_path, query, headers, payload), fields.get("Signature", "")):
            self.refuse(403, "SignatureDoesNotMatch")
            return False
        return True

    def target(self):
        """The key of the request, or None when the bucket is not this one."""
        raw_path, _, raw_query = self.path.partition("?")
        bucket, _, key = unquote(raw_path).lstrip("/").partition("/")
        if bucket != BUCKET:
            self.refuse(404, "NoSuchBucket")
            return None, {}
        query = dict((unquote(name), unquote(value)) for name, _, value in (part.partition("=") for part in raw_query.split("&") if part))
        return key, query

    def do_GET(self):
        if not self.proven(b""):
            return
        key, query = self.target()
        if key is None:
            return
        if key == "":
            self.listed(query)
            return
        if key not in objects:
            self.refuse(404, "NoSuchKey")
            return
        data = objects[key][0]
        wanted = self.headers.get("Range", "")
        if not wanted.startswith("bytes="):
            self.reply(200, data)
            return
        first, _, last = wanted[len("bytes="):].partition("-")
        first = int(first)
        if first >= len(data):
            self.reply(416, b"", [("Content-Range", f"bytes */{len(data)}")])
            return
        last = min(int(last), len(data) - 1)
        self.reply(206, data[first:last + 1], [("Content-Range", f"bytes {first}-{last}/{len(data)}")])

    def listed(self, query):
        prefix = query.get("prefix", "")
        delimiter = query.get("delimiter", "")
        after = base64.b64decode(query.get("continuation-token", "")).decode()
        most = min(int(query.get("max-keys", PAGE)), int(PAGE))
        rows = []
        for key in sorted(objects):
            if not key.startswith(prefix):
                continue
            rest = key[len(prefix):]
            if delimiter and delimiter in rest:
                row = ("prefix", prefix + rest.split(delimiter)[0] + delimiter)
            else:
                row = ("key", key)
            if row not in rows:
                rows.append(row)
        rows = [row for row in rows if row[1] > after]
        page, more = rows[:most], len(rows) > most
        out = ['<?xml version="1.0" encoding="UTF-8"?><ListBucketResult>', f"<Name>{BUCKET}</Name><Prefix>{escape(prefix)}</Prefix>",
               f"<KeyCount>{len(page)}</KeyCount><IsTruncated>{'true' if more else 'false'}</IsTruncated>"]
        if more:
            out.append(f"<NextContinuationToken>{base64.b64encode(page[-1][1].encode()).decode()}</NextContinuationToken>")
        for kind, name in page:
            if kind == "prefix":
                out.append(f"<CommonPrefixes><Prefix>{escape(name)}</Prefix></CommonPrefixes>")
            else:
                data, changed = objects[name]
                stamp = datetime.datetime.fromtimestamp(changed, datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.000Z")
                out.append(f"<Contents><Key>{escape(name)}</Key><LastModified>{stamp}</LastModified><Size>{len(data)}</Size></Contents>")
        out.append("</ListBucketResult>")
        self.reply(200, "".join(out).encode(), [("Content-Type", "application/xml")])

    def do_PUT(self):
        body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        if not self.proven(body):
            return
        key, _ = self.target()
        if key is None:
            return
        source = self.headers.get("x-amz-copy-source")
        if source is not None:
            bucket, _, old = unquote(source).lstrip("/").partition("/")
            if bucket != BUCKET or old not in objects:
                self.refuse(404, "NoSuchKey")
                return
            objects[key] = (objects[old][0], time.time())
            self.reply(200, b"<CopyObjectResult></CopyObjectResult>", [("Content-Type", "application/xml")])
            return
        objects[key] = (body, time.time())
        self.reply(200)

    def do_DELETE(self):
        if not self.proven(b""):
            return
        key, _ = self.target()
        if key is None:
            return
        objects.pop(key, None)
        self.reply(204)


ThreadingHTTPServer(("127.0.0.1", int(PORT)), Handler).serve_forever()
