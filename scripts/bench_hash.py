"""Streaming file digests for benchmark provenance."""
import hashlib
from pathlib import Path


def update_file(digest, path):
    with Path(path).open('rb') as stream:
        while chunk := stream.read(256 * 1024):
            digest.update(chunk)


def sha(path):
    digest = hashlib.sha256()
    update_file(digest, path)
    return digest.hexdigest()
