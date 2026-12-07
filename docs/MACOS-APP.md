# macOS application bundles

Status: [reference] shipped.

`fern -app OUT.app FILE` builds FILE for `arm64-darwin` and writes a signed application bundle.
The compiler writes the bundle and its signature itself, with no Xcode tool.
`compiler/macapp.fern` writes the files beside the executable, and `compiler/macsign.fern` writes the signature.

## The bundle

| File | Content |
|---|---|
| `Contents/MacOS/LIB` | The executable, where FILE is `LIB.fern` |
| `Contents/Info.plist` | The bundle identifier, the name, the version, the build number, `LSUIElement` and `NSLocalNetworkUsageDescription` |
| `Contents/Resources/` | The files of `-app-resource`, each with its own file name |
| `Contents/_CodeSignature/CodeResources` | The seal of the resources: the SHA-1 and the SHA-256 of each file, and the rules of `codesign` |

The flags and the `[macos]` table of `fern.toml` give the settings ([PACKAGES.md](PACKAGES.md)).
`fern -app` removes an old bundle at OUT before it writes the new bundle.

## The signature

The signature of the executable is a superblob with these parts:

- The code directory: a SHA-256 hash of each 16 KiB page, and the hashes of `Info.plist`, the requirements, `CodeResources` and the entitlements.
- The requirements, with the designated requirement.
- The entitlements of `-app-entitlement`, as XML and as DER.
- With a signing identity, a CMS signature of the code directory.

`-app-cert` gives the PEM certificate chain, from the leaf up. `-app-key` gives the PEM private key of the leaf, RSA or P-256.
With no identity, the signature is ad hoc.

macOS records the Screen Recording and Accessibility permissions against the designated requirement.
An ad hoc signature has no designated requirement of its own.
macOS then uses the hash of the code directory, which changes at each build, so macOS asks for the permission again.

With an identity, the designated requirement is the same as the one that `codesign` makes:

| Certificate | Designated requirement |
|---|---|
| Developer ID Application | the identifier, the Apple anchor, the Developer ID extensions and the team of the leaf |
| Apple Development | the identifier, the Apple anchor, the common name of the leaf and the extension of its issuer |
| Any other certificate | the identifier and the SHA-1 hash of the leaf |

A requirement of the first two kinds stays the same when Apple issues the certificate again.
A requirement of the third kind stays the same while the certificate stays the same.
For a local build, a self-signed certificate is sufficient.

`TestArm64DarwinAppBundle` runs on the `macos-15` lane.
It signs ad hoc, with an RSA key and with a P-256 key, and `codesign --verify --strict --deep` must accept each bundle.
It also compares the designated requirement after a rebuild, and the Apple forms that `codesign -d -r-` reads.

## What stays outside Fern

- **The Apple certificate.** Apple issues Developer ID and Apple Development certificates through a developer account.
  Export the certificate and its key from Keychain Access, then convert them to PEM files with `openssl`.
- **The timestamp.** The notary service requires a secure timestamp from the timestamp server of Apple in the signature. `fern -app` adds no timestamp.
  For notarization, sign the bundle again with `codesign --timestamp`.
- **Notarization.** Gatekeeper refuses a downloaded app that Apple did not notarize.
  `xcrun notarytool` sends the signed app to the notary service of Apple.
  The service requires a Developer ID certificate, the hardened runtime and the timestamp.
- **The release signatures.** `.github/actions/macos-sign` signs and notarizes the release binaries of the compiler with `codesign` and `notarytool`.
