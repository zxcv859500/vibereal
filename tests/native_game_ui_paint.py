"""CPU-only JS projection -> native paint plan -> canonical PNG regression.

No native window, graphics device, credential store, or production output is used.
"""
from pathlib import Path
import base64
import json
import os
import struct
import subprocess
import sys
import tempfile
import zlib

ROOT = Path(__file__).resolve().parents[1]


def fixtures():
    def chunk(kind, data):
        return struct.pack('>I', len(data)) + kind + data + struct.pack('>I', zlib.crc32(kind + data))

    def png(width, height, depth, color, rows, before=(), middle=False):
        header = chunk(b'IHDR', struct.pack('>IIBBBBB', width, height, depth, color, 0, 0, 0))
        data = zlib.compress(rows)
        body = chunk(b'IDAT', data)
        if middle:
            half = len(data) // 2
            body = chunk(b'IDAT', data[:half]) + chunk(b'tEXt', b'key\0value') + chunk(b'IDAT', data[half:])
        return b'\x89PNG\r\n\x1a\n' + header + b''.join(before) + body + chunk(b'IEND', b'')

    result = []

    def add(name, width, height, data, expected=(), reject=False):
        result.append(dict(name=name, width=width, height=height,
                           png=base64.b64encode(data).decode(), expected=list(expected), reject=reject))

    row = bytes([0, 255, 0, 0, 255, 0, 255, 0, 128])
    rgba = png(2, 1, 8, 6, row)
    add('RGBA8 alpha', 2, 1, rgba, [255, 0, 0, 255, 0, 128, 0, 128])
    add('UV origin rows', 1, 2, png(1, 2, 8, 6, bytes([0, 255, 0, 0, 255, 0, 0, 0, 255, 255])),
        [255, 0, 0, 255, 0, 0, 255, 255])
    add('gray tRNS', 2, 1, png(2, 1, 8, 0, bytes([0, 50, 128]), [chunk(b'tRNS', b'\0\x80')]), [50, 50, 50, 255, 0, 0, 0, 0])
    palette = chunk(b'PLTE', bytes([255, 0, 0, 0, 255, 0]))
    add('palette1 tRNS', 2, 1, png(2, 1, 1, 3, b'\0\x40', [palette, chunk(b'tRNS', bytes([255, 128]))]), [255, 0, 0, 255, 0, 128, 0, 128])
    add('gray alpha', 2, 1, png(2, 1, 8, 4, bytes([0, 128, 128, 255, 0])), [64, 64, 64, 128, 0, 0, 0, 0])
    add('RGBA16 high byte', 1, 1, png(1, 1, 16, 6, b'\0' + struct.pack('>HHHH', 0x1234, 0x8080, 0xffff, 0x8000)), [9, 64, 128, 128])
    large_row = b'\0' + struct.pack('>HHHH', 0xffff, 0, 0, 0xffff) * 2048
    add('maximum RGBA16 scratch budget', 2048, 2048, png(2048, 2048, 16, 6, large_row * 2048), [255, 0, 0, 255])
    result[-1]['expectedLast'] = [255, 0, 0, 255]
    npot_row = b'\0' + bytes([255, 0, 0, 255]) * 1025
    add('NPOT padded budget', 1025, 1025, png(1025, 1025, 8, 6, npot_row * 1025), [255, 0, 0, 255])
    metadata = [chunk(b'gAMA', struct.pack('>I', 100000)), chunk(b'sRGB', b'\0'),
                chunk(b'iCCP', b'ignored\0\0' + zlib.compress(b'X' * (8 << 20)))]
    add('profiles ignored without inflation', 2, 1, png(2, 1, 8, 6, row, metadata), [255, 0, 0, 255, 0, 128, 0, 128])
    add('split IDAT', 2, 1, png(2, 1, 8, 6, row, middle=True), reject=True)
    add('duplicate PLTE', 2, 1, png(2, 1, 8, 6, row, [palette, palette]), reject=True)
    add('APNG', 2, 1, png(2, 1, 8, 6, row, [chunk(b'acTL', struct.pack('>II', 1, 0))]), reject=True)
    add('trailing bytes', 2, 1, rgba + b'x', reject=True)
    add('inflated scanlines exceed header', 2, 1, png(2, 1, 8, 6, b'\0' * (2 << 20)), reject=True)
    corrupt = bytearray(rgba);corrupt[-1] ^= 1
    add('CRC corruption', 2, 1, bytes(corrupt), reject=True)
    return result


def main():
    env = {k: v for k, v in os.environ.items() if not k.endswith('_API_KEY') and not k.startswith('VIBEREAL_TEST_')
           and k not in ('VIBEREAL_VAULT_CHECK', 'VIBEREAL_JOB_FIXTURE', 'VIBEREAL_AUTHORING_STATE_OUTPUT')}
    with tempfile.TemporaryDirectory(prefix='vibereal-ui-paint-') as directory:
        output = Path(directory)
        (output / 'projection.json').write_bytes(subprocess.check_output(['node', str(ROOT / 'tests/native_game_ui_paint_fixtures.cjs')], env=env))
        (output / 'png.json').write_text(json.dumps(fixtures()))
        command = ['c++', '-std=c++17', '-O1']
        if sys.platform == 'darwin':
            sdk = subprocess.check_output(['xcrun', '--sdk', 'macosx', '--show-sdk-path'], text=True).strip()
            command = ['xcrun', 'clang++', '-std=c++17', '-O1', '-isysroot', sdk, '-isystem', sdk + '/usr/include/c++/v1']
        command += [str(ROOT / 'tests/native_game_ui_paint.cpp'),
                    str(ROOT / 'native/desktop/shared/game_ui_paint.cpp'),
                    str(ROOT / 'native/desktop/shared/game_ui_png.cpp'), '-o', str(output / 'test')]
        subprocess.run(command, check=True, env=env)
        subprocess.run([str(output / 'test'), str(output / 'projection.json'), str(output / 'png.json')], check=True, env=env)


if __name__ == '__main__':
    main()
