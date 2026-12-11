"""CPU-only Go consumer/packaging contract tests; no native product is built or run."""
import copy
import hashlib
import importlib
import io
import json
from pathlib import Path
import sys
import tempfile
import unittest
import warnings
from unittest import mock
import zipfile

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'tools'))
import build_game_templates
import release_contract
import verify_release


class ReleaseCapabilities(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.current = release_contract.describe()
        cls.template_hashes = {name: str(i) * 64 for i, name in enumerate(verify_release.TEMPLATES.values())}
        cls.generated = build_game_templates.capabilities({
            target: cls.template_hashes[name] for target, name in verify_release.TEMPLATES.items()})

    def setUp(self):
        self.hashes = dict(self.template_hashes)
        self.contract = copy.deepcopy(self.generated)

    def check(self, data):
        # Invalid fixtures exercise the Python boundary without repeatedly
        # compiling the descriptor. Accepted current data still uses real Go.
        with mock.patch.object(release_contract, 'describe', return_value=self.current):
            return verify_release.validate_capabilities(data, self.hashes)

    def test_generated_contract_and_strict_utf8(self):
        text = json.dumps(self.contract)
        self.assertEqual({k: v for k, v in self.contract.items() if k != 'hashes'}, self.current)
        self.assertEqual(self.current['version'], 6)
        self.assertEqual(self.current['sceneVersion'], 13)
        self.assertEqual(self.current['compiledBehaviorVersion'], 3)
        self.assertEqual(self.current['runtimeUIVersion'], 1)
        self.assertEqual(self.current['gameReleaseVersion'], 1)
        self.assertEqual(self.current['savegameRuntimeVersion'], 1)
        self.assertEqual(self.current['windowsProjectCompressionVersion'], 1)
        self.assertNotIn('authoringUIVersion', self.current)
        self.assertTrue(verify_release.validate_capabilities(text.encode('utf-8'), self.hashes))
        self.assertEqual(json.loads(release_contract.validate(text.encode('utf-8'))), self.contract)
        # json.loads(bytes) autodetects these encodings, unlike the Go loader.
        for encoding in ('utf-8-sig', 'utf-16', 'utf-32'):
            with self.subTest(encoding=encoding), self.assertRaises(ValueError):
                self.check(text.encode(encoding))

    def test_missing_null_wrong_and_noninteger_versions(self):
        for field in ('version', 'projectVersion', 'sceneVersion', 'meshVersion', 'desktopVersion',
                      'engineVersion', 'compiledBehaviorVersion', 'runtimeUIVersion', 'gameReleaseVersion',
                      'savegameRuntimeVersion', 'windowsProjectCompressionVersion'):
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
        with mock.patch.object(release_contract, 'describe', return_value=self.current), \
                mock.patch.object(release_contract, 'validate', side_effect=AssertionError('historical is not current')):
            self.assertFalse(verify_release.validate_capabilities(raw, self.hashes, project_version=10))
        with self.assertRaises(ValueError):
            release_contract.validate(raw)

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

    def test_current_consumer_failure_is_not_silently_accepted(self):
        with mock.patch.object(release_contract, 'describe', return_value=self.current), \
                mock.patch.object(release_contract, 'validate', side_effect=ValueError('consumer refused')):
            with self.assertRaisesRegex(ValueError, 'consumer refused'):
                verify_release.validate_capabilities(json.dumps(self.contract).encode(), self.hashes)

    def test_explicit_historical_engine_and_consumer_root_are_preserved(self):
        previous = copy.deepcopy(self.contract)
        previous['projectVersion'], previous['engineVersion'] = 11, 3
        root = Path('/private/source/root')
        with mock.patch.object(release_contract, 'describe', return_value=self.current) as describe, \
                mock.patch.object(release_contract, 'validate') as validate:
            self.assertFalse(verify_release.validate_capabilities(json.dumps(previous).encode(), self.hashes,
                             project_version=11, engine_version=3, consumer_root=root))
            describe.assert_called_once_with(root)
            validate.assert_not_called()

    def test_historical_v2_requires_explicit_schema_and_old_versions(self):
        historical = copy.deepcopy(self.contract)
        historical.update(version=2, projectVersion=12, engineVersion=5)
        for field in ('sceneVersion', 'compiledBehaviorVersion', 'runtimeUIVersion', 'gameReleaseVersion',
                      'savegameRuntimeVersion', 'windowsProjectCompressionVersion'):
            del historical[field]
        raw = json.dumps(historical).encode()
        with mock.patch.object(release_contract, 'describe', return_value=self.current), \
                mock.patch.object(release_contract, 'validate', side_effect=AssertionError('v2 is not current')):
            self.assertFalse(verify_release.validate_capabilities(
                raw, self.hashes, project_version=12, engine_version=5, contract_version=2))
            for kwargs in ({}, {'project_version': 12, 'engine_version': 5},
                           {'contract_version': 2}, {'contract_version': 2, 'project_version': 12},
                           {'contract_version': 2, 'engine_version': 5},
                           {'contract_version': 2, 'project_version': 13, 'engine_version': 5},
                           {'contract_version': 2, 'project_version': 12, 'engine_version': 6},
                           {'contract_version': True, 'project_version': 12, 'engine_version': 5},
                           {'contract_version': 4, 'project_version': 12, 'engine_version': 5}):
                with self.subTest(kwargs=kwargs), self.assertRaises(ValueError):
                    verify_release.validate_capabilities(raw, self.hashes, **kwargs)
            for field in ('sceneVersion', 'compiledBehaviorVersion', 'runtimeUIVersion', 'gameReleaseVersion',
                          'savegameRuntimeVersion'):
                mixed = dict(historical, **{field: self.current[field]})
                with self.subTest(mixed=field), self.assertRaises(ValueError):
                    verify_release.validate_capabilities(json.dumps(mixed).encode(), self.hashes,
                        project_version=12, engine_version=5, contract_version=2)
        with self.assertRaises(ValueError):
            release_contract.validate(raw)
        # Raising a future current-reader ceiling must never retroactively
        # widen what historical v2 advertised before UI/release carriers.
        future = dict(self.current, projectVersion=14, engineVersion=7)
        for project, engine in ((13, 5), (12, 6)):
            newer = dict(historical, projectVersion=project, engineVersion=engine)
            with self.subTest(legacy_project=project, legacy_engine=engine), \
                    mock.patch.object(release_contract, 'describe', return_value=future), self.assertRaises(ValueError):
                verify_release.validate_capabilities(json.dumps(newer).encode(), self.hashes,
                    project_version=project, engine_version=engine, contract_version=2)

    def test_current_runtime_fields_and_historical_v4_v5_are_explicit(self):
        for field in ('sceneVersion', 'compiledBehaviorVersion', 'runtimeUIVersion', 'gameReleaseVersion',
                      'savegameRuntimeVersion', 'windowsProjectCompressionVersion'):
            changed = copy.deepcopy(self.contract)
            del changed[field]
            with self.subTest(field=field), self.assertRaises(ValueError):
                self.check(json.dumps(changed).encode())
        for extra in ('authoringUIVersion', 'playSupported'):
            changed = dict(self.contract, **{extra: 2})
            with self.subTest(extra=extra), self.assertRaises(ValueError):
                self.check(json.dumps(changed).encode())
        future = dict(self.contract, version=7)
        with self.assertRaises(ValueError):
            self.check(json.dumps(future).encode())
        previous_v5 = dict(self.contract, version=5)
        del previous_v5['windowsProjectCompressionVersion']
        for kwargs in ({}, {'contract_version': 5},
                       {'contract_version': 5, 'project_version': self.current['projectVersion'] - 1,
                        'engine_version': self.current['engineVersion'] - 1}):
            with self.subTest(previous=kwargs), self.assertRaises(ValueError):
                with mock.patch.object(release_contract, 'describe', return_value=self.current):
                    verify_release.validate_capabilities(json.dumps(previous_v5).encode(), self.hashes, **kwargs)
        with mock.patch.object(release_contract, 'describe', return_value=self.current):
            self.assertFalse(verify_release.validate_capabilities(
                json.dumps(previous_v5).encode(), self.hashes, project_version=self.current['projectVersion'],
                engine_version=self.current['engineVersion'], contract_version=5))
        previous_v4 = dict(self.contract, version=4)
        del previous_v4['savegameRuntimeVersion'], previous_v4['windowsProjectCompressionVersion']
        with mock.patch.object(release_contract, 'describe', return_value=self.current):
            self.assertFalse(verify_release.validate_capabilities(
                json.dumps(previous_v4).encode(), self.hashes, project_version=self.current['projectVersion'],
                engine_version=self.current['engineVersion'], contract_version=4))

    def template_archive(self, *, engine=None, missing=None, extra=None, duplicate=None, modes=None, historical=False):
        """Small byte fixtures; these contain no executable code and are never run."""
        data = io.BytesIO()
        contents = {'Contents/MacOS/Game': b'player fixture', 'Contents/MacOS/GameUI': b'UI fixture',
                    'Contents/Resources/Game.icns': b'icon fixture', 'Contents/Resources/licenses.txt': b'license fixture'}
        if missing:
            del contents[missing]
        if extra:
            contents[extra] = b'extra'
        with zipfile.ZipFile(data, 'w', zipfile.ZIP_DEFLATED) as archive:
            for name, raw in contents.items():
                entry = zipfile.ZipInfo(name)
                entry.create_system = 3
                mode = 0o100755 if '/MacOS/' in name else 0o100644
                entry.external_attr = (modes or {}).get(name, mode) << 16
                archive.writestr(entry, raw)
            if not historical:
                if engine is None and not (modes or {}).get('Contents/Resources/engine.json'):
                    build_game_templates.write_engine_identity(archive, '1.17.0', '18')
                else:
                    entry = zipfile.ZipInfo('Contents/Resources/engine.json')
                    entry.create_system = 3
                    entry.external_attr = (modes or {}).get(entry.filename, 0o100644) << 16
                    archive.writestr(entry, engine if engine is not None else
                        b'{"format":1,"engineVersion":"1.17.0","engineBuild":18}')
            if duplicate:
                with warnings.catch_warnings():
                    warnings.simplefilter('ignore', UserWarning)
                    archive.writestr(duplicate, b'duplicate')
        data.seek(0)
        return zipfile.ZipFile(data)

    def test_engine_zip_writer_has_0644_and_strict_engine_identity(self):
        with self.template_archive() as archive:
            self.assertEqual(len(archive.namelist()), 5)
            entry = archive.getinfo('Contents/Resources/engine.json')
            self.assertEqual(entry.create_system, 3)
            self.assertEqual(entry.external_attr >> 16, 0o100644)
            self.assertEqual(json.loads(archive.read(entry)), {'format': 1, 'engineVersion': '1.17.0', 'engineBuild': 18})
            self.assertTrue(verify_release.verify_template_engine(archive, '1.17.0', '18'))
        for version, build in [('1.0.0', 18), ('01.0.0', '18'), ('65536.0.0', '18'),
                               ('1.0.0', '0'), ('1.0.0', '65536'), ('1.0.0', True)]:
            with self.subTest(version=version, build=build), zipfile.ZipFile(io.BytesIO(), 'w') as archive:
                with self.assertRaises(ValueError):
                    build_game_templates.write_engine_identity(archive, version, build)
                self.assertEqual(archive.namelist(), [])

    def test_engine_zip_exact_members_and_modes(self):
        for kwargs in ({'missing': 'Contents/MacOS/Game'}, {'historical': True},
                       {'extra': 'Contents/Resources/unknown'}, {'duplicate': 'Contents/MacOS/Game'},
                       {'duplicate': 'Contents/Resources/engine.json'},
                       {'modes': {'Contents/Resources/engine.json': 0o100600}},
                       {'modes': {'Contents/MacOS/GameUI': 0o100644}},
                       {'modes': {'Contents/Resources/Game.icns': 0o120644}}):
            with self.subTest(kwargs=kwargs), self.template_archive(**kwargs) as archive:
                with self.assertRaises(ValueError):
                    verify_release.verify_template_engine(archive, '1.17.0', '18')
        with self.template_archive(historical=True) as archive:
            self.assertFalse(verify_release.verify_template_engine(archive, '1.17.0', '18', historical_v2=True))
        with self.template_archive() as archive:
            self.assertFalse(verify_release.verify_template_engine(archive, '1.17.0', '18', historical_v2=True))

    def test_engine_zip_rejects_malformed_or_wrong_identity(self):
        good = {'format': 1, 'engineVersion': '1.17.0', 'engineBuild': 18}
        malformed = [b'', b'[]', b'{"format":1,"format":1,"engineVersion":"1.17.0","engineBuild":18}',
                     json.dumps(good).encode() + b'{}', json.dumps(good).encode() + b' ' * 4096,
                     json.dumps(good).encode('utf-16'), b'\xff']
        for field, value in [('format', True), ('format', 1.0), ('format', 2), ('engineBuild', True),
                             ('engineBuild', 18.0), ('engineBuild', 19), ('engineVersion', '1.18.0')]:
            malformed.append(json.dumps(dict(good, **{field: value})).encode())
        for field in good:
            changed = dict(good)
            del changed[field]
            malformed.append(json.dumps(changed).encode())
        malformed.append(json.dumps(dict(good, gameVersion='9.9.9')).encode())
        for raw in malformed:
            with self.subTest(raw=raw[:100]), self.template_archive(engine=raw) as archive:
                with self.assertRaises(ValueError):
                    verify_release.verify_template_engine(archive, '1.17.0', '18')
        with self.template_archive(engine=b'{"format":2}') as archive:
            with self.assertRaises(ValueError):
                verify_release.verify_template_engine(archive, '1.17.0', '18', historical_v2=True)

    def test_artifact_root_does_not_select_contract_source(self):
        with tempfile.TemporaryDirectory(prefix='vibereal-artifact-only-') as folder:
            root = Path(folder)
            assets = root / 'internal/gamebundle/assets'
            assets.mkdir(parents=True)
            (assets / 'capabilities.json').write_text(json.dumps(self.contract))
            # Stop immediately after the real contract check: this layout has
            # no Go files, tool sources or fake native executables to launch.
            with mock.patch.object(verify_release, 'checksums', return_value=self.hashes), \
                    mock.patch.object(release_contract, 'describe', wraps=release_contract.describe) as describe, \
                    mock.patch.object(release_contract, 'validate', wraps=release_contract.validate) as validate:
                with self.assertRaises(FileNotFoundError):
                    verify_release.verify(root, '1.15.0', '16')
                describe.assert_called_once_with(verify_release.ROOT)
                self.assertEqual(validate.call_args.args[1], verify_release.ROOT)

    def test_viewer_and_license_bytes_cannot_be_replaced_by_checksum_claims(self):
        files = {'native studio': b'new-studio', 'native viewer': b'new-viewer', 'licenses.txt': b'current-license'}
        images = {'host': b'prefix-new-studio-new-viewer-current-license-suffix',
                  'player': b'prefix-new-studio-new-viewer-current-license-suffix'}
        verify_release.verify_embedded_files(images, files)
        for name, data in files.items():
            changed = dict(images, player=images['player'].replace(data, b'old-payload'))
            with self.subTest(name=name), self.assertRaisesRegex(ValueError, name):
                verify_release.verify_embedded_files(changed, files)
        for text in (b'current-license', b'wrong-license', b''):
            raw = io.BytesIO()
            with zipfile.ZipFile(raw, 'w') as archive:
                archive.writestr('Contents/Resources/licenses.txt', text)
            with zipfile.ZipFile(io.BytesIO(raw.getvalue())) as archive:
                if text == files['licenses.txt']:
                    verify_release.verify_template_license(archive, files['licenses.txt'])
                else:
                    with self.assertRaises(ValueError):
                        verify_release.verify_template_license(archive, files['licenses.txt'])

    def test_imports_do_not_build_or_run(self):
        with mock.patch('subprocess.run', side_effect=AssertionError('import executed a command')), \
                mock.patch('subprocess.check_output', side_effect=AssertionError('import executed a command')):
            for module in (release_contract, build_game_templates, verify_release):
                importlib.reload(module)

    def test_template_publication_uses_real_consumer_and_five_file_carrier(self):
        # The executable contents below are explicit inert fixtures. Only the
        # packaging path, real Go manifest acceptance and resource mode are tested.
        create, validate = release_contract.create, release_contract.validate
        consumer_root = release_contract.ROOT
        with tempfile.TemporaryDirectory(prefix='vibereal-contract-publish-') as folder:
            root = Path(folder)
            output = root / 'internal/gamebundle/assets'
            for path in ('native/bin/macos/studio', 'packaging/icon.icns', 'web/licenses.txt'):
                target = root / path
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_bytes(b'fixture ' + path.encode())
                target.chmod(0o755 if path.endswith('/studio') else 0o644)

            def build(target_os, arch, path, _version, _build):
                path.write_bytes(b'inert ' + target_os.encode() + b' ' + arch.encode())
                path.chmod(0o755)

            def run(*args, **_kwargs):
                if args[0] == 'lipo':
                    args[-1].write_bytes(b'inert universal fixture')
                    args[-1].chmod(0o755)

            with mock.patch.object(build_game_templates, 'ROOT', root), \
                    mock.patch.object(build_game_templates, 'OUTPUT', output), \
                    mock.patch.object(build_game_templates, 'build', side_effect=build), \
                    mock.patch.object(build_game_templates, 'run', side_effect=run), \
                    mock.patch.object(release_contract, 'describe', return_value=self.current), \
                    mock.patch.object(release_contract, 'create', side_effect=lambda hashes, _: create(hashes, consumer_root)), \
                    mock.patch.object(release_contract, 'validate', side_effect=lambda raw, _: validate(raw, consumer_root)):
                build_game_templates.main(['--version', '1.17.0', '--build', '18'])
            with zipfile.ZipFile(output / 'macos-universal.zip') as archive:
                self.assertTrue(verify_release.verify_template_engine(archive, '1.17.0', '18'))
                self.assertEqual(archive.read('Contents/MacOS/GameUI'), (root / 'native/bin/macos/studio').read_bytes())
            manifest = json.loads(validate((output / 'capabilities.json').read_bytes(), consumer_root))
            self.assertEqual(manifest['version'], 6)
            self.assertEqual(manifest['gameReleaseVersion'], 1)
            self.assertEqual(manifest['savegameRuntimeVersion'], 1)
            self.assertEqual(manifest['windowsProjectCompressionVersion'], 1)
            for target, name in verify_release.TEMPLATES.items():
                self.assertEqual(manifest['hashes'][target], hashlib.sha256((output / name).read_bytes()).hexdigest())

    def test_rejected_manifest_does_not_publish_templates(self):
        with tempfile.TemporaryDirectory(prefix='vibereal-contract-test-') as folder:
            root = Path(folder)
            output = root / 'internal/gamebundle/assets'
            output.mkdir(parents=True)
            for path in ('native/bin/macos/studio', 'packaging/icon.icns', 'web/licenses.txt'):
                target = root / path
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_bytes(b'fixture')
            for name in (*verify_release.TEMPLATES.values(), 'capabilities.json', 'SHA256SUMS.txt'):
                (output / name).write_bytes(b'previous ' + name.encode())
            before = {p.name: p.read_bytes() for p in output.iterdir()}

            def build(_os, _arch, path, _version, _build):
                path.write_bytes(b'CPU fixture only')

            def run(*args, **_kwargs):
                if args[0] == 'lipo':
                    args[-1].write_bytes(b'CPU fixture only')

            with mock.patch.object(build_game_templates, 'ROOT', root), \
                    mock.patch.object(build_game_templates, 'OUTPUT', output), \
                    mock.patch.object(build_game_templates, 'build', side_effect=build), \
                    mock.patch.object(build_game_templates, 'run', side_effect=run), \
                    mock.patch.object(release_contract, 'describe', return_value=self.current), \
                    mock.patch.object(release_contract, 'create', side_effect=ValueError('consumer refused')):
                with self.assertRaisesRegex(ValueError, 'consumer refused'):
                    build_game_templates.main(['--version', '1.16.0', '--build', '17'])
            self.assertEqual({p.name: p.read_bytes() for p in output.iterdir()}, before)


if __name__ == '__main__':
    unittest.main()
