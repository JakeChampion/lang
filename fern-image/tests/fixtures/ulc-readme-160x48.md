# ULC2 documentation screenshot

The 160 × 48 RGB crop shows the heading and opening text of the Fern ULC2 README rendered in Chromium. The source text is distributed under the example’s public-domain dedication. The antialiased glyphs and white background provide a text-screen workload for QOI. [Source revision](https://github.com/JakeChampion/lang/blob/0567562011509471d20016f85e99fcbebd496d74/examples/ulc/README.md) · [License](https://github.com/JakeChampion/lang/blob/0567562011509471d20016f85e99fcbebd496d74/examples/ulc/LICENSE)

The capture used Chromium 156.0.8078.79 on Debian Linux and DejaVu Sans Mono Book. The font file had SHA-256 `54bf827eb99404e8f430c330ad30f063334f637eba0109b6a18d4f566a8e9dd8`. The checked-in pixels let the suite run offline without a browser or a font installation.

Run this from the repository root with Python, Playwright, Pillow and the matching Chromium and font installed.

```python
from hashlib import sha256
from html import escape
from io import BytesIO
from pathlib import Path
from subprocess import check_output

from PIL import Image
from playwright.sync_api import sync_playwright

source = check_output(["git", "show", "0567562011509471d20016f85e99fcbebd496d74:examples/ulc/README.md"])
assert sha256(source).hexdigest() == "eccfaaf45939d06539c64952c873b3cb30c42cc9e089c00f692295498a266ca0"
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path="/usr/bin/chromium",
        args=["--disable-dev-shm-usage", "--force-color-profile=srgb", "--font-render-hinting=none"])
    page = browser.new_page(viewport={"width": 640, "height": 480}, device_scale_factor=1)
    page.set_content('<pre style="font: 13px DejaVu Sans Mono; margin: 0">' + escape(source.decode()) + '</pre>')
    png = page.screenshot(clip={"x": 8, "y": 6, "width": 160, "height": 48})
    browser.close()
rgb = Image.open(BytesIO(png)).convert("RGB").tobytes()
assert sha256(rgb).hexdigest() == "0a563be7e30194dfa139d900b447a2a5294e61ca114dc469247b6ca1067c80bb"
Path("fern-image/tests/fixtures/ulc-readme-160x48.rgb").write_bytes(rgb)
```
