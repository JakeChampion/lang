#!/usr/bin/env python3
"""Writes the encrypted PDF files of tests/stdlib/pdf_encrypted_test.fern.

Usage: gen-pdf-encrypted-fixtures.py [DIRECTORY]

The script prints the Fern constants of the test: one base64 text for each
file. With a directory, it also writes each file there.

qpdf, through pikepdf, encrypts one small file for each revision of the
standard security handler. qpdf gives AES data a random initialization
vector, so two runs do not give the same bytes for those files.

The script makes one more file itself, with the revision 4: qpdf does not
write a stream that the `Crypt` filter keeps clear. pikepdf must open each
file and give its text, or the script stops.
"""
import base64
import hashlib
import io
import pathlib
import sys

import pikepdf

CONTENT = b"BT /F1 12 Tf 20 50 Td (The page text) Tj ET"
XMP = b'<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"/></x:xmpmeta>'
# é t o i l e in UTF-16 with a byte order mark.
AUTHOR = b"\xfe\xff\x00\xe9\x00t\x00o\x00i\x00l\x00e"
TITLE = b"A secret title"
FILL = bytes.fromhex("28bf4e5e4e758a4164004e56fffa01082e2e00b6d0683e802f0ca9fe6453697a")


def stream(keys, data):
    return b"<< " + keys + b" /Length %d >>\nstream\n" % len(data) + data + b"\nendstream"


def written(bodies, trailer):
    """A PDF file with the objects `bodies` from the number 1."""
    data = b"%PDF-1.7\n"
    offsets = []
    for number, body in enumerate(bodies, 1):
        offsets.append(len(data))
        data += b"%d 0 obj\n" % number + body + b"\nendobj\n"
    table = len(data)
    data += b"xref\n0 %d\n0000000000 65535 f \n" % (len(bodies) + 1)
    for offset in offsets:
        data += b"%010d 00000 n \n" % offset
    return data + b"trailer\n<< /Size %d %s >>\nstartxref\n%d\n%%%%EOF\n" % (len(bodies) + 1, trailer, table)


def text(value):
    return b"<" + value.hex().encode() + b">"


def plain():
    return written([
        b"<< /Type /Catalog /Pages 2 0 R /Metadata 5 0 R >>",
        b"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
        b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] /Contents 4 0 R >>",
        stream(b"", CONTENT),
        stream(b"/Type /Metadata /Subtype /XML", XMP),
        b"<< /Title " + text(TITLE) + b" /Author " + text(AUTHOR) + b" >>",
    ], b"/Root 1 0 R /Info 6 0 R")


def rc4(key, data):
    state = list(range(256))
    j = 0
    for i in range(256):
        j = (j + state[i] + key[i % len(key)]) & 255
        state[i], state[j] = state[j], state[i]
    i = j = 0
    out = bytearray()
    for byte in data:
        i = (i + 1) & 255
        j = (j + state[i]) & 255
        state[i], state[j] = state[j], state[i]
        out.append(byte ^ state[(state[i] + state[j]) & 255])
    return bytes(out)


def stretched(key, data):
    """`data` after the 20 RC4 passes of the revisions 3 and 4."""
    for step in range(20):
        data = rc4(bytes(byte ^ step for byte in key), data)
    return data


def revision_4():
    """A file of the revision 4 with RC4, the user password `user` and the
    owner password `owner`. Its metadata stream has the `Crypt` filter with
    the name `Identity`, so it is clear."""
    def filled(password):
        return (password + FILL)[:32]

    def hashed(data, rounds):
        for _ in range(rounds + 1):
            data = hashlib.md5(data).digest()
        return data

    identifier = bytes(range(16))
    permissions = -44
    owner = stretched(hashed(filled(b"owner"), 50), filled(b"user"))
    key = hashed(filled(b"user") + owner + permissions.to_bytes(4, "little", signed=True) + identifier, 50)
    user = stretched(key, hashlib.md5(FILL + identifier).digest()) + bytes(16)

    def sealed(number, data):
        return rc4(hashlib.md5(key + number.to_bytes(3, "little") + b"\0\0").digest(), data)

    return written([
        b"<< /Type /Catalog /Pages 2 0 R /Metadata 5 0 R >>",
        b"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
        b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] /Contents 4 0 R >>",
        stream(b"", sealed(4, CONTENT)),
        stream(b"/Type /Metadata /Subtype /XML /Filter /Crypt /DecodeParms << /Type /CryptFilterDecodeParms /Name /Identity >>", XMP),
        b"<< /Title " + text(sealed(6, TITLE)) + b" /Author " + text(sealed(6, AUTHOR)) + b" >>",
        b"<< /Filter /Standard /V 4 /R 4 /Length 128 /CF << /StdCF << /CFM /V2 /Length 16 >> >> /StmF /StdCF /StrF /StdCF /O "
        + text(owner) + b" /U " + text(user) + b" /P %d >>" % permissions,
    ], b"/Root 1 0 R /Info 6 0 R /Encrypt 7 0 R /ID [" + text(identifier) + text(identifier) + b"]")


def checked(data, password):
    """`data`, which pikepdf must open with `password`."""
    with pikepdf.open(io.BytesIO(data), password=password) as pdf:
        if str(pdf.docinfo["/Title"]) != TITLE.decode() or pdf.pages[0].Contents.read_bytes() != CONTENT:
            sys.exit("pikepdf does not read the file back")
        if pdf.Root.Metadata.read_bytes() != XMP:
            sys.exit("pikepdf does not read the metadata back")
    return data


def by_qpdf(streams, **encryption):
    out = io.BytesIO()
    with pikepdf.open(io.BytesIO(plain())) as pdf:
        mode = pikepdf.ObjectStreamMode.generate if streams else pikepdf.ObjectStreamMode.disable
        pdf.save(out, encryption=pikepdf.Encryption(**encryption), static_id=True, compress_streams=False, object_stream_mode=mode, fix_metadata_version=False)
    return out.getvalue()


FILES = [
    ("RC4_40", "user", lambda: by_qpdf(False, R=2, user="user", owner="owner", metadata=False, aes=False)),
    ("RC4_128", "", lambda: by_qpdf(False, R=3, user="", owner="owner", metadata=False, aes=False)),
    ("RC4_FILTER", "user", revision_4),
    ("AES_128", "", lambda: by_qpdf(True, R=4, user="", owner="owner")),
    ("AES_128_CLEAR_METADATA", "user", lambda: by_qpdf(False, R=4, user="user", owner="owner", metadata=False)),
    ("AES_256_REVISION_5", "", lambda: by_qpdf(False, R=5, user="", owner="owner")),
    ("AES_256", "us\u00e9r", lambda: by_qpdf(True, R=6, user="us\u00e9r", owner="owner")),
]


def main():
    directory = pathlib.Path(sys.argv[1]) if len(sys.argv) > 1 else None
    for name, password, make in FILES:
        data = checked(make(), password)
        if directory:
            (directory / (name.lower() + ".pdf")).write_bytes(data)
        print('const %s: string = "%s";\n' % (name, base64.b64encode(data).decode()))


main()
