"""Verify a completed release against the current native binaries and templates.

Run on macOS after tools/release.py:
  python3 tools/verify_release.py

App versions default to release 1.14.0/build 15. Template versions default to
the actual Go consumer in this verifier's source tree. --root selects artifact
inputs only, so historical copies do not need to contain a Go toolchain source.
Explicit old format overrides verify only
historical artifact consistency, not support by the current Go consumer. This
includes v2 contracts only with --contract-version 2 and explicit older project
and engine versions, and v4/v5 contracts only with explicit matching project
and engine versions. A default verification always requires exact current v6
capabilities. Reader/runtime capability does not lift project-13 product guards.
Current artifacts require Windows VERSIONINFO. Only explicitly selected historical
v2 may omit it; metadata that exists must still match the requested identity/role.
Earlier v3 packages are preserved under their original frozen verifier/evidence.
This
checks artifact consistency and local signatures, not source reproducibility,
notarization, publisher identity, GUI behavior or execution on other hardware.
--root permits verification of an isolated copy with the same directory layout.
That artifact layout includes native/bin, internal/gamebundle/assets, release,
and the expected web/licenses.txt; Go sources come from this verifier's tree.
"""

import argparse
import gzip
import hashlib
import io
import json
from pathlib import Path
import plistlib
import re
import struct
import subprocess
import sys
import zipfile

import release_contract
import windows_resources

ROOT = Path(__file__).resolve().parents[1]
PRODUCTS = {'Vibereal-Studio-macOS-Universal.zip', 'Vibereal-Studio-Windows-x64.exe',
            'Vibereal-Studio-Windows-ARM64.exe',
            'Vibereal-Studio-Windows-x64-Installer.zip',
            'Vibereal-Studio-Windows-ARM64-Installer.zip'}
TEMPLATES = {'macos-universal': 'macos-universal.zip', 'windows-amd64': 'windows-amd64.exe.gz',
             'windows-arm64': 'windows-arm64.exe.gz'}
CPUS = {0x01000007: 'x86_64', 0x0100000c: 'arm64'}


def require(condition, message):
    if not condition:
        raise ValueError(message)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def unique_keys(pairs):
    result = {}
    for key, value in pairs:
        require(key not in result, f'capabilities.json: duplicate key {key}')
        result[key] = value
    return result


def validate_capabilities(raw, hashes, project_version=None, mesh_version=None,
                          desktop_version=None, engine_version=None, *, consumer_root=ROOT,
                          contract_version=None):
    require(len(raw) <= 4096, 'capabilities.json: contract exceeds 4096 bytes')
    contract = json.loads(raw.decode('utf-8'), object_pairs_hook=unique_keys)
    require(isinstance(contract, dict), 'capabilities.json: expected an object')
    current = release_contract.describe(consumer_root)
    expected = dict(current)
    if contract_version is not None:
        require(type(contract_version) is int and contract_version in (2, 4, 5, current['version']),
                'contractVersion: only current or explicitly historical v2/v4/v5 is supported')
    if contract_version == 2:
        require(type(project_version) is int and 0 < project_version <= min(12, current['projectVersion'] - 1) and
                type(engine_version) is int and 0 < engine_version <= min(5, current['engineVersion'] - 1),
                'historical v2 requires explicit older project (at most12) and engine (at most5) overrides')
        expected['version'] = 2
        for field in ('sceneVersion', 'compiledBehaviorVersion', 'runtimeUIVersion', 'gameReleaseVersion',
                      'savegameRuntimeVersion', 'windowsProjectCompressionVersion'):
            del expected[field]
    elif contract_version == 4:
        require(type(project_version) is int and project_version == current['projectVersion'] and
                type(engine_version) is int and engine_version == current['engineVersion'],
                'historical v4 requires explicit matching project and engine overrides')
        expected['version'] = 4
        del expected['savegameRuntimeVersion']
        del expected['windowsProjectCompressionVersion']
    elif contract_version == 5:
        require(type(project_version) is int and project_version == current['projectVersion'] and
                type(engine_version) is int and engine_version == current['engineVersion'],
                'historical v5 requires explicit matching project and engine overrides')
        expected['version'] = 5
        del expected['windowsProjectCompressionVersion']
    for field, override in [('projectVersion', project_version), ('meshVersion', mesh_version),
                            ('desktopVersion', desktop_version), ('engineVersion', engine_version)]:
        if override is not None:
            require(type(override) is int and override > 0, f'{field}: expected a positive integer override')
            expected[field] = override
    supported = expected == current
    expected['hashes'] = {target: hashes[name] for target, name in TEMPLATES.items()}
    require(all(isinstance(value, str) and re.fullmatch(r'[0-9a-f]{64}', value)
                for value in expected['hashes'].values()), 'capabilities.json: invalid expected SHA-256')
    require(contract == expected and all(type(contract.get(k)) is int for k in expected if k != 'hashes'),
            f'capabilities.json: expected {expected} and exact template hashes')
    if supported:
        release_contract.validate(raw, consumer_root)
    return supported


def verify_embedded_files(images, payloads):
    """Check actual compiled bytes, independently of manifest/checksum claims."""
    for name, payload in payloads.items():
        require(payload, f'{name}: expected nonempty payload')
        for label, data in images.items():
            require(payload in data, f'{label}: current embedded {name} is missing')


def verify_template_license(archive, expected):
    require(expected and archive.read('Contents/Resources/licenses.txt') == expected,
            'macOS template: licenses.txt differs from artifact source web/licenses.txt')


def verify_template_engine(archive, version, build, *, historical_v2=False):
    """Check the v4 five-file carrier and bounded engine identity, without execution."""
    windows_resources.identity(version, build)
    expected = {'Contents/MacOS/Game': 0o755, 'Contents/MacOS/GameUI': 0o755,
                'Contents/Resources/Game.icns': 0o644, 'Contents/Resources/licenses.txt': 0o644,
                'Contents/Resources/engine.json': 0o644}
    names = archive.namelist()
    # Historical v2 never promised this fifth file. Preserve that explicit
    # compatibility path; it still cannot count as current consumer support.
    if historical_v2 and 'Contents/Resources/engine.json' not in names:
        return False
    if not historical_v2:
        require(len(names) == len(expected) and set(names) == set(expected),
                'macOS template: unexpected/duplicate release resource entries')
        for name, permissions in expected.items():
            entry = archive.getinfo(name)
            mode = entry.external_attr >> 16
            require(entry.create_system == 3 and mode == (0o100000 | permissions),
                    f'macOS template: {name} must be a regular file with mode {permissions:o}')
    require(names.count('Contents/Resources/engine.json') == 1,
            'macOS template: duplicate engine identity')
    entry = archive.getinfo('Contents/Resources/engine.json')
    require(0 < entry.file_size <= 4096, 'macOS template: engine identity size exceeds limit')
    engine = json.loads(archive.read(entry).decode('utf-8'), object_pairs_hook=unique_keys)
    require(isinstance(engine, dict) and
            engine == {'format': 1, 'engineVersion': version, 'engineBuild': int(build)} and
            type(engine['format']) is int and type(engine['engineBuild']) is int,
            'macOS template: engine identity differs from requested build')
    return not historical_v2


def checksums(directory, expected):
    entries = {}
    for line in (directory / 'SHA256SUMS.txt').read_text(encoding='utf-8').splitlines():
        match = re.fullmatch(r'([0-9a-f]{64})  (.+)', line)
        require(match is not None, f'{directory}: malformed checksum line')
        value, name = match.groups()
        require(name not in entries, f'{directory}: duplicate checksum for {name}')
        entries[name] = value
    require(set(entries) == set(expected), f'{directory}: checksum file list does not match expected artifacts')
    for name, value in entries.items():
        require(digest((directory / name).read_bytes()) == value, f'{directory / name}: SHA-256 mismatch')
    print(f'PASS {directory.name}/SHA256SUMS.txt ({len(entries)} files)', flush=True)
    return entries


def macho_slices(data, label):
    """Return the two 64-bit Mach-O slices from the current Universal format."""
    require(len(data) >= 8, f'{label}: truncated Mach-O')
    formats = {b'\xca\xfe\xba\xbe': ('>', False), b'\xbe\xba\xfe\xca': ('<', False),
               b'\xca\xfe\xba\xbf': ('>', True), b'\xbf\xba\xfe\xca': ('<', True)}
    require(data[:4] in formats, f'{label}: expected a Universal Mach-O')
    endian, wide = formats[data[:4]]
    count = struct.unpack_from(endian + 'I', data, 4)[0]
    require(count == 2, f'{label}: expected exactly arm64 and x86_64 slices')
    stride = 32 if wide else 20
    result = {}
    ranges = []
    for index in range(count):
        entry = 8 + index * stride
        require(entry + stride <= len(data), f'{label}: truncated architecture table')
        cpu, _subtype, offset, size = struct.unpack_from(endian + ('IIQQ' if wide else 'IIII'), data, entry)
        require(cpu in CPUS and cpu not in result, f'{label}: unexpected/duplicate CPU {cpu:#x}')
        require(offset >= 8 + count * stride and size >= 32 and offset + size <= len(data), f'{label}: invalid slice range')
        require(all(offset + size <= start or offset >= end for start, end in ranges), f'{label}: overlapping slices')
        part = data[offset:offset + size]
        require(part[:4] == b'\xcf\xfa\xed\xfe' and struct.unpack_from('<I', part, 4)[0] == cpu,
                f'{label}: slice is not the declared little-endian 64-bit Mach-O')
        result[cpu] = part
        ranges.append((offset, offset + size))
    require(set(result) == set(CPUS), f'{label}: missing Universal architecture')
    return result


def macho_sections(data, label):
    """Hash file-backed sections; signatures and LINKEDIT layout may change."""
    result = {}
    for cpu, part in macho_slices(data, label).items():
        commands, command_bytes = struct.unpack_from('<II', part, 16)
        position, end = 32, 32 + command_bytes
        require(end <= len(part), f'{label}: load commands exceed slice')
        for _ in range(commands):
            require(position + 8 <= end, f'{label}: truncated load command')
            command, size = struct.unpack_from('<II', part, position)
            require(size >= 8 and position + size <= end, f'{label}: invalid load command size')
            if command == 0x19:  # LC_SEGMENT_64
                require(size >= 72, f'{label}: truncated segment')
                segment = part[position + 8:position + 24].split(b'\0', 1)[0]
                sections = struct.unpack_from('<I', part, position + 64)[0]
                require(72 + sections * 80 <= size, f'{label}: truncated section table')
                if segment != b'__LINKEDIT':
                    for index in range(sections):
                        section = position + 72 + index * 80
                        name = part[section:section + 16].split(b'\0', 1)[0]
                        owner = part[section + 16:section + 32].split(b'\0', 1)[0]
                        length, offset = struct.unpack_from('<QI', part, section + 40)
                        flags = struct.unpack_from('<I', part, section + 64)[0]
                        if flags & 0xff in (0x1, 0xc, 0x12):  # zerofill, GB zerofill, thread-local zerofill
                            continue
                        require(owner == segment and offset + length <= len(part), f'{label}: invalid section range')
                        key = (CPUS[cpu], segment.decode('ascii'), name.decode('ascii'))
                        require(key not in result, f'{label}: duplicate section {key}')
                        result[key] = (length, digest(part[offset:offset + length]))
            position += size
        require(position == end, f'{label}: load command length mismatch')
    require(result, f'{label}: no file-backed sections')
    return result


def pe_machine(data, machine, label):
    require(len(data) >= 64 and data[:2] == b'MZ', f'{label}: missing DOS header')
    offset = struct.unpack_from('<I', data, 60)[0]
    require(offset + 6 <= len(data) and data[offset:offset + 4] == b'PE\0\0', f'{label}: invalid PE header')
    require(struct.unpack_from('<H', data, offset + 4)[0] == machine, f'{label}: wrong PE architecture')


def verify_windows_version(data, version, build, role, arch, *, historical_v2=False):
    if historical_v2 and not any(key[0] == 16 for key in windows_resources.pe_resources(data)):
        return False  # Explicit historical absence, never current support.
    windows_resources.verify(data, version, build, role, arch)
    return True


def verify_app_zip(archive_path, app):
    files = {app.name + '/' + str(path.relative_to(app)): path for path in app.rglob('*') if path.is_file()}
    with zipfile.ZipFile(archive_path) as archive:
        entries, seen, metadata = {}, set(), 0
        for entry in archive.infolist():
            if entry.is_dir():
                continue
            require(entry.filename not in seen, f'{archive_path.name}: duplicate file {entry.filename}')
            seen.add(entry.filename)
            # ditto may store AppleDouble beside each file or under __MACOSX.
            # Ignore only a real AppleDouble header with an existing app target.
            parts = Path(entry.filename).parts
            if parts and parts[0] == '__MACOSX':
                parts = parts[1:]
            if parts and parts[-1].startswith('._'):
                original = app.parent.joinpath(*parts[:-1], parts[-1][2:])
                if original.resolve().is_relative_to(app.resolve()) and original.exists():
                    with archive.open(entry) as source:
                        apple_double = source.read(4) == b'\x00\x05\x16\x07'
                    if apple_double:
                        metadata += 1
                        continue
            entries[entry.filename] = entry
        require(set(entries) == set(files), f'{archive_path.name}: ZIP/app file lists differ '
                f'(missing={sorted(set(files)-set(entries))}, extra={sorted(set(entries)-set(files))})')
        for name, path in files.items():
            require(not path.is_symlink(), f'{path}: unexpected symlink')
            require(digest(archive.read(name)) == digest(path.read_bytes()), f'{name}: ZIP/app bytes differ')
            require((entries[name].external_attr >> 16) & 0o777 == path.stat().st_mode & 0o777,
                    f'{name}: ZIP/app permissions differ')
    print(f'PASS macOS ZIP matches all {len(files)} app files and permissions ({metadata} verified AppleDouble entries)', flush=True)


def verify_windows_installers(root, release):
    """Verify optional user installers contain the exact current EXE and scripts."""
    sources = {
        'INSTALL.ko.txt': root / 'packaging/windows/INSTALL.ko.txt',
        'Install-ViberealStudio.ps1': root / 'packaging/windows/Install-ViberealStudio.ps1',
        'Uninstall-ViberealStudio.ps1': root / 'packaging/windows/Uninstall-ViberealStudio.ps1',
    }
    for label in ('x64', 'ARM64'):
        executable = f'Vibereal-Studio-Windows-{label}.exe'
        archive_path = release / f'Vibereal-Studio-Windows-{label}-Installer.zip'
        expected = {'Vibereal Studio.exe': release / executable}
        expected.update(sources)
        with zipfile.ZipFile(archive_path) as archive:
            entries = archive.infolist()
            names = [entry.filename for entry in entries]
            require(len(names) == len(set(names)) and set(names) == set(expected),
                    f'{archive_path.name}: installer file list differs from expected inputs')
            for entry in entries:
                require(not entry.is_dir() and (entry.external_attr >> 16) & 0o170000 in (0, 0o100000),
                        f'{archive_path.name}: {entry.filename} must be a regular file')
                require(archive.read(entry) == expected[entry.filename].read_bytes(),
                        f'{archive_path.name}: {entry.filename} differs from its source')
            require(archive.testzip() is None, f'{archive_path.name}: corrupt ZIP member')
        print(f'PASS {archive_path.name} contains the current executable and installer scripts', flush=True)


def verify(root, version, build, project_version=None, mesh_version=None,
           desktop_version=None, engine_version=None, *, contract_version=None):
    windows_resources.identity(version, build)
    release, assets = root / 'release', root / 'internal/gamebundle/assets'
    checksums(release, PRODUCTS)
    hashes = checksums(assets, {*TEMPLATES.values(), 'capabilities.json'})
    contract_bytes = (assets / 'capabilities.json').read_bytes()
    supported = validate_capabilities(contract_bytes, hashes, project_version, mesh_version,
                                      desktop_version, engine_version, contract_version=contract_version)
    verify_windows_installers(root, release)
    versions = json.loads(contract_bytes)
    contract_label = ('accepted by current Go consumer' if supported else
                      'historical overrides only; NOT accepted by current Go consumer')
    ui_contract = (f'/scene {versions["sceneVersion"]}/compiled behavior {versions["compiledBehaviorVersion"]}'
                   f'/runtime UI {versions["runtimeUIVersion"]}/game release {versions["gameReleaseVersion"]}'
                   + (f'/savegame runtime {versions["savegameRuntimeVersion"]}' if versions['version'] >= 5 else '')
                   if versions['version'] >= 4 else '/UI capabilities unspecified (historical v2)')
    print(f'PASS template contract v{versions["version"]}/project {versions["projectVersion"]}'
          f'/mesh {versions["meshVersion"]}/desktop {versions["desktopVersion"]}'
          f'/engine {versions["engineVersion"]}{ui_contract}: {contract_label}', flush=True)
    print('Reader/runtime contract only; product play/export admission and native hardware acceptance are separate.', flush=True)
    template_bytes = {name: (assets / name).read_bytes() for name in TEMPLATES.values()}
    template_bytes['capabilities.json'] = contract_bytes
    app = release / 'Vibereal Studio.app'
    info = plistlib.loads((app / 'Contents/Info.plist').read_bytes())
    require(info.get('CFBundleShortVersionString') == version and info.get('CFBundleVersion') == build,
            f'{app}: expected {version} build {build}')
    require(info.get('CFBundleExecutable') == 'Vibereal' and
            info.get('CFBundleDocumentTypes', [{}])[0].get('LSItemContentTypes') == ['studio.vibereal.project'] and
            info.get('UTExportedTypeDeclarations', [{}])[0].get('UTTypeTagSpecification', {}).get(
                'public.filename-extension') == ['vibereal'],
            f'{app}: missing .vibereal document registration')
    require((app / 'Contents/Helpers/ViberealHost').is_file(), f'{app}: missing Go host helper')
    verify_app_zip(release / 'Vibereal-Studio-macOS-Universal.zip', app)
    subprocess.run(['codesign', '--verify', '--deep', '--strict', '--verbose=2', str(app)],
                   check=True, capture_output=True, text=True)
    print(f'PASS macOS app version {version} build {build}, .vibereal association and strict deep local signature', flush=True)
    hosts = {f'macOS {CPUS[cpu]}': part for cpu, part in
             macho_slices((app / 'Contents/Helpers/ViberealHost').read_bytes(), 'macOS Go host').items()}
    native_ui = (root / 'native/bin/macos/studio').read_bytes()
    expected_sections = macho_sections(native_ui, 'current macOS UI')
    app_sections = macho_sections((app / 'Contents/MacOS/Vibereal').read_bytes(), 'released macOS app UI')
    require(app_sections == expected_sections, 'released macOS app UI: code/data sections differ from native/bin/macos/studio')
    with zipfile.ZipFile(io.BytesIO(template_bytes['macos-universal.zip'])) as archive:
        game_ui = archive.read('Contents/MacOS/GameUI')
        game = archive.read('Contents/MacOS/Game')
        license_bytes = (root / 'web/licenses.txt').read_bytes()
        verify_template_license(archive, license_bytes)
        verify_template_engine(archive, version, build, historical_v2=contract_version == 2 and not supported)
    require(macho_sections(game_ui, 'template GameUI') == expected_sections,
            'template GameUI: code/data sections differ from native/bin/macos/studio')
    mac_images = {**hosts, **{f'player {CPUS[cpu]}': part for cpu, part in macho_slices(game, 'macOS player').items()}}
    mac_native = {}
    for name in ('studio', 'metal', 'opengl'):
        data = (root / 'native/bin/macos' / name).read_bytes()
        macho_slices(data, 'macOS native ' + name)
        mac_native['macOS native ' + name] = data
    verify_embedded_files(mac_images, {**mac_native, 'licenses.txt': license_bytes})
    print('PASS Universal Go host/player, macOS app UI and viewers, embedded bytes and signing variants', flush=True)
    for arch, label, machine in [('amd64', 'x64', 0x8664), ('arm64', 'ARM64', 0xaa64)]:
        versioned = []
        host = (release / f'Vibereal-Studio-Windows-{label}.exe').read_bytes()
        player = gzip.decompress(template_bytes[f'windows-{arch}.exe.gz'])
        for name, data in [('host', host), ('player', player)]:
            pe_machine(data, machine, f'Windows {label} {name}')
            versioned.append(verify_windows_version(data, version, build, 'editor' if name == 'host' else 'player', arch,
                              historical_v2=contract_version == 2 and not supported))
        windows_native = {}
        for name in ('studio', 'd3d11', 'opengl'):
            data = (root / f'native/bin/windows-{arch}/{name}.exe').read_bytes()
            pe_machine(data, machine, f'Windows {label} native {name}')
            versioned.append(verify_windows_version(data, version, build, 'helper' if name == 'studio' else name, arch,
                              historical_v2=contract_version == 2 and not supported))
            windows_native[f'Windows {label} native {name}'] = data
        verify_embedded_files({f'Windows {label} host': host, f'Windows {label} player': player},
                              {**windows_native, 'licenses.txt': license_bytes})
        hosts[f'Windows {label}'] = host
        metadata = (f'engine VERSIONINFO {version} build {build} and roles' if all(versioned) else
                    f'historical v2 VERSIONINFO absent in {versioned.count(False)} images; NOT current metadata support')
        print(f'PASS Windows {label} host/player/helper/viewers PE architecture, {metadata}, embedded bytes', flush=True)
    print('PASS current license text in Mac template and all host/player binaries', flush=True)
    for label, host in hosts.items():
        for name, data in template_bytes.items():
            require(data in host, f'{label}: embedded {name} differs from current template asset')
        print(f'PASS {label} embeds all three current player templates and their contract', flush=True)
    print(f'PASS release consistency ({contract_label}). '
          'Hardware/GPU execution, publisher signing and notarization are separate checks.')


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--root', type=Path, default=ROOT,
                        help='artifact source layout (contract consumer comes from this verifier source tree)')
    parser.add_argument('--version', default='1.14.0')
    parser.add_argument('--build', default='15')
    parser.add_argument('--project-version', type=int)
    parser.add_argument('--mesh-version', type=int)
    parser.add_argument('--desktop-version', type=int)
    parser.add_argument('--engine-version', type=int)
    parser.add_argument('--contract-version', type=int,
                        help='2 or 4 or 5 only for historical artifacts; v2 needs older explicit project/engine versions, v4/v5 need explicit matching versions; default requires current v6')
    args = parser.parse_args()
    if sys.platform != 'darwin':
        parser.error('Run on macOS so strict codesign verification is available.')
    try:
        verify(args.root.resolve(strict=True), args.version, args.build, args.project_version, args.mesh_version,
               args.desktop_version, args.engine_version, contract_version=args.contract_version)
    except (ValueError, OSError, KeyError, EOFError, struct.error, plistlib.InvalidFileException,
            zipfile.BadZipFile, subprocess.SubprocessError) as error:
        detail = error.stderr.strip() if isinstance(error, subprocess.CalledProcessError) and error.stderr else str(error)
        print('FAIL ' + detail, file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
