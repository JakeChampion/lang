import test from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

const supported =
  process.platform === "linux" && ["x64", "arm64"].includes(process.arch);

test(
  "build.sh clears cached podman runtime state",
  { skip: !supported },
  (t) => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), "fractal-build-"));
    t.after(() => fs.rmSync(root, { recursive: true, force: true }));
    const write = (name, text) => {
      const file = path.join(root, name);
      fs.mkdirSync(path.dirname(file), { recursive: true });
      fs.writeFileSync(file, text, { mode: 0o755 });
      return file;
    };
    const script = write(
      "examples/fractal/build.sh",
      fs.readFileSync(new URL("../build.sh", import.meta.url)),
    );
    const fern = write("fern", "#!/bin/sh\n");
    write("examples/showcase/build-assets.sh", "#!/bin/sh\n");
    write("examples/showcase/prepare.mjs", "");
    write(
      "podman/usr/local/bin/podman",
      `#!/bin/sh
if [ -e "$XDG_RUNTIME_DIR/libpod/tmp/pause.pid" ]; then
  echo "cannot set user namespace" >&2
  exit 1
fi
if [ "$1" = save ]; then echo image > "$5"; fi
`,
    );
    const stale = ["xdg/libpod/tmp/pause.pid", "run/state", "tmp/state"].map(
      (name) => write(`podman/${name}`, "1"),
    );
    const layer = write("podman/storage/layer", "kept");

    const env = {
      ...process.env,
      HOME: path.join(root, "home"),
      FERN: fern,
      PODMAN_PREFIX: path.join(root, "podman"),
    };
    delete env.CONTAINER_TOOL;
    const result = spawnSync(script, { env, encoding: "utf8" });

    assert.equal(result.status, 0, result.stderr);
    for (const file of stale) assert.equal(fs.existsSync(file), false, file);
    assert.equal(fs.readFileSync(layer, "utf8"), "kept");
  },
);
