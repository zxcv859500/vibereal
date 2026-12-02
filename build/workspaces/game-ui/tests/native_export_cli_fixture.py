"""Test the CLI acceptance driver's evidence/parser failures; never runs a product."""
import hashlib
import json
import os
from pathlib import Path
import struct
import tempfile
import unittest
from unittest.mock import patch
import zipfile

import native_export_cli as driver


def footer_image(payload, machine=0x8664):
    data = json.dumps(payload).encode()
    image = bytearray(256)
    image[:2] = b'MZ'
    struct.pack_into('<I', image, 60, 128)
    image[128:132] = b'PE\0\0'
    struct.pack_into('<H', image, 132, machine)
    return bytes(image) + data + hashlib.sha256(data).digest() + struct.pack('<Q', len(data)) + b'VIBEREAL-GAME-v1!'


class EvidenceAndArtifacts(unittest.TestCase):
    def test_missing_editor_keeps_failure_evidence_without_launch(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder).resolve()
            output = root / 'new result'
            with patch.object(driver.subprocess, 'Popen', side_effect=AssertionError('unexpected launch')) as launch:
                with self.assertRaisesRegex(AssertionError, 'editor executable is missing'):
                    driver.run(root / 'missing editor', output)
                launch.assert_not_called()
            report = json.loads((output / 'report.json').read_text())
            self.assertEqual(report['result'], 'FAIL')
            self.assertEqual(report['cases'], [])
            before = (output / 'report.json').read_bytes()
            with self.assertRaises(FileExistsError):
                driver.run(root / 'missing editor', output)
            self.assertEqual((output / 'report.json').read_bytes(), before)

    def test_output_missing_parent_is_not_created(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder).resolve()
            with self.assertRaisesRegex(ValueError, 'parent'):
                driver.reserve_output(root / 'missing' / 'output')
            self.assertFalse((root / 'missing').exists())

    def test_output_symlink_is_not_followed(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder).resolve()
            (root / 'real').mkdir()
            try:
                (root / 'link').symlink_to(root / 'real', target_is_directory=True)
            except OSError as error:
                if os.name == 'nt' and getattr(error, 'winerror', None) in (5, 50, 1314):
                    self.skipTest('Windows symlink privilege or filesystem support unavailable')
                raise
            with self.assertRaisesRegex(ValueError, 'symlink'):
                driver.reserve_output(root / 'link' / 'output')
            self.assertEqual(list((root / 'real').iterdir()), [])

    def test_bad_subprocess_json_keeps_raw_streams_and_case_failure(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder).resolve()
            output = driver.reserve_output(root / 'output')
            acceptance = driver.Acceptance(root / 'never execute', output)
            with patch.object(driver.subprocess, 'Popen') as launch:
                process = launch.return_value
                process.returncode = 0
                process.communicate.return_value = (b'not JSON\n', b'')
                with self.assertRaises(json.JSONDecodeError):
                    acceptance.invoke('bad-json', ['--export-native'], 0)
            report = json.loads((output / 'report.json').read_text())
            case = report['cases'][0]
            self.assertEqual(case['status'], 'FAIL')
            self.assertEqual(case['stdout']['sha256'], driver.digest(b'not JSON\n'))
            self.assertEqual((output / 'logs/bad-json.stdout').read_bytes(), b'not JSON\n')
            self.assertEqual((output / 'logs/bad-json.stderr').read_bytes(), b'')

    def test_wrong_exit_is_not_reported_as_success(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder).resolve()
            acceptance = driver.Acceptance(root / 'never execute', driver.reserve_output(root / 'output'))
            with patch.object(driver.subprocess, 'Popen') as launch:
                process = launch.return_value
                process.returncode = 1
                process.communicate.return_value = (b'{"version":1,"status":"succeeded"}\n', b'failed\n')
                with self.assertRaisesRegex(AssertionError, 'expected exit 0, got 1'):
                    acceptance.invoke('wrong-exit', ['--export-native'], 0)
            self.assertEqual(acceptance.report['cases'][0]['status'], 'FAIL')

    def test_windows_footer_hash_and_architecture_are_required(self):
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder).resolve() / 'never execute.exe'
            payload = {'version': 3, 'name': 'payload fixture'}
            valid = footer_image(payload)
            path.write_bytes(valid)
            parsed, metadata = driver.read_payload(path, 'windows-amd64', 'unused')
            self.assertEqual(parsed, payload)
            self.assertEqual(metadata['sha256'], driver.digest(valid))
            path.write_bytes(footer_image(payload, 0xaa64))
            with self.assertRaisesRegex(AssertionError, 'architecture'):
                driver.read_payload(path, 'windows-amd64', 'unused')
            damaged = bytearray(valid)
            damaged[-len(b'VIBEREAL-GAME-v1!') - 8 - 32] ^= 1
            path.write_bytes(damaged)
            with self.assertRaisesRegex(AssertionError, 'checksum'):
                driver.read_payload(path, 'windows-amd64', 'unused')
            path.write_bytes(valid[:-1])
            with self.assertRaisesRegex(AssertionError, 'footer'):
                driver.read_payload(path, 'windows-amd64', 'unused')

    def test_untrusted_mac_archive_paths_are_rejected_without_extracting(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder).resolve()
            path = root / 'game.zip'
            outside = root.parent / (root.name + '-outside')
            with zipfile.ZipFile(path, 'w') as archive:
                archive.writestr('../' + outside.name, b'never extract')
            with self.assertRaisesRegex(AssertionError, 'unsafe ZIP path'):
                driver.read_payload(path, 'macos-universal', 'Game')
            self.assertFalse(outside.exists())


if __name__ == '__main__':
    unittest.main()
