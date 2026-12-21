#!/usr/bin/env node
// The nightly release builds a set of APKs. Its notes and the "Download the
// apps" page of the site must each name that set, and no other APK.
import { readFileSync } from "node:fs";

const release = readFileSync(".github/workflows/release.yml", "utf8");
const page = readFileSync("site/src/content/docs/android/apps.md", "utf8");

const names = (text, pattern) => [...new Set([...text.matchAll(pattern)].map((m) => m[1]))].sort();

const built = names(release, /-apk dist\/apk\/(fern-[a-z-]+\.apk)/g);
const noted = names(release, /\| `(fern-[a-z-]+\.apk)`/g);
const linked = names(page, /releases\/download\/nightly\/(fern-[a-z-]+\.apk)/g);
const shown = names(page, /\[`(fern-[a-z-]+\.apk)`\]/g);

let failed = false;
const same = (what, got) => {
  if (got.join() !== built.join()) {
    console.error(`${what} names [${got.join(", ")}], the release builds [${built.join(", ")}]`);
    failed = true;
  }
};
if (built.length === 0) {
  console.error("found no APK in the build step of release.yml");
  failed = true;
}
same("the notes of the release", noted);
same("the links of the apps page", linked);
same("the table of the apps page", shown);
if (failed) process.exit(1);
console.log(`apps page: ${built.length} APKs agree`);
