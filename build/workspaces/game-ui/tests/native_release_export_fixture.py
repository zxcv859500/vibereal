"""Exercise the release acceptance driver's parser/evidence failures; no product runs."""
import hashlib
import json
import os
from pathlib import Path
import struct
import tempfile
import unittest
from unittest.mock import patch
import zlib

import native_release_export as driver


class ReleaseEvidence(unittest.TestCase):
    def test_pe_allowed_header_values_padding_and_payload_boundary_are_validated(self):
        # Explicit inert PE32+ two-section fixture, never linked or executed.
        original = bytearray(1536)
        original[:2] = b'MZ'
        struct.pack_into('<I', original, 60, 128)
        original[128:132] = b'PE\0\0'
        struct.pack_into('<HH', original, 132, 0x8664, 2)
        struct.pack_into('<H', original, 148, 240)
        optional = 152
        struct.pack_into('<H', original, optional, 0x20b)
        struct.pack_into('<I', original, optional + 8, 512)
        struct.pack_into('<II', original, optional + 32, 4096, 512)
        struct.pack_into('<I', original, optional + 56, 12288)
        struct.pack_into('<H', original, optional + 68, 2)
        struct.pack_into('<II', original, optional + 128, 8192, 200)
        table = optional + 240
        for index, (name, virtual, address, count, offset) in enumerate(((b'.text', 64, 4096, 512, 512), (b'.rsrc', 200, 8192, 512, 1024))):
            at = table + index * 40
            original[at:at + len(name)] = name
            struct.pack_into('<IIII', original, at + 8, virtual, address, count, offset)
        output = original + bytearray(512)
        resource_header = table + 40
        struct.pack_into('<I', output, optional + 8, 1024)
        struct.pack_into('<I', output, optional + 132, 600)
        struct.pack_into('<I', output, resource_header + 8, 600)
        struct.pack_into('<I', output, resource_header + 16, 1024)
        payload = b'{"version":3}'
        output.extend(payload + hashlib.sha256(payload).digest() + struct.pack('<Q', len(payload)) + b'VIBEREAL-GAME-v1!')
        def checksum(data):
            struct.pack_into('<I', data, optional + 64, driver.pe_checksum(data, optional))
            return bytes(data)
        self.assertEqual(driver.check_pe_carrier(checksum(output), bytes(original), 'windows-amd64'), payload)
        for label, at, value in [('image', optional + 56, 0), ('initialized', optional + 8, 0),
                                 ('directory', optional + 132, 599), ('virtual', resource_header + 8, 599),
                                 ('raw size', resource_header + 16, 512)]:
            with self.subTest(label=label):
                changed = bytearray(output)
                struct.pack_into('<I', changed, at, value)
                with self.assertRaises(AssertionError):
                    driver.check_pe_carrier(checksum(changed), bytes(original), 'windows-amd64')
        changed = bytearray(output)
        changed[1024 + 601] = 1
        with self.assertRaisesRegex(AssertionError, 'padding'):
            driver.check_pe_carrier(checksum(changed), bytes(original), 'windows-amd64')
        changed = bytearray(output[:2048] + b'gap' + output[2048:])
        with self.assertRaisesRegex(AssertionError, 'payload start'):
            driver.check_pe_carrier(checksum(changed), bytes(original), 'windows-amd64')

    def test_icon_directory_and_version_flags_are_not_ignored(self):
        group = bytearray(struct.pack('<HHH', 0, 1, 6))
        resources = {}
        for i, size in enumerate((16, 32, 48, 64, 128, 256), 1):
            frame = driver.rgba_png(size)
            resources[(3, i, 0x409)] = frame
            group.extend(struct.pack('<BBBBHHIH', size % 256, size % 256, 0, 0, 1, 32, len(frame), i))
        resources[(14, 1, 0x409)] = bytes(group)
        driver.check_windows_icons(resources)
        for at in (8, 9, 10, 12):
            changed = bytearray(group)
            changed[at] ^= 1
            with self.subTest(offset=at), self.assertRaisesRegex(AssertionError, 'directory format'):
                driver.check_windows_icons(resources | {(14, 1, 0x409): bytes(changed)})
        fixed = (0xfeef04bd, 0x10000, 1 << 16, 1, 1 << 16, 1, 0x3f, 0, 0x40004, 1, 0, 0, 0)
        release = dict(effectiveTitle='Game', versionString='1.0.0', build=1)
        engine = dict(engineVersion='1.18.0', engineBuild=19)
        values = dict(ProductName='Game', FileDescription='Game', FileVersion='1.0.0.1', ProductVersion='1.0.0',
                      InternalName='Game', OriginalFilename='Game.exe', ViberealEngineVersion='1.18.0', ViberealEngineBuild='19')
        driver.check_windows_version(fixed, values, fixed, release, engine)
        for index in range(6, 13):
            changed = list(fixed)
            changed[index] ^= 1
            with self.subTest(fixed=index), self.assertRaisesRegex(AssertionError, 'flags/OS/type'):
                driver.check_windows_version(tuple(changed), values, fixed, release, engine)

    def test_mac_universal_architectures_and_slice_boundaries_are_required(self):
        slices = []
        for cpu in (0x1000007, 0x100000c):
            part = bytearray(188)
            struct.pack_into('<8I', part, 0, 0xfeedfacf, cpu, 0, 2, 1, 152, 0, 0)
            struct.pack_into('<II16sQQQQIIII', part, 32, 0x19, 152, b'__TEXT', 0, 4096, 0, 188, 7, 5, 1, 0)
            struct.pack_into('<16s16sQQIIIIIIII', part, 104, b'__text', b'__TEXT', 184, 4, 184, 2, 0, 0, 0, 0, 0, 0)
            part[184:188] = b'code'
            slices.append(bytes(part))
        fat = bytearray(struct.pack('>II', 0xcafebabe, 2))
        fat.extend(struct.pack('>5I', 0x1000007, 0, 48, 188, 0))
        fat.extend(struct.pack('>5I', 0x100000c, 0, 236, 188, 0))
        fat.extend(b''.join(slices))
        self.assertEqual(len(driver.macho_sections(bytes(fat), 'fixture')), 2)
        with self.assertRaisesRegex(ValueError, 'Universal'):
            driver.macho_sections(slices[0], 'thin')
        for at, value in ((28, 0x1000007), (36, 48), (40, 100000)):
            changed = bytearray(fat)
            struct.pack_into('>I', changed, at, value)
            with self.subTest(offset=at), self.assertRaises(ValueError):
                driver.macho_sections(bytes(changed), 'invalid')

    def test_missing_editor_keeps_failure_report_and_refuses_output_reuse(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder).resolve()
            output = root / 'output'
            with patch.object(driver.subprocess, 'Popen', side_effect=AssertionError('unexpected product launch')) as launch:
                with self.assertRaisesRegex(AssertionError, 'editor executable is missing'):
                    driver.run(root / 'missing', root / 'templates', output, '1.18.0', '19')
                launch.assert_not_called()
            report = json.loads((output / 'report.json').read_text())
            self.assertEqual(report['result'], 'FAIL')
            before = (output / 'report.json').read_bytes()
            with self.assertRaises(FileExistsError):
                driver.run(root / 'missing', root / 'templates', output, '1.18.0', '19')
            self.assertEqual((output / 'report.json').read_bytes(), before)

    def test_missing_templates_keep_inputs_and_failure_report_without_launch(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder).resolve()
            editor = root / 'never-execute'
            editor.write_bytes(b'inert fixture')
            editor.chmod(0o755)
            output = root / 'output'
            with patch.object(driver.subprocess, 'Popen', side_effect=AssertionError('unexpected product launch')) as launch:
                with self.assertRaises(FileNotFoundError):
                    driver.run(editor, root / 'missing templates', output, '1.18.0', '19')
                launch.assert_not_called()
            report = json.loads((output / 'report.json').read_text())
            self.assertEqual(report['result'], 'FAIL')
            self.assertEqual(report['inputs']['editorSHA256'], hashlib.sha256(editor.read_bytes()).hexdigest())

    def test_png_crc_dimensions_and_actual_pixel_mismatch_are_rejected(self):
        raw = driver.rgba_png(16)
        driver.png_pixels(raw, 16)
        with self.assertRaisesRegex(AssertionError, 'dimensions'):
            driver.png_pixels(raw, 32)
        changed = bytearray(raw)
        changed[-5] ^= 1
        with self.assertRaisesRegex(AssertionError, 'CRC'):
            driver.png_pixels(bytes(changed), 16)
        # A single changed pixel outside the former nine sample positions.
        length = struct.unpack_from('>I', raw, 33)[0]
        rows = bytearray(zlib.decompress(raw[41:41 + length]))
        rows[65 + 1 + 4] = 255  # row1, pixel1 red; each row has a filter byte.
        data = zlib.compress(rows)
        altered = raw[:33] + struct.pack('>I', len(data)) + b'IDAT' + data + struct.pack('>I', zlib.crc32(b'IDAT' + data)) + raw[-12:]
        with self.assertRaisesRegex(AssertionError, 'RGBA'):
            driver.png_pixels(altered, 16)
        with patch.object(driver, 'PIXEL', (255, 0, 0, 255)):
            opaque_red = driver.rgba_png(16)
        with self.assertRaisesRegex(AssertionError, 'RGBA'):
            driver.png_pixels(opaque_red, 16)

    def test_png_filters_are_reconstructed_instead_of_only_reading_dimensions(self):
        width = 4
        original = driver.rgba_png(width)
        raw = bytearray(b'\x89PNG\r\n\x1a\n')
        rows = []
        for y, kind in enumerate((1, 2, 3, 4)):
            pixel = bytes(driver.PIXEL)
            row, previous = pixel * width, pixel * width if y else bytes(width * 4)
            encoded = bytearray()
            for x, value in enumerate(row):
                a, b, c = row[x - 4] if x >= 4 else 0, previous[x], previous[x - 4] if x >= 4 else 0
                if kind == 1:
                    prediction = a
                elif kind == 2:
                    prediction = b
                elif kind == 3:
                    prediction = (a + b) // 2
                else:
                    p = a + b - c
                    d = [abs(p - a), abs(p - b), abs(p - c)]
                    prediction = (a, b, c)[d.index(min(d))]
                encoded.append((value - prediction) & 255)
            rows.append(bytes([kind]) + encoded)
        for kind, data in ((b'IHDR', original[16:29]), (b'IDAT', zlib.compress(b''.join(rows))), (b'IEND', b'')):
            raw.extend(struct.pack('>I', len(data)) + kind + data + struct.pack('>I', zlib.crc32(kind + data)))
        driver.png_pixels(bytes(raw), width)

    def test_icns_missing_and_duplicate_representations_are_rejected(self):
        wanted = [(b'icp4', 16), (b'icp5', 32), (b'icp6', 64), (b'ic07', 128), (b'ic08', 256),
                  (b'ic11', 32), (b'ic12', 64), (b'ic13', 256)]
        def encode(frames):
            chunks = []
            for kind, size in frames:
                image = driver.rgba_png(size)
                chunks.append(kind + struct.pack('>I', len(image) + 8) + image)
            data = b''.join(chunks)
            return b'icns' + struct.pack('>I', len(data) + 8) + data
        driver.icns_frames(encode(wanted), 256)
        with self.assertRaisesRegex(AssertionError, 'missing'):
            driver.icns_frames(encode(wanted[:-1]), 256)
        with self.assertRaisesRegex(AssertionError, 'type/length'):
            driver.icns_frames(encode(wanted + [wanted[0]]), 256)

    def test_footer_sha_must_match_payload(self):
        payload = b'{"version":3}'
        image = b'MZ' + b'\0' * 70 + payload + hashlib.sha256(payload).digest() + struct.pack('<Q', len(payload)) + b'VIBEREAL-GAME-v1!'
        self.assertEqual(driver.payload_from_windows(image), payload)
        changed = bytearray(image)
        changed[72] ^= 1
        with self.assertRaisesRegex(AssertionError, 'digest'):
            driver.payload_from_windows(bytes(changed))

    def test_player_environment_is_sanitized_and_restored(self):
        with tempfile.TemporaryDirectory() as folder, patch.dict(os.environ, {'QA_API_KEY': 'not-a-real-key', 'VIBEREAL_TEST_BAD': 'fixture', 'RELEASE_MARKER': 'preserve'}):
            before = dict(os.environ)
            with driver.player_environment(Path(folder)):
                self.assertNotIn('QA_API_KEY', os.environ)
                self.assertNotIn('VIBEREAL_TEST_BAD', os.environ)
                self.assertEqual(os.environ['RELEASE_MARKER'], 'preserve')
                self.assertEqual(os.environ['TMPDIR'], folder)
            self.assertEqual(dict(os.environ), before)


if __name__ == '__main__':
    unittest.main()
