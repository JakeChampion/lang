---
title: Verify a download
description: The commands that check the hash, the signed attestation and the contents of a Fern release.
---

Each file of the [nightly release][nightly] has an attestation. An attestation
is a signed statement that names the hash of the file, the commit and the
workflow that made the file. The signature comes from the identity of the
workflow, so there is no key to keep or to lose.

## Check the attestation

Install the [GitHub CLI](https://cli.github.com) and log in. Then give it the
file:

```bash
gh release download nightly --repo JakeChampion/lang --pattern 'fern-linux-x86_64.tar.gz'
gh attestation verify fern-linux-x86_64.tar.gz --repo JakeChampion/lang \
  --signer-workflow JakeChampion/lang/.github/workflows/release.yml
```

The command fails when the file is not the file that the workflow made. To
accept only the build of one commit, add `--source-digest` and the full commit.

The same command is correct for each file of the release: the `fern` archives,
the `fern-coreutils` archives, the APKs, the `.sha256` files and the bill of
materials.

## Check the hash

This check finds a download that is not complete. It does not show who made the
file, because the hash comes from the same place as the file.

```bash
gh release download nightly --repo JakeChampion/lang --pattern 'fern-linux-x86_64.tar.gz.sha256'
shasum -a 256 -c fern-linux-x86_64.tar.gz.sha256
```

## Read what is in a release

`fern.spdx.json` is the software bill of materials, in the SPDX 2.3 format. It
has:

- the SHA-256 of each archive and each APK of the release,
- the commit, and the hash of each source file that the release is built from,
- the third-party code and data in the sources, with their versions and licenses,
- the earlier compiler that builds `fern`, with its URL and its hash,
- the Media3 artifacts in the Plex client, with their URLs and their hashes.

```bash
gh release download nightly --repo JakeChampion/lang --pattern fern.spdx.json
gh attestation verify fern.spdx.json --repo JakeChampion/lang \
  --signer-workflow JakeChampion/lang/.github/workflows/release.yml

# The third-party parts and their licenses.
jq -r '.packages[] | [.name, .versionInfo, .licenseDeclared] | @tsv' fern.spdx.json
```

## Check a macOS binary

The macOS binaries also have the signature of a Developer ID, and Apple
notarized them:

```bash
codesign --verify --strict --verbose fern
```

## Check an APK

```bash
apksigner verify --print-certs fern-tune.apk
```

Each nightly has the same certificate, unless the notes of the release say that
it has a one-off key.

## Build the compiler yourself

`fern -version` names the commit of a binary. Get that commit and build it with
`make build`. The build starts from the compiler that `bootstrap/stage0.lock`
pins by its hash.

[nightly]: https://github.com/JakeChampion/lang/releases/tag/nightly
