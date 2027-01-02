// Astro + Starlight config for the Fern documentation site.
//
// The site is at the root of fern-lang.netlify.app, with the playground
// bundle at /playground/.
//
// Four top-level sections in the sidebar:
//   - Tutorial: narrative learn-the-language pages, ordered.
//   - HTTP guide: serving and calling HTTP, basic to advanced, ordered.
//   - Reference: syntax + types + tooling.
//   - Stdlib: auto-generated from internal/stdlib/*.fern by
//     `fern -doc`; pages exist under src/content/docs/stdlib/
//     after that build step, and `stdlibSidebar()` groups whatever
//     it finds there by purpose. A clean checkout where it
//     hasn't run keeps the section, with just its overview link.

import { existsSync, readFileSync, readdirSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { defineConfig } from "astro/config";
import mdx from "@astrojs/mdx";
import starlight from "@astrojs/starlight";

import { playgroundLinks } from "./src/lib/ec-playground-link.mjs";
import { stdlibItems } from "./src/lib/stdlib-sidebar.mjs";

// A Netlify deploy preview sets SITE_URL to its own origin.
const siteUrl = process.env.SITE_URL ?? "https://fern-lang.netlify.app";

// One-line summary reused for the meta description, the Open Graph
// card, and Starlight's own `description` — so search results, chat
// unfurls, and the site itself all say the same thing.
const tagline =
  "Fern is a small statically typed language that compiles to a fast standalone binary — or to WebAssembly, from the same source. No runtime, no garbage collector, nothing else to install.";

// Social-card image. Crawlers won't resolve a relative URL, so this has to
// be absolute, on the origin of this deploy. Rendered by `npm run og` from
// src/assets/og-card.svg.
const ogImage = `${siteUrl.replace(/\/$/, "")}/og.png`;

// Load the real Fern TextMate grammar (the same one the VS Code
// extension ships) so ```fern code fences highlight as actual Fern
// rather than borrowing TypeScript's grammar. Read from the repo
// source so the grammar has a single source of truth — editing the
// extension's grammar updates the docs colours too.
// Standard-library sidebar, grouped by what a module is for.
// `autogenerate` gives one flat alphabetical run of ~70 pages, which is
// a list to scroll rather than a thing to browse. Membership is keyed by
// module slug; anything `fern -doc` emits that isn't listed here still shows
// up, under "Other", so a new stdlib module is never invisible — it just
// wants a home.
const STDLIB_GROUPS = [
  ["Text", ["ansi", "bidi", "builder", "email", "encoding", "encoding_indexes", "format", "glob", "hyphen", "hyphen_da", "hyphen_de", "hyphen_en_gb", "hyphen_en_us", "hyphen_es", "hyphen_fr", "hyphen_it", "hyphen_nl", "hyphen_pl", "hyphen_pt", "hyphen_uk", "i18n", "linebreak", "linebreak_table", "linediff", "paragraph", "pcre", "pcre_scriptdata", "peg", "regex", "shape", "shape_indic", "shape_presentation", "shape_universal", "strdist", "string",
    "table", "textwrap", "typeset", "unicode", "utf8"]],
  ["Data & encoding", ["aztec", "aztec_scan", "barcode", "barcode_scan", "base32", "base64", "binary", "brotli", "brotli_dictionary", "brotli_encoder", "bzip2", "codec", "crypto", "crypto_aead", "crypto_aes", "crypto_aes_gcm", "crypto_argon2id", "crypto_blake2s", "crypto_chacha20poly1305", "crypto_legacy_des", "crypto_legacy_rc4",
    "crypto_ecdsa", "crypto_ed25519", "crypto_field25519", "crypto_hpke", "crypto_mldsa", "crypto_mlkem768", "crypto_montgomery", "crypto_p256", "crypto_rsa", "crypto_scrypt", "crypto_secret", "crypto_sha2", "crypto_stream", "crypto_x25519", "css", "csv", "datamatrix", "datamatrix_scan", "deflate", "deflate_zlib", "epub", "epub_flow", "epub_page", "etc2", "exif", "fax", "fdt", "gif", "hash", "hash_bsd_sum", "hash_cksum", "hash_crc32", "hash_sysv_sum", "hex", "icc", "jbig2", "jpeg", "jpeg2000", "json", "jxl", "jxl_blocks", "jxl_canvas", "jxl_color", "jxl_decode", "jxl_enlarge", "jxl_entropy", "jxl_frame", "jxl_header", "jxl_layer", "jxl_modular", "jxl_noise", "jxl_patches", "jxl_splines", "jxl_transform", "jxl_weights", "lz4", "lzw", "markdown", "markdown_blocks", "markdown_entities", "markdown_inlines", "markdown_nodes", "markdown_refs", "markdown_table_row", "markdown_tables", "markdown_tags", "markdown_utf8", "mq", "mvt", "pdf", "pdf_cmap", "pdf_cmap_tables", "pdf_field", "pdf_font", "pdf_func", "pdf_read", "pdf_render", "pdf_text", "pdf417", "pdf417_scan", "pmtiles", "png", "protobuf", "pvh", "qoi", "qr", "qr_scan", "raster", "reedsolomon", "semver", "svg", "tessellate", "truetype", "type1", "url", "uuid", "vector", "vision", "vision_page", "webp", "woff", "xml", "xz", "zip", "zstd"]],
  ["Audio", ["audio_aiff", "audio_au", "audio_linear", "audio_linear_file", "audio_caf", "audio_caf_chunks", "audio_caf_file", "audio_caf_metadata", "audio_caf_source_chunks", "audio_caf_linear", "audio_alac", "audio_alac_layout", "audio_alac_bits", "audio_alac_config", "audio_alac_entropy", "audio_alac_predict", "audio_vorbisfile", "audio_vorbisfile_file", "audio_vorbisfile_seek", "audio_vorbisfile_input", "audio_vorbisfile_timing", "audio_vorbis", "audio_vorbis_bits", "audio_vorbis_codebook", "audio_vorbis_dsp", "audio_vorbis_floor0", "audio_vorbis_floor1", "audio_vorbis_headers", "audio_vorbis_packet", "audio_vorbis_residue", "audio_vorbis_setup", "audio_vorbis_tables", "audio_vorbis_types", "audio_aac", "audio_aac_bits", "audio_aac_config", "audio_aac_dsp", "audio_aac_ics", "audio_aac_ps", "audio_aac_sbr", "audio_aac_sbr_codes", "audio_aac_sbr_tables", "audio_aac_stereo", "audio_aac_tables", "audio_aac_tns", "audio_ogg", "audio_ogg_tables", "audio_opusfile", "audio_opusfile_file", "audio_opusfile_headers", "audio_opusfile_input", "audio_opusfile_packets", "audio_opusfile_timing", "audio_file", "audio_flac", "audio_flac_encoder", "audio_flac_plan", "audio_flac_lpc", "audio_flac_bitwriter", "audio_flac_checksum", "audio_flac_file", "audio_flac_input", "audio_flac_seek", "audio_mp4", "audio_mp4_cursor", "audio_mp4_file", "audio_mp4_source", "audio_mp4_alac", "audio_mp4_index", "audio_mp4_fragments", "audio_mp4_entries", "audio_mp4_presentation", "audio_mp4_boxes", "audio_mp4_config", "audio_mp4_tables", "audio_mp4_time", "audio_mp1", "audio_mp2", "audio_mp2_header", "audio_mp2_layer", "audio_mp2_tables", "audio_mp3", "audio_mp3_file", "audio_mp3_input", "audio_mpeg_input", "audio_mpeg_seek", "audio_mpeg_crc", "audio_mp3_metadata", "audio_mp3_seek", "audio_mp3_bits", "audio_mp3_codes", "audio_mp3_encoder", "audio_mp3_header", "audio_mp3_framing", "audio_mp3_spectral", "audio_mp3_synthesis", "audio_mp3_tables", "audio_mp3_window", "audio_pcm", "audio_source", "audio_tags", "audio_tempo", "audio_eq", "audio_spectrum", "audio_qoa", "audio_wavpack", "audio_wavpack_bits", "audio_wavpack_block", "audio_wavpack_config", "audio_wavpack_entropy", "audio_wavpack_extend", "audio_wavpack_packet", "audio_wavpack_predict", "audio_wavpack_tables", "audio_wavpack_tags", "audio_wavpack_tags_input", "audio_wavpack_input", "audio_wavpack_file", "audio_wav", "audio_wire", "opus", "opus_bands", "opus_celt", "opus_celt_encoder", "opus_energy", "opus_encoder_modes", "opus_mdct", "opus_modes", "opus_multistream", "opus_packet", "opus_pitch", "opus_playback", "opus_pvq", "opus_pvq_table", "opus_range", "opus_silk", "opus_silk_core", "opus_packet_encoder", "opus_silk_activity", "opus_silk_analysis", "opus_silk_encoder", "opus_silk_frame", "opus_silk_lag", "opus_silk_ltp", "opus_silk_quantize", "opus_silk_shape", "opus_silk_entropy", "opus_silk_loss", "opus_silk_math", "opus_silk_noise", "opus_silk_output", "opus_silk_predict", "opus_silk_resample", "opus_silk_stereo", "opus_silk_tables", "opus_rate", "opus_vq"]],
  ["Model inference", ["ai_safetensors", "ai_gguf", "ai_tensor", "ai_tokenizer", "ai_decoder", "ai_chat", "ai_sample", "ai_generate", "ai_picture", "ai_scene", "ai_clip", "ai_files", "ai_install", "ai_session"]],
  ["Collections & errors", ["array", "constmap", "error", "iter", "map", "ndarray", "option",
    "result", "ordmap", "ordset", "pmap", "pset", "pvec"]],
  ["Video", ["video_avc", "video_avc_input", "video_hevc", "video_hevc_input", "video_hevc_pps", "video_vp9", "video_vp9_configuration", "video_av1", "video_av1_annex_b", "video_av1_annex_b_input", "video_av1_sequence", "video_av1_metadata", "video_av1_configuration", "video_frame", "video_playback_clock", "video_ivf", "video_ivf_input", "video_nal", "video_nal_input", "video_qtrle", "video_mp4", "video_mp4_file", "video_mp4_timing"]],
  ["Traits", ["cmp", "convert", "mem", "ops"]],
  ["Numbers", ["bigint", "f32", "f64", "f64_text", "i16", "i32", "i64", "math", "num", "number_parse", "rand", "rand_pcg", "simd", "u16",
    "u32", "u64", "u8", "usize"]],
  ["Files, I/O & time", ["async", "async_park", "cli", "dotenv", "envflag", "errno", "cpio", "dma", "elf", "filemode", "filesystem", "filetime", "frames", "io", "io_traits", "io_buffered", "io_standard", "ip", "ip_packet", "kv", "pagetable", "poll", "process", "pty", "raw", "reactor", "tcp", "tcp_conn", "user_process", "virtio", "virtio_blk", "virtio_net", "virtio_rng",
    "identity", "log", "mitigations", "path", "process_child", "signal", "signal_names", "stream", "supervisor", "system", "terminal", "time", "clock", "tz", "workdir", "worker", "xattr"]],
  ["Networking", ["dns", "fetch", "headers", "http", "http_accesslog", "http_auth", "http_cache", "http_compress", "http_cookie", "http_cors", "http_form", "http_forwarded", "http_grpc", "http_h2", "http_h2_frame", "http_h3", "http_h3q", "http_hpack", "http_huffman", "http_multipart", "http_qpack", "http_requestid", "http_router", "http_sse", "http_static", "http_testing", "http_trace", "http_websocket", "mdns", "metrics", "net", "noise", "platform", "publicsuffix", "quic_conn", "quic_frames", "quic_packet", "quic_params", "quic_recovery", "quic_streams", "serve", "tcp_serve",
    "tls", "tls_alert", "tls_client", "tls_der", "tls_handshake", "tls_identity", "tls_keyschedule", "tls_keyshare", "tls_ktls", "tls_message", "tls_mozilla", "tls_ocsp", "tls_pem", "tls_record", "tls_server", "tls_sigscheme", "tls_suites", "tls_tls12", "tls_verify", "tls_x509", "user_net", "wasi_http", "wireguard", "wireguard_config"]],
  ["Testing", ["bench", "fuzz", "mock_platform", "prop", "sim", "sim_fetch", "sim_platform", "test"]],
  ["WebAssembly", ["wasm_component", "wasm_convert", "wasm_encode",
    "wasm_imports", "wasm_inst", "wasm_leb128", "wasm_memory",
    "wasm_module", "wasm_numeric", "wasm_sections"]],
  ["Interop", ["android", "android_access", "android_attestation", "android_audio", "android_audio_capabilities", "android_audio_codec", "android_audio_playback", "android_bindings", "android_ble", "android_ble_bindings", "android_ble_peripheral", "android_ble_peripheral_bindings", "android_browse", "android_browse_bindings", "android_camera", "android_clipboard", "android_calendar", "android_calendar_bindings", "android_contacts", "android_clipboard_bindings", "android_contacts_bindings", "android_download", "android_download_bindings", "android_draw", "android_exoplayer", "android_exoplayer_bindings", "android_focus", "android_focus_bindings", "android_folder", "android_folder_bindings", "android_font", "android_fonts", "android_geocoder", "android_geocoder_bindings", "android_gl", "android_handler", "android_handler_bindings", "android_hce", "android_hce_bindings", "android_icons", "android_image", "android_installer", "android_installer_bindings", "android_ime", "android_ime_access", "android_intents", "android_intents_bindings", "android_job", "android_job_bindings", "android_keyboard", "android_keystore", "android_keystore_bindings", "android_launch", "android_letters", "android_location", "android_location_bindings", "android_media", "android_media_bindings", "android_mesh", "android_motion", "android_native_window", "android_network", "android_network_bindings", "android_nfc", "android_nfc_bindings", "android_noisy", "android_noisy_bindings", "android_notify", "android_overlay", "android_notify_bindings", "android_overlay_bindings", "android_p2p", "android_p2p_bindings", "android_photos", "android_photos_bindings", "android_player", "android_player_bindings", "android_property", "android_sensors", "android_sensors_bindings", "android_service", "android_service_bindings", "android_session", "android_session_bindings", "android_shortcuts", "android_shortcuts_bindings", "android_speech", "android_speech_bindings", "android_testkit", "android_text", "android_thermal", "android_tile", "android_tile_bindings", "android_trace", "android_ui", "android_ui_app", "android_ui_painter", "android_ui_scene", "android_ui_sim", "android_ui_web", "android_widget", "android_widget_bindings", "android_vibrator", "android_vibrator_bindings", "android_video", "android_video_capabilities", "android_video_capabilities_bindings", "android_video_extractor", "android_video_muxer", "android_video_player", "android_video_source", "android_video_source_bindings", "android_voice", "android_voice_bindings", "android_vpn", "android_vpn_bindings", "android_wallpaper", "android_watchnext", "android_watchnext_bindings", "atomic", "classfile", "ffi", "handover", "jni", "jni_bind", "keychain", "objc"]],
];

// Reads what `fern -doc` actually emitted rather than trusting the table
// above, so a clean checkout (pages gitignored, generator not yet run)
// degrades to just the overview link instead of a sidebar full of 404s.
function stdlibSidebar() {
  const dir = fileURLToPath(new URL("./src/content/docs/stdlib", import.meta.url));
  const present = new Set(
    (existsSync(dir) ? readdirSync(dir) : [])
      .filter((f) => f.endsWith(".md") && f !== "index.md")
      .map((f) => f.slice(0, -3)),
  );

  const items = [
    { label: "Overview", link: "/stdlib/" },
    { label: "All functions", link: "/stdlib/functions/" },
  ];
  const grouped = new Set();

  for (const [label, slugs] of STDLIB_GROUPS) {
    const found = slugs.filter((s) => present.has(s));
    found.forEach((s) => grouped.add(s));
    if (found.length === 0) continue;
    items.push({ label, collapsed: true, items: stdlibItems(found) });
  }

  const ungrouped = [...present].filter((s) => !grouped.has(s)).sort();
  if (ungrouped.length > 0) {
    items.push({
      label: "Other",
      collapsed: true,
      items: stdlibItems(ungrouped),
    });
  }
  return items;
}

// The token colours, shared with the playground editor so a snippet and a
// code fence colour the same token the same way.
const fernThemes = JSON.parse(
  readFileSync(
    fileURLToPath(new URL("../web/editor/fern-themes.json", import.meta.url)),
    "utf8",
  ),
);

const fernGrammar = JSON.parse(
  readFileSync(
    fileURLToPath(
      new URL(
        "../editors/vscode/syntaxes/fern.tmLanguage.json",
        import.meta.url,
      ),
    ),
    "utf8",
  ),
);

export default defineConfig({
  site: siteUrl,
  trailingSlash: "ignore",
  integrations: [
    starlight({
      title: "Fern",
      // The site title "Fern" is next to the logo, so the image is decoration.
      logo: {
        src: "./src/assets/fern-logo.svg",
        alt: "",
      },
      description: tagline,
      // The Open Graph / Twitter card tags Starlight doesn't emit itself.
      // (The two webfonts are self-hosted — see ./src/styles/fonts.css in
      // `customCss` below.)
      head: [
        {
          tag: "meta",
          attrs: { property: "og:type", content: "website" },
        },
        {
          tag: "meta",
          attrs: { property: "og:site_name", content: "Fern" },
        },
        {
          tag: "meta",
          attrs: { property: "og:description", content: tagline },
        },
        {
          tag: "meta",
          attrs: { property: "og:image", content: ogImage },
        },
        {
          tag: "meta",
          attrs: { property: "og:image:width", content: "1200" },
        },
        {
          tag: "meta",
          attrs: { property: "og:image:height", content: "630" },
        },
        {
          tag: "meta",
          attrs: { property: "og:image:alt", content: tagline },
        },
        {
          tag: "meta",
          attrs: { name: "twitter:card", content: "summary_large_image" },
        },
        {
          tag: "meta",
          attrs: { name: "twitter:image", content: ogImage },
        },
        {
          tag: "meta",
          attrs: { name: "theme-color", content: "#143026" },
        },
      ],
      // Register Fern's own TextMate grammar (loaded above) so ```fern
      // fences get language-accurate highlighting — method receivers,
      // `match`, sized integer types, generics, f-strings, and the
      // pipe operator all colour correctly instead of being approximated
      // by TypeScript's grammar.
      expressiveCode: {
        themes: fernThemes,
        shiki: {
          langs: [fernGrammar],
        },
        // Match the site's own chrome: the same hairline radius the
        // specimen panels use, and code set in IBM Plex Mono via the
        // shared `--sl-font-mono` token rather than a second stack.
        styleOverrides: {
          borderRadius: "0.4rem",
          codeFontFamily: "var(--sl-font-mono)",
          uiFontFamily: "var(--sl-font-mono)",
          frames: {
            frameBoxShadowCssValue: "none",
          },
        },
      },
      social: [
        {
          icon: "github",
          label: "GitHub",
          href: "https://github.com/JakeChampion/lang",
        },
      ],
      sidebar: [
        { label: "Overview", link: "/" },
        { label: "Why Fern", link: "/why/" },
        { label: "Coming from Go, Rust or TypeScript", link: "/compare/" },
        // Starlight 0.39 removed the `{label, autogenerate}`
        // shorthand — groups now wrap autogenerate inside their
        // items list. Same end result; one extra layer.
        {
          label: "Tutorial",
          items: [{ autogenerate: { directory: "tutorial" } }],
        },
        {
          label: "HTTP guide",
          items: [{ autogenerate: { directory: "http" } }],
        },
        {
          label: "Android guide",
          items: [{ autogenerate: { directory: "android" } }],
        },
        { label: "Cookbook", link: "/cookbook/" },
        {
          label: "Reference",
          items: [{ autogenerate: { directory: "reference" } }],
        },
        { label: "Error codes", link: "/errors/" },
        {
          label: "Standard library",
          items: stdlibSidebar(),
        },
        { label: "Coreutils", link: "/coreutils/" },
        { label: "Benchmarks", link: "/benchmarks/" },
        { label: "Releases", link: "/releases/" },
        { label: "Contributing", link: "/contributing/" },
        {
          label: "Playground",
          link: "/playground/",
          attrs: { target: "_blank" },
        },
      ],
      // fonts.css first: the @font-face rules it generates are what
      // fern.css's `--fern-font-display` / `--fern-font-mono` stacks
      // resolve to. Both are bundled into the same stylesheet, so this is
      // one request rather than the three (two preconnects + a
      // cross-origin stylesheet) the Google Fonts link used to cost.
      customCss: ["./src/styles/fonts.css", "./src/styles/fern.css"],
      routeMiddleware: "./src/routeData.ts",
      lastUpdated: true,
      editLink: {
        baseUrl:
          "https://github.com/JakeChampion/lang/edit/main/site/",
      },
    }),
    // Starlight adds MDX itself unless the config has it. In Astro 6 the
    // MDX integration takes `gfm` from `markdown.gfm`, which is now unset,
    // so without this an .mdx page renders no tables. After Starlight, as
    // its docs require.
    // After Starlight, so its plugin runs after Expressive Code, and before
    // MDX, which takes the Markdown plugins when it starts.
    playgroundLinks(),
    mdx({ gfm: true, optimize: true }),
  ],
});
