# Packages: the `fern.toml` manifest (slices 1–9)

Status: [reference] the `fern.toml` manifest and package commands as shipped (slices 1 to 9).

The implemented slices of the package-management design
(`PACKAGE-MANAGEMENT-SOTA.md` trade-off table; `MODULE-PACKAGES-
RESEARCH.md` Rec §1): local `path` dependencies, hash-addressed `url`
dependencies fetched by an explicit `fern -fetch` into a
content-addressed store, `fern -vendor` for fully-offline vendored
builds, workspaces, `fern -add` to declare a dependency (auto-hashing
url sources), and Minimum Version Selection over a version index
(`fern -resolve` → `fern.lock`). No mandatory registry. Everything is
opt-in: a program with no `fern.toml` anywhere up its directory tree
loads exactly as before.

## Using it

```
app/
  fern.toml        [package] name = "app"
                   [dependencies] helper = { path = "../helper" }
  main.fern        import "helper";        → ../helper/lib.fern
                   import "helper/extra";  → ../helper/extra.fern
helper/
  fern.toml        [package] name = "helper"   (+ optional lib = "api.fern")
  lib.fern         pub function three(): i32 { … }
```

Qualified use follows the import name: `helper.three()`. A bare
`import "<dep>"` resolves to the dependency's lib module — `lib.fern`
unless its own manifest sets `[package] lib`. `import "<dep>/sub"`
resolves `sub.fern` inside the dependency directory. Dependencies are
packages: their own imports resolve against **their** manifest
(transitive path deps work), and `pub` visibility applies as usual.

## Manifest schema (this slice)

```toml
[package]
name = "app"          # required
version = "0.1.0"     # informational for now
lib = "lib.fern"      # entry module for `import "<name>"` (default)

[dependencies]
helper = { path = "../helper" }                    # local directory
webkit = { url = "https://example.com/webkit.tar.gz", hash = "sha256:…" }  # 64 lowercase hex of the archive bytes
kv = { path = "../kv", capabilities = ["net"] }    # capability grant
```

The parser (`compiler/fern_toml.fern`) is a strict TOML subset — sections,
quoted strings, arrays, inline tables and `#` comments (on their own line
or after a value), each entry on one line — and rejects anything else with a
pointed error. A bare `helper = "1.2.0"` is a versioned (MVS) dependency (see below);
`helper = "1.2"` errors (versions are MAJOR.MINOR.PATCH).

An optional `capabilities = ["net", …]` on any dependency form grants
the dependency the listed v1 capabilities (`net`, `fs`, `env`,
`subprocess`, `time`, `random`, `privileged` — an unknown name is a manifest error).
When the key is present, the checker enforces it by call-graph
reachability (E070); without the key, reaches print as warnings for
now. Grants attenuate: a governed dependency may grant its own
dependencies at most the capabilities it holds itself — an amplifying
grant is a load-time manifest error. See
docs/PACKAGE-CAPABILITIES-BRIEF.md.

## Android apps: `[android]`

An `[android]` table holds the settings of `fern -apk` for an app. Each key is the name of an `-apk-` flag with no prefix and with `_` for `-`:

```toml
[android]
package = "dev.fern.paper"
label = "Paper"
icon = "icon.png"
min_sdk = 26
home = true
permissions = ["INTERNET", "ACCESS_COARSE_LOCATION"]
assets = ["assets/wallpaper.jpg", "assets/Roboto-Regular.ttf"]
```

`fern -apk OUT FILE` reads the table of the `fern.toml` that governs FILE. A flag on the command line takes priority over the table. The paths of `icon`, `banner`, `tile_icon`, `key`, `assets`, `programs` and `dex` are relative to the directory of `fern.toml`.

These keys are strings: `package`, `label`, `icon`, `banner`, `tile_icon`, `key`, `version_name` and `category`. `min_sdk` and `version_code` are numbers. `home`, `tv`, `pip`, `compress`, `cleartext`, `backup`, `debuggable` and `window_content` are true or false. `abi`, `permissions`, `assets`, `programs`, `dex`, `widget`, `features`, `usb`, `aids`, `queries` and `config_changes` are arrays of strings. Any other key is a manifest error.

By default, APKs exclude app data from Android cloud backup and device-to-device transfer. Set `backup = true` under `[android]` or pass `-apk-backup` to enable it. Keep secrets in `android.no_backup_dir` even when the app permits backups.

`window_content = true` lets the accessibility service of the app read the content of the windows of other apps. Without it, the service can draw and act, but it cannot read a screen. With it, Android also sends the service the events of a change to a window or to its content, because the nodes that a service read stay as they were until such an event.

`home = true` makes the app a home screen. Android offers it as the home app. The theme of the app puts the wallpaper of the system behind its window. NativeActivity starts with an opaque window, so the wallpaper stays hidden. `translucent` of `std/android` gives the window a pixel format with an alpha.

The wallpaper then shows through each pixel that the app draws with an alpha below 1. A live wallpaper gets the touches of the home screen from the system. `examples/android/paper` shows the wallpaper in this way.

`dex` gives the DEX files of Java libraries that the app calls, as `-apk-dex` does. `fern -dex OUT FILE...` writes such a file from class files and JAR files. The DEX file of the @jni classes is `classes.dex` in the APK. The files of `dex` come after it, as `classes2.dex`, `classes3.dex` and so on.

`programs` gives Fern programs that the app starts as other processes, as `-apk-program` does. `fern -apk` builds each program as an executable for each ABI. The program `list.fern` is `lib/ABI/liblist.so` in the APK, because Android extracts only files with a library name.

An app with programs sets `extractNativeLibs`, so Android extracts all the libraries at install. `android.program_path(ctx, "list")` gives the path of the executable, and `std/process` or `std/pty` starts it. Those modules can also start an Android executable that the app wrote to its own directories.

### More than one activity: `[[android.activity]]`

```toml
[[android.activity]]
name = "dev.fern.paper.Settings"
label = "Paper settings"
exported = true
wallpaper_settings = true

[[android.activity]]
name = "dev.fern.paper.Share"
exported = true
actions = ["android.intent.action.SEND"]
categories = ["android.intent.category.DEFAULT"]
```

Each `[[android.activity]]` table gives the app one more activity after its first one. No `-apk-` flag gives an activity. The keys are `name` and `label` (strings), `exported` and `wallpaper_settings` (true or false), and `actions`, `categories` and `data` (arrays of strings). Any other key is a manifest error. A table that is not valid is an error, and `fern -apk` writes no APK.

- `name` is the full name of the Java class of the activity, and each table must have it. When the app has a @jni class with that name, the class must extend `android.app.NativeActivity`. For each other name, `fern -apk` writes a class that extends `android.app.NativeActivity`, in a DEX file of its own before the files of `dex`.
- `label` is the name that Android shows for the activity. The default is the label of the app.
- `exported` lets other apps start the activity. The default is false.
- `actions`, `categories` and `data` give the activity one intent filter. A table with `actions` must have `exported = true`, and a table with `categories` or `data` must have `actions`. "Intent filters with data" below tells the items of `data`.
- `wallpaper_settings` makes the activity the settings activity of the live wallpaper of the app: the XML resource of the wallpaper names it in `android:settingsActivity`. The app must have a @jni class that extends `android.service.wallpaper.WallpaperService`, and one table at most can have the key. The wallpaper picker is another app, so give the table `exported = true`.

Each activity is a NativeActivity that loads the library of the app in the process of the app. It has the standard launch mode. The one loop of `std/android` serves all the activities: `internal/stdlib/std/android.fern.md` tells how the loop moves from one activity to the next.

### Intent filters with data: `[[android.intent_filter]]`

```toml
[[android.intent_filter]]
actions = ["android.intent.action.VIEW"]
categories = ["android.intent.category.DEFAULT", "android.intent.category.BROWSABLE"]
data = ["scheme:https", "host:example.com", "path_prefix:/books/"]

[[android.intent_filter]]
actions = ["android.intent.action.SEND"]
categories = ["android.intent.category.DEFAULT"]
data = ["mime:text/plain", "mime:image/*"]
```

Each `[[android.intent_filter]]` table gives the first activity of the app one more intent filter, after its launcher filter. No `-apk-` flag gives an intent filter. The keys are `actions`, `categories` and `data` (arrays of strings) and `label` (a string), and each table must have `actions`. A menu of Android, such as the menu of a selected text, shows the `label` for the filter. Without the key, it shows the label of the activity. A table that is not valid is an error, and `fern -apk` writes no APK.

Each item of `data` is `KIND:VALUE`, and it gives the filter one `data` element with one attribute. The same items are valid in the `data` key of an `[[android.activity]]` table.

| Item | Attribute | The intent must have |
|---|---|---|
| `scheme:https` | `android:scheme` | a URI with that scheme |
| `host:example.com` | `android:host` | a URI with that host |
| `path:/a` | `android:path` | a URI with that path |
| `path_prefix:/a/` | `android:pathPrefix` | a URI whose path starts with the value |
| `path_pattern:/a/.*` | `android:pathPattern` | a URI whose path agrees with the pattern |
| `mime:image/*` | `android:mimeType` | that MIME type |

Android puts together all the `data` elements of one filter. An intent agrees when its scheme is one of the schemes and its host is one of the hosts. Its path must also agree with one of the paths. Use two tables when two sets of URIs must not mix. Android ignores a host in a filter with no scheme, and a path in a filter with no host, so `fern -apk` refuses each. A scheme has lower-case letters, because Android compares it as it is. No item gives a port.

Android starts an activity for an implicit intent only when the filter has the category `android.intent.category.DEFAULT`. A link in a browser also needs `android.intent.category.BROWSABLE`.

`std/android/intents` gives the intent to the loop of the app: its action, its data, its MIME type and its extras. The first activity has the launch mode `singleTask`, so an intent for an app that runs comes to the `onNewIntent` method of the activity. `internal/stdlib/std/android/intents.fern.md` tells how the app gets it.

`widget` gives the app a widget of the home screen. Each string is an item of its row: `text:NAME:LABEL` is a text, and `button:NAME:LABEL` is a button. The app has one @jni class that extends `android.appwidget.AppWidgetProvider`, and `std/android/widget` gives the items their texts and the actions of their taps.

### Permissions, features, the category and USB devices

```toml
[android]
permissions = ["BLUETOOTH_SCAN:neverForLocation", "BLUETOOTH_CONNECT", "BLUETOOTH:maxSdkVersion=30"]
features = ["android.hardware.usb.host:optional", "android.software.midi"]
category = "audio"
usb = ["class=1:subclass=3", "vendor=0x1234:product=0x5678"]
```

Each string of `permissions`, `features` and `usb` is one item. The flags `-apk-permission`, `-apk-feature` and `-apk-usb` take the same items, with commas between them. The options of an item come after its name, each after a colon. An item that is not valid is an error, and `fern -apk` writes no APK.

`permissions` gives a `uses-permission` element for each item. A name with no dot is in `android.permission`. A permission has two options:

- `neverForLocation` sets `android:usesPermissionFlags`. It tells Android that the app does not find the location of the device with the permission. `BLUETOOTH_SCAN` takes it.
- `maxSdkVersion=LEVEL` sets `android:maxSdkVersion`. Android gives the permission only on the API levels to LEVEL.

`features` gives a `uses-feature` element for each item. The name is the full name of the feature. An app store shows the app only to the devices that have each feature. A feature has two options:

- `optional` sets `android:required` to false. The app can run on a device that does not have the feature.
- `version=N` sets `android:version`, the lowest version of the feature that the app needs. N is a decimal number, or a hex number after `0x`. For example, `android.hardware.vulkan.version:version=0x401000` is Vulkan 1.1.

With `tv`, the manifest also has the leanback feature and the touch screen feature, each of them optional. An item of `features` with one of those names replaces that feature.

`category` sets `android:appCategory`. The value is `game`, `audio`, `video`, `image`, `social`, `news`, `maps`, `productivity` or `accessibility`. Android gives Game Mode to an app of the category `game`.

`usb` gives the USB devices that start the activity. When a person attaches a device that agrees with an item, Android offers the app. The app then has access to the device. Each item has one or more of `vendor=N`, `product=N`, `class=N`, `subclass=N` and `protocol=N`, with colons between them. The device must agree with each key of the item.

N is a decimal number, or a hex number after `0x`. For example, `class=1:subclass=3` is each class-compliant MIDI device.

With `usb`, the activity gets an intent filter for `android.hardware.usb.action.USB_DEVICE_ATTACHED` and a `meta-data` element. The APK gets the resource `res/xml/device_filter.xml`, with one `usb-device` element for each item. `usb` does not add the feature `android.hardware.usb.host`. Give it in `features`.

### A card that the phone is for a reader

```toml
[android]
permissions = ["NFC"]
features = ["android.hardware.nfc.hce"]
aids = ["F04645524E01"]
```

An app can also be a VPN. Its service is a `@jni` class that extends `android.net.VpnService`, and `std/android/vpn` gives the IP packets of the phone to the app. `fern -apk` declares the service with the permission `android.permission.BIND_VPN_SERVICE` and the intent filter `android.net.VpnService`.

With Host Card Emulation, the phone answers an NFC reader as a card. The service of the card is a `@jni` class that extends `android.nfc.cardemulation.HostApduService`, and `std/android/hce` gives its commands to the loop of the app. `fern -apk` declares the service with the permission `android.permission.BIND_NFC_SERVICE` and the intent filter `android.nfc.cardemulation.action.HOST_APDU_SERVICE`.

`aids` gives the application identifiers (AIDs) for which the service answers. Each item has 5 to 16 bytes, as hex digits. The flag `-apk-aid` takes the same items, with commas between them. A reader selects the card with one of the identifiers, and Android then gives each command of the reader to the service.

```toml
[android]
queries = ["android.intent.action.MAIN"]
```

From Android 11, an app does not see each other app of the device. `queries` gives the intent actions of the components that the app must see. Each item is the full name of an action. The flag `-apk-query` takes the same items, with commas between them. With the action `android.intent.action.MAIN`, the app sees each app that has a launcher activity. Thus `PackageManager.getPackageInfo` tells the app the version of such an app.

`aids` does not add the permission `NFC` or the feature `android.hardware.nfc.hce`. Give them in `permissions` and `features`. A service with no identifier is an error, and an identifier with no service is an error.

The APK gets the resource `res/xml/apduservice.xml`. It has one `aid-group` element of the category `other`, with one `aid-filter` element for each item. The descriptions that Android shows in the NFC settings are the label of the app. An identifier of a payment card needs the category `payment`, which `fern -apk` does not write.

### Changes of the configuration

```toml
[android]
config_changes = ["uiMode", "locale", "fontScale", "density"]
```

The configuration of a device changes when a person sets the night mode, the languages or the font size. It also changes when a person attaches a keyboard or a display. By default, Android then destroys each activity and makes it again, and the loop of the app ends. `config_changes` names the changes at which Android keeps each activity of the app. `std/android` then gives the change to the app as a `Posted` event of the kind `CONFIGURATION`. The app reads the new values, for example with `night_mode`, and draws its window again.

Each item is a name of `android:configChanges`: `mcc`, `mnc`, `locale`, `touchscreen`, `keyboard`, `keyboardHidden`, `navigation`, `orientation`, `screenLayout`, `uiMode`, `screenSize`, `smallestScreenSize`, `density`, `layoutDirection`, `colorMode`, `grammaticalGender`, `fontWeightAdjustment` and `fontScale`. Each activity has `keyboardHidden`, `orientation` and `screenSize` with no key. The flag `-apk-config-changes` takes the same names, with commas between them. A name that is not in the list is an error, and `fern -apk` writes no APK.

### ABIs

```toml
[android]
abi = ["arm64-v8a"]
```

The APK has a library and each program of `programs` for two ABIs, `arm64-v8a` and `x86_64`. `abi` names the ones that the APK has instead, and the compiler builds only those. A phone of the other ABI does not install the APK. The flag `-apk-abi` takes the same names, with commas between them.

## macOS apps: `[macos]`

A `[macos]` table holds the settings of `fern -app` for an app. Each key is the name of an `-app-` flag with no prefix and with `_` for `-`:

```toml
[macos]
id = "dev.fern.remote"
name = "Remote"
agent = true
local_network = "Remote finds the phone on the local network."
resources = ["assets/icon.png"]
entitlements = ["com.apple.security.network.server"]
cert = "signing/cert.pem"
key = "signing/key.pem"
```

`fern -app OUT.app FILE` reads the table of the `fern.toml` that governs FILE. A flag on the command line takes priority over the table. The paths of `resources`, `cert` and `key` are relative to the directory of `fern.toml`. The keys are `id`, `name`, `version`, `build`, `local_network`, `cert` and `key` (strings), `agent` and `hardened` (true or false), and `resources` and `entitlements` (arrays of strings). Any other key is a manifest error. [MACOS-APP.md](MACOS-APP.md) describes the bundle and its signature.

## Hash-addressed dependencies + `fern -fetch` (slice 2)

A `url` dependency is identified by its **hash**, not its URL — the
`sha256:` of the archive bytes, written as exactly 64 LOWERCASE hex
digits. Every parse boundary (manifest, lock, index) rejects anything
else through `pkgcache.ValidateHash`, so neither an uppercase spelling
nor a path segment can reach the store path. The URL is just a mirror
hint (the Zig/Roc model: trust-on-first-use is closed with zero
infrastructure, an expired domain can't substitute code, and nothing
ever needs re-checking). `fern -fetch [DIR]` is how a build's
dependencies reach the store (`-add url:` and `-resolve` also download
packages, and a build never does): it walks the governing manifest and its dependencies'
manifests transitively, downloads missing archives, verifies each
against its declared hash (a mismatch fails the run and nothing is
unpacked), and unpacks into the per-machine content-addressed store —
`$FERN_CACHE_DIR|<user-cache>/fern/pkgs/<hex>/`, shared by every
project that references the hash. Archives are `.tar.gz` of the
package directory (a single top-level directory is stripped); entries
that escape the root or aren't plain files/dirs are rejected.
`build`/`check`/`interp` read the store and error with a pointer at
`fern -fetch` when a url dependency hasn't been fetched — the compiler
never fetches (the no-build-time-network constraint).

## Vendoring — `fern -vendor` + offline builds (slice 3)

`fern -vendor [DIR]` flattens the whole transitive dependency graph
into `<root>/vendor/<name>/` — one directory per package, keyed by its
manifest `name`, following path dependencies to their directories and
url dependencies to the (already-fetched) content-addressed store.
After vendoring, builds are **fully offline**: the loader resolves
every declared dependency out of `vendor/`, ignoring the deps' original
path/url locations entirely, so a checked-in `vendor/` tree builds with
no network and no external directories. This is the shape
`BOOTSTRAP-RESEARCH.md`'s no-build-time-network constraint wants — the
package manager fetches; the compiler only ever reads `vendor/`.

Names must be unique across the graph (the flat namespace); a collision
between two distinct packages is a hard error. `vendor/` holds source
only (`fern.toml` + `.fern`/`.fern.md`); a nested `vendor/` or dot-dir
in a dependency is skipped. url deps must be `fern -fetch`ed before
vendoring (vendoring copies from the store, it doesn't download).

`fern -vendor` on a **workspace root** vendors the *union* of every
member's external (path/url) dependencies into the root's `vendor/` —
in-tree `workspace = true` deps are skipped (members resolve those by
name). Members then resolve their external deps out of the shared root
`vendor/`, so the whole workspace builds offline from one vendored set.

## Workspaces (slice 4)

A **workspace** is a directory tree of related packages sharing one
root. A `fern.toml` with a `[workspace]` table lists member directories:

```toml
[workspace]
members = ["compiler/lexer", "compiler/parser", "handlers/app"]
```

The root may be workspace-only (no `[package]`) or both a package and a
workspace root. A member depends on another member by name with the
`workspace = true` form — no brittle `../../lexer` path:

```toml
# handlers/app/fern.toml
[package]
name = "app"
[dependencies]
lexer = { workspace = true }        # resolves to the member named "lexer"
```

`import "lexer"` in `app` resolves to the workspace member whose
**package name** is `lexer` (its directory name may differ). Isolation
is unchanged: a member reaches a sibling only if it *declares* the
`workspace = true` dependency — an undeclared `import "lexer"` is still
the usual undeclared-dependency error. This is the shape the eventual
self-hosted compiler wants (lexer / parser / checker / codegen as
sibling members).

`fern -check DIR` understands packages and workspaces: given a
workspace root it type-checks **every member** (each member's `lib`
module, or `main.fern` for an application member), printing an
`ok`/`FAIL` line per member and exiting non-zero if any fail — one
broken package doesn't hide the rest. Given a plain package directory
it checks that package's entry module; given a `.fern` file it is the
original single-entry check. This is the workspace-wide validation the
multi-package compiler wants: one command checks the whole tree.

## Adding a dependency — `fern -add` (slice 5)

`fern -add NAME SPEC [DIR]` appends a declared dependency to the
`fern.toml` governing `DIR` (default `.`), editing the file textually
so comments and formatting survive:

```
fern -add helper path:../helper                          # { path = "../helper" }
fern -add webkit url:https://example.com/webkit.tar.gz   # fetches, records the hash
fern -add lexer  workspace                               # { workspace = true }
fern -add json   version:1.2.0                           # "1.2.0", resolved by -resolve
fern -grant net,time -add kv path:../kv                  # { path = "../kv", capabilities = ["net", "time"] }
fern -grant none -add pure version:2.0.0                 # { version = "2.0.0", capabilities = [] }
```

`-grant` writes a `capabilities` list on any form, in the manifest's
canonical order; `none` writes an empty one, which denies every capability.
Like every driver flag it goes before `-add`'s arguments; written after
them it is refused.
A package named with a `-` is imported by that name and qualified with `_`
in its place: `import "my-lib";` then `my_lib.f()`.

The `url:` form is the ergonomic payoff: you never hand-compute a
`sha256`. `add` downloads the archive, records the hash it observed
(the Zig "write the url, the tool tells you the hash" flow), and leaves
it verified in the content-addressed store — so the immediately
following build works offline and every later `fern -fetch` verifies
against that recorded hash. Adding an already-declared dependency is an
error (edit it by hand to change a source), and the edited manifest is
re-parsed before it's written so a bad edit can never leave a broken
`fern.toml` on disk.

## Resolution + isolation rules

Inside a manifest-governed package, an import resolves in this order:

1. `std/` / `core/` → embedded stdlib (unchanged).
2. `./x` / `../x` → importing-file-relative (unchanged).
3. First segment matches a **`workspace = true` dependency** → the
   workspace member with that package name.
4. First segment matches a **declared dependency**, and a `vendor/`
   tree governs the package → `<vendor-root>/vendor/<name>/`. Vendored
   mode is offline and total: a declared dep missing from `vendor/`
   errors (re-run `fern -vendor`), never a fallback to path/url.
5. First segment matches a **versioned (MVS) dependency** → the version
   pinned in `fern.lock` (a local dir, or a url version in the store).
6. First segment matches a **declared dependency** (no vendor tree) →
   into the dependency's directory (path dep) or content-addressed
   store (url dep). The manifest is the authority: a declared dep wins
   over a same-named sibling file.
7. Otherwise, an existing file at the directory-relative path loads as
   before (so adding a `fern.toml` never breaks a loading program).
8. Nothing matches → error naming the governing `fern.toml` and the
   `[dependencies]` line to add.

Rules 3/5/6/8 are the resolver-side isolation invariant from the
research: a package can only reach dependencies it declares — enforced
in `resolveImport` (`internal/pkg/modload`), not by directory layout.
Vendored mode (rule 4) and workspace mode (rule 3) both preserve it:
only declared deps resolve.

## Versioned dependencies — MVS + `fern.lock` (slice 8)

The research's headline resolution recommendation is **Minimum Version
Selection** (Cox/Go): a dependency declares its *lowest* acceptable
version, and resolution keeps, per package, the *maximum of the
minimums* across the whole transitive graph. The constraint language is
minimum-only (no ranges), so a solution always exists, is the unique
lattice minimum, and is computed by deterministic graph reachability —
no SAT solver, no conflict-explanation UX debt.

```toml
[package]
name = "app"
index = "index.toml"    # the version source
index_key = "ed25519:…" # optional: the key that signs index.toml.sig

[dependencies]
foo = "1.1.0"           # min version; MVS picks the exact one
bar = { version = "1.0.0" }
```

With `index_key`, `fern -resolve` verifies the detached Ed25519
signature in `index.toml.sig` (128 hex digits over the index bytes)
before it reads the index, and refuses a missing, malformed or
non-matching signature. The key is `ed25519:` and 64 lowercase hex
digits of the public key. `fern -index-keygen KEY` makes a key, and
`fern -sign-index -key KEY index.toml` writes the signature. Each
prints the `index_key` line.
`docs/security/PACKAGE-INTEGRITY.md` has the refusals and the key
format.

The **version source** is a plain **index file** (no registry service —
consistent with the shipped hash-addressing), mapping each package's
available versions to a source:

```toml
[foo]
"1.0.0" = { path = "foo-1.0.0" }                       # local monorepo
"1.1.0" = { url = "https://…/foo-1.1.0.tar.gz", hash = "sha256:…" }
[bar]
"1.0.0" = { path = "bar-1.0.0" }
"2.0.0" = { path = "bar-2.0.0" }
```

An index can start with a **serial**, `serial = 42`, above the first
section: 1 to 18 decimal digits with no leading zero. The publisher
increases it with each release of the index. `fern -resolve` writes it
to `fern.lock` as `index_serial = 42`, and a later resolve refuses an
index whose serial is below the recorded serial, or that has no serial.
With `index_key`, the signature covers the serial, so a mirror cannot
serve an older signed index after a lock records a newer one.

`fern -resolve [DIR]` runs MVS over the index (expanding each selected
version's own versioned deps to a fixpoint), fetches + verifies any
url-sourced versions into the content-addressed store, and writes the
chosen `(name, version, source)` set to **`fern.lock`**. A demanded
version absent from the index is a precise error, never a silent
round-up. Example: root wants `foo >= 1.1.0` and `bar >= 1.0.0`, but
`foo@1.1.0` requires `bar >= 2.0.0`, so the lock pins `bar = 2.0.0`.

MVS's minimum-only constraint language cannot express "not 1.9, it's
broken" — deliberately (an upper bound documents a bug instead of fixing
it). The escape hatch is Go's: a top-level **`[exclude]`** table banning
specific versions, applied **only from the manifest `fern -resolve` runs
on** (a dependency's `[exclude]` is ignored, preserving determinism):

```toml
[exclude]
bar = ["1.9.0", "1.9.1"]   # a demand for 1.9.0/1.9.1 rounds up to the
                           # next non-excluded indexed version
```

Excluding every version at or above a demand is a precise error;
excluding a version nothing demands is a no-op.

The build reads only `fern.lock` — never the index or the network (the
no-build-time-network constraint). A versioned dep whose lock is missing
errors pointing at `fern -resolve`; a locked url version absent from the
store errors pointing at `fern -fetch` (which also populates url
versions from a committed lock, for fresh-machine offline builds). MVS
implementation: `compiler/mvs.fern` (semver, index parse, the fixpoint,
lockfile read/write).

## Implementation

The shipped `fern` is the self-hosted compiler, and it implements the whole
surface above: manifest validation (`compiler/fern_toml.fern`), module
loading with `path`, `workspace`, vendored, versioned and `url` dependencies
(`compiler/modloader.fern`), MVS and `fern.lock` (`compiler/mvs.fern`),
`-resolve`, `-check <DIR>`, `-add`, `-fetch` and `-vendor`.

Store-backed dependencies — `url` deps, and versioned deps whose lock source
is a `url` — resolve from the content-addressed store
(`$FERN_CACHE_DIR/pkgs/<hex>/`, else `<user-cache>/fern/pkgs/<hex>/` via
`$XDG_CACHE_HOME`, `$HOME/.cache`, or `$HOME/Library/Caches` on darwin). A
build only reads the store; a missing entry is a diagnostic naming
`fern -fetch`. Populating it is `compiler/pkgfetch.fern`: download over
HTTP(S) with `std/fetch`, check the sha256, gunzip, unpack the tar into a
private directory and rename it into place. `-fetch`, `-add NAME url:…` and
`-resolve` over a `url` index entry all go through it. The pinned stage0
cannot compile `std/fetch`, so only the shipped `fern`
(`compiler/fern_main.fern`) links it, handing it to `fern.fern` as a
`Fetcher`; a build of `fern.fern` alone refuses what needs a download.

The Go oracle keeps its own loader (`internal/pkg/manifest`, `modload`,
`mvs`, `pkgcache`) so its interpreter can run a multi-package program. The
parity tests hold the two to the same behaviour:
`self_host_manifest_parity_test.go` for manifest diagnostics,
`TestSelfHostResolveDifferentialX86_64` for the lock, byte for byte, and
`TestSelfHostCheckWorkspaceDifferentialX86_64` for workspace verdicts.

The package wiring is **additive** — consulted only when a `fern.toml` is
actually present — so the compiler's own manifest-less bootstrap is
byte-for-byte unchanged.
