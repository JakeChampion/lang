# Eileen Collins portrait

NASA photographed astronaut Eileen Collins. Scikit-image 0.25.2 distributes the 512 × 512 RGB portrait and identifies it as public domain with no known copyright restrictions. [NASA image](https://flic.kr/p/r9qvLn) · [Scikit-image provenance](https://github.com/scikit-image/scikit-image/blob/v0.25.2/skimage/data/_fetchers.py#L382-L401) · [Source PNG](https://raw.githubusercontent.com/scikit-image/scikit-image/v0.25.2/skimage/data/astronaut.png)

The QOI fixture stores 32 × 32 RGB pixels in row-major order. Each output pixel copies the source pixel at the center sample of a 16 × 16 block, using offset 8 on each axis. The suite reads the checked-in bytes offline.

To reproduce the fixture from the source PNG with Pillow, run the following in this directory.

```python
from hashlib import sha256
from pathlib import Path
from PIL import Image

source = Path("astronaut.png")
assert sha256(source.read_bytes()).hexdigest() == "88431cd9653ccd539741b555fb0a46b61558b301d4110412b5bc28b5e3ea6cb5"
with Image.open(source) as image:
    assert image.mode == "RGB" and image.size == (512, 512)
    rgb = bytes(channel for y in range(8, 512, 16) for x in range(8, 512, 16)
                for channel in image.getpixel((x, y)))
assert sha256(rgb).hexdigest() == "de7644cedc754783efd9d94dbe8989a4a7ed48868ca0f14c1f454331fbf4d36d"
Path("astronaut-32x32.rgb").write_bytes(rgb)
```
