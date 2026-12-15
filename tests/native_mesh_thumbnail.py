"""Compile and run the portable textured mesh thumbnail contract."""
from pathlib import Path
import base64
import shutil
import struct
import subprocess
import tempfile
import zlib

ROOT = Path(__file__).resolve().parents[1]


def png_chunk(kind: bytes, value: bytes) -> bytes:
    return struct.pack(">I", len(value)) + kind + value + struct.pack(">I", zlib.crc32(kind + value))


def fixture_png() -> str:
    # Opposite rows and columns make orientation visible. Width 3 also checks
    # that sampling honors the decoder's padded four-pixel row stride.
    header = png_chunk(b"IHDR", struct.pack(">IIBBBBB", 3, 2, 8, 2, 0, 0, 0))
    rows = b"\0" + bytes([255, 0, 0, 0, 255, 0, 255, 255, 0])
    rows += b"\0" + bytes([0, 0, 255, 255, 255, 255, 255, 0, 255])
    data = png_chunk(b"IDAT", zlib.compress(rows))
    return base64.b64encode(b"\x89PNG\r\n\x1a\n" + header + data + png_chunk(b"IEND", b"")).decode()


def fixture_transparent_png() -> str:
    header = png_chunk(b"IHDR", struct.pack(">IIBBBBB", 2, 2, 8, 6, 0, 0, 0))
    pixels = bytes([255, 255, 255, 128]) * 2
    rows = b"\0" + pixels + b"\0" + pixels
    data = png_chunk(b"IDAT", zlib.compress(rows))
    return base64.b64encode(b"\x89PNG\r\n\x1a\n" + header + data + png_chunk(b"IEND", b"")).decode()


def main() -> None:
    compiler = next((shutil.which(name) for name in ("clang++", "g++", "c++") if shutil.which(name)), None)
    if compiler is None:
        raise RuntimeError("a C++17 compiler is required for the native mesh thumbnail check")
    with tempfile.TemporaryDirectory(prefix="vibereal-mesh-thumbnail-") as temporary:
        executable = Path(temporary) / "native-mesh-thumbnail"
        subprocess.run(
            [compiler, "-std=c++17", "-Wall", "-Wextra", "-Werror", "-Wno-misleading-indentation",
             str(ROOT / "tests/native_mesh_thumbnail.cpp"),
             str(ROOT / "native/desktop/shared/mesh_thumbnail.cpp"),
             str(ROOT / "native/desktop/shared/game_ui_paint.cpp"),
             str(ROOT / "native/desktop/shared/game_ui_png.cpp"),
             "-o", str(executable)],
            check=True,
            cwd=ROOT,
        )
        subprocess.run([str(executable), fixture_png(), fixture_transparent_png()], check=True, cwd=ROOT)
    print("PASS: textured mesh thumbnail, UV origin and fallback contract")


if __name__ == "__main__":
    main()
