"""Source-only template generator/verifier contract regression; builds no artifacts."""
import copy
import json
from pathlib import Path
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'tools'))
import build_game_templates
import verify_release


class ReleaseCapabilities(unittest.TestCase):
    def setUp(self):
        self.hashes = {name: str(i) * 64 for i, name in enumerate(verify_release.TEMPLATES.values())}
        self.contract = build_game_templates.capabilities({
            target: self.hashes[name] for target, name in verify_release.TEMPLATES.items()})

    def check(self, data):
        verify_release.validate_capabilities(data, self.hashes)

    def test_generated_contract_and_strict_utf8(self):
        text = json.dumps(self.contract)
        self.check(text.encode('utf-8'))
        # json.loads(bytes) autodetects these encodings, unlike the Go loader.
        for encoding in ('utf-8-sig', 'utf-16', 'utf-32'):
            with self.subTest(encoding=encoding), self.assertRaises(ValueError):
                self.check(text.encode(encoding))

    def test_missing_null_wrong_and_noninteger_versions(self):
        for field in ('version', 'projectVersion', 'meshVersion', 'desktopVersion', 'engineVersion'):
            for value in (None, True, float(self.contract[field]), 0, 99, 'missing'):
                changed = copy.deepcopy(self.contract)
                if value == 'missing':
                    del changed[field]
                else:
                    changed[field] = value
                with self.subTest(field=field, value=value), self.assertRaises(ValueError):
                    self.check(json.dumps(changed).encode())

    def test_previous_project_requires_explicit_version(self):
        previous = copy.deepcopy(self.contract)
        previous['projectVersion'] = 10
        raw = json.dumps(previous).encode()
        with self.assertRaises(ValueError):
            self.check(raw)
        verify_release.validate_capabilities(raw, self.hashes, project_version=10)

    def test_legacy_duplicate_trailing_and_changed_hashes(self):
        raw = json.dumps(self.contract).encode()
        legacy = copy.deepcopy(self.contract)
        legacy['version'] = 1
        del legacy['desktopVersion'], legacy['engineVersion']
        changed = copy.deepcopy(self.contract)
        changed['hashes']['windows-amd64'] = 'a' * 64
        for bad in (json.dumps(legacy).encode(), b'{"version":2,' + raw[1:], raw + b'{}',
                    raw + b' ' * 4096, json.dumps(changed).encode()):
            with self.subTest(data=bad[:80]), self.assertRaises(ValueError):
                self.check(bad)


if __name__ == '__main__':
    unittest.main()
