"""Writes the sample pictures of tests/picture_samples.py as files, so the Go tests read the same inputs the Python
tests build in memory. Run once from the repository root (the files are committed):

    venv/bin/python backend-go/internal/pictures/testdata/make_samples.py
"""

import math
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parents[4]
sys.path.insert(0, str(ROOT / "tests"))

import picture_samples as samples  # noqa: E402
from PIL import Image  # noqa: E402

SAMPLES = {
    # test_pictures.py, in the order the tests use them
    "jpeg.jpg": lambda: samples.jpeg(),
    "jpeg_3000x1000_orientation6_gps.jpg": lambda: samples.jpeg(size=(3000, 1000), orientation=6, gps=True),
    "heic.heic": lambda: samples.heic(),
    "gif_two_frames.gif": lambda: samples.gif_two_frames(),
    "jpeg_800x600.jpg": lambda: samples.jpeg(size=(800, 600)),
    "png_bomb.png": lambda: samples.png_bomb(),
    "jpeg_broken_exif.jpg": lambda: samples.jpeg_broken_exif(),
    # Just over Pillow's MAX_IMAGE_PIXELS (test_picture_just_over_the_pixel_limit_is_refused)
    "png_just_over_the_pixel_limit.png": lambda: samples.png_bomb(math.isqrt(Image.MAX_IMAGE_PIXELS) + 1),
    "png.png": lambda: samples.png(),
    "jpeg_2000x1500.jpg": lambda: samples.jpeg(size=(2000, 1500)),
    # Not from picture_samples.py: three stray bytes before a marker, a warning libjpeg gives and Pillow ignores
    "jpeg_stray_bytes.jpg": lambda: stray_bytes(samples.jpeg()),
    # Not from picture_samples.py: AVIF, which libheif opens too, but pictures.py does not ask Pillow for
    "avif.avif": lambda: samples._save(Image.new("RGB", (300, 200), (10, 160, 90)), "AVIF"),
}


def stray_bytes(data: bytes) -> bytes:
    at = data.index(b"\xff\xdb")
    return data[:at] + b"\0\0\0" + data[at:]


here = pathlib.Path(__file__).parent
for name, make in SAMPLES.items():
    (here / name).write_bytes(make())
    print(name)
