"""Sample pictures, built in memory with Pillow: no files in the repo."""

import io
import struct
import zlib

from PIL import ExifTags, Image


def _save(img: Image.Image, fmt: str, **kw) -> bytes:
    buf = io.BytesIO()
    img.save(buf, format=fmt, **kw)
    return buf.getvalue()


def jpeg(size=(300, 200), color=(200, 60, 40), orientation: int | None = None, gps: bool = False) -> bytes:
    exif = Image.Exif()
    if orientation:
        exif[ExifTags.Base.Orientation] = orientation
    if gps:
        info = exif.get_ifd(ExifTags.IFD.GPSInfo)
        info[ExifTags.GPS.GPSLatitudeRef] = "N"
        info[ExifTags.GPS.GPSLatitude] = (47.0, 22.0, 0.0)
        info[ExifTags.GPS.GPSLongitudeRef] = "E"
        info[ExifTags.GPS.GPSLongitude] = (8.0, 32.0, 0.0)
    return _save(Image.new("RGB", size, color), "JPEG", exif=exif.tobytes())


def png(size=(300, 200), color=(40, 120, 200)) -> bytes:
    return _save(Image.new("RGB", size, color), "PNG")


def gif_two_frames(size=(60, 40)) -> bytes:
    """An animated GIF: red, then blue."""
    first, second = Image.new("RGB", size, (255, 0, 0)), Image.new("RGB", size, (0, 0, 255))
    return _save(first, "GIF", save_all=True, append_images=[second], duration=100, loop=0)


def heic(size=(300, 200), color=(10, 160, 90)) -> bytes:
    import pillow_heif

    pillow_heif.register_heif_opener()
    return _save(Image.new("RGB", size, color), "HEIF")


def png_bomb(edge=20000) -> bytes:
    """A valid, single-colour PNG of edge × edge pixels (1 bit grey): tiny on disk, huge in memory."""

    def chunk(kind: bytes, data: bytes) -> bytes:
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))

    row = b"\0" * (1 + (edge + 7) // 8)
    packer = zlib.compressobj(9)
    idat = b"".join(packer.compress(row) for _ in range(edge)) + packer.flush()
    header = struct.pack(">IIBBBBB", edge, edge, 1, 0, 0, 0, 0)
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header) + chunk(b"IDAT", idat) + chunk(b"IEND", b"")


def jpeg_broken_exif() -> bytes:
    """A JPEG turned by its EXIF orientation whose XResolution, a rational, is stored as text: Pillow fails writing
    the EXIF back after turning it."""

    entries = [(0x0112, 3, 1, struct.pack("<H", 6)), (0x011A, 2, 4, b"abc\0")]
    ifd = struct.pack("<H", len(entries))
    for tag, kind, count, value in entries:
        ifd += struct.pack("<HHI", tag, kind, count) + value.ljust(4, b"\0")
    tiff = b"II*\0" + struct.pack("<I", 8) + ifd + b"\0\0\0\0"
    return _save(Image.new("RGB", (30, 20), (200, 60, 40)), "JPEG", exif=b"Exif\0\0" + tiff)


def opened(data: bytes) -> Image.Image:
    img = Image.open(io.BytesIO(data))
    img.load()
    return img
