"""Accept saved release settings using real CLI exports and Mac CPU player pipes.

No default app, native window, GPU, Wine, provider or credential store is opened.
Requires a freshly built editor and its matching contract6 template directory.
"""
import argparse
import array
import base64
from contextlib import contextmanager
import copy
import gzip
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import plistlib
import stat
import struct
import subprocess
import sys
import unicodedata
import zipfile
import zlib

from native_export_cli import Acceptance, TARGETS, clean_environment, digest, require, reserve_output
from native_pipe import Studio
from game_ui_package import cases as ui_cases, UNAVAILABLE

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / 'tools'))
from windows_resources import pe_resources, version_info
from verify_release import macho_sections

PIXEL = (30, 100, 220, 128)
SAVED_FILE_REJECTED = '프로젝트 저장 파일 형식 14는 게임 실행 데이터가 아닙니다. 편집기에서 게임을 다시 내보내세요.'
TEMPLATE_FILES = {'macos-universal': 'macos-universal.zip',
                  'windows-amd64': 'windows-amd64.exe.gz', 'windows-arm64': 'windows-arm64.exe.gz'}


def rgba_png(size):
    """Independent fixture writer: constant RGBA8 rows, no production icon code."""
    def chunk(kind, data):
        return struct.pack('>I', len(data)) + kind + data + struct.pack('>I', zlib.crc32(kind + data))
    rows = (b'\0' + bytes(PIXEL) * size) * size
    return (b'\x89PNG\r\n\x1a\n' + chunk(b'IHDR', struct.pack('>IIBBBBB', size, size, 8, 6, 0, 0, 0))
            + chunk(b'IDAT', zlib.compress(rows)) + chunk(b'IEND', b''))


def png_pixels(raw, size):
    """Decode RGBA8 PNG filters independently; inspect actual exported frame pixels."""
    require(raw.startswith(b'\x89PNG\r\n\x1a\n'), 'icon frame is not PNG')
    at, packed, header, ended = 8, bytearray(), None, False
    while at < len(raw):
        require(at + 12 <= len(raw), 'truncated PNG chunk')
        length = struct.unpack_from('>I', raw, at)[0]
        kind = raw[at + 4:at + 8]
        require(at + 12 + length <= len(raw), 'PNG chunk length')
        data = raw[at + 8:at + 8 + length]
        require(zlib.crc32(kind + data) == struct.unpack_from('>I', raw, at + 8 + length)[0], 'PNG CRC')
        if kind == b'IHDR':
            require(header is None and at == 8 and length == 13, 'PNG header ordering')
            header = struct.unpack('>IIBBBBB', data)
        elif kind == b'IDAT':
            packed.extend(data)
        elif kind == b'IEND':
            require(length == 0 and at + 12 == len(raw), 'PNG ending')
            ended = True
        at += length + 12
    require(ended and header == (size, size, 8, 6, 0, 0, 0), 'PNG dimensions/format')
    stride = size * 4
    decoder = zlib.decompressobj()
    pixels = decoder.decompress(bytes(packed), (stride + 1) * size + 1)
    require(len(pixels) == (stride + 1) * size and decoder.eof and not decoder.unused_data,
            'PNG decompressed length/stream')
    previous = bytearray(stride)
    for y in range(size):
        offset = y * (stride + 1)
        kind, row = pixels[offset], bytearray(pixels[offset + 1:offset + 1 + stride])
        require(kind <= 4, 'PNG filter')
        for x in range(stride):
            a, b, c = (row[x - 4] if x >= 4 else 0), previous[x], (previous[x - 4] if x >= 4 else 0)
            if kind == 1:
                row[x] = (row[x] + a) & 255
            elif kind == 2:
                row[x] = (row[x] + b) & 255
            elif kind == 3:
                row[x] = (row[x] + (a + b) // 2) & 255
            elif kind == 4:
                p = a + b - c
                distances = (abs(p - a), abs(p - b), abs(p - c))
                predictor = (a, b, c)[distances.index(min(distances))]
                row[x] = (row[x] + predictor) & 255
        require(all(row[x + 3] == 128 and all(abs(row[x + i] - PIXEL[i]) <= 2 for i in range(3))
                    for x in range(0, stride, 4)), 'icon RGBA pixels/alpha changed')
        previous = row


def icns_frames(raw, source_size):
    require(len(raw) >= 8 and raw[:4] == b'icns' and struct.unpack_from('>I', raw, 4)[0] == len(raw), 'ICNS header')
    wanted = {b'icp4': 16, b'icp5': 32, b'icp6': 64, b'ic07': 128, b'ic08': 256,
              b'ic11': 32, b'ic12': 64, b'ic13': 256}
    if source_size == 1024:
        wanted.update({b'ic09': 512, b'ic10': 1024, b'ic14': 512})
    at = 8
    while at < len(raw):
        require(at + 8 <= len(raw), 'ICNS chunk header')
        kind, length = raw[at:at + 4], struct.unpack_from('>I', raw, at + 4)[0]
        require(kind in wanted and 8 < length <= len(raw) - at, 'ICNS frame type/length')
        png_pixels(raw[at + 8:at + length], wanted.pop(kind))
        at += length
    require(not wanted, 'ICNS missing representation')


def game_filename(name):
    value = ''.join('_' if unicodedata.category(c) == 'Cc' or c in '<>:"/\\|?*' else c for c in name).strip(' .')
    while len(value.encode()) > 240:
        value = value[:-1]
    return value or 'Game'


def archive_files(path):
    with zipfile.ZipFile(path) as archive:
        names = archive.namelist()
        require(len(set(names)) == len(names), 'duplicate archive entry')
        result = {}
        for item in archive.infolist():
            require(not PurePosixPath(item.filename).is_absolute() and '..' not in PurePosixPath(item.filename).parts
                    and '\\' not in item.filename and stat.S_ISREG(item.external_attr >> 16), 'unsafe/nonregular archive entry')
            require(item.file_size <= 128 << 20, 'oversized archive entry')
            result[item.filename] = (archive.read(item), item.external_attr >> 16 & 0o777)
        return result


def payload_from_windows(raw):
    magic = b'VIBEREAL-GAME-v1!'
    footer = 32 + 8 + len(magic)
    require(len(raw) > footer + 64 and raw.endswith(magic), 'Windows payload footer')
    length = struct.unpack_from('<Q', raw, len(raw) - len(magic) - 8)[0]
    require(0 < length <= 32 << 20 and length + footer < len(raw), 'Windows payload length')
    payload = raw[-footer - length:-footer]
    require(hashlib.sha256(payload).digest() == raw[-footer:-footer + 32], 'Windows payload digest')
    return payload


def pe_layout(raw):
    require(len(raw) > 64 and raw[:2] == b'MZ', 'DOS header')
    offset = struct.unpack_from('<I', raw, 60)[0]
    require(raw[offset:offset + 4] == b'PE\0\0', 'PE header')
    machine, count = struct.unpack_from('<HH', raw, offset + 4)
    optional = offset + 24
    size = struct.unpack_from('<H', raw, offset + 20)[0]
    require(struct.unpack_from('<H', raw, optional)[0] == 0x20b and
            struct.unpack_from('<H', raw, optional + 68)[0] == 2, 'PE32+ GUI subsystem')
    table = optional + size
    sections = []
    for i in range(count):
        at = table + i * 40
        virtual_size, rva, raw_size, raw_offset = struct.unpack_from('<IIII', raw, at + 8)
        require(raw_offset + raw_size <= len(raw), 'PE section bounds')
        sections.append(dict(name=raw[at:at + 8].rstrip(b'\0'), header=at, offset=raw_offset,
                             bytes=raw_size, virtualSize=virtual_size, rva=rva))
    require(sections and sections[-1]['name'] == b'.rsrc', 'PE final resource section')
    return machine, optional, sections


def pe_checksum(raw, optional):
    data = bytearray(raw)
    data[optional + 64:optional + 68] = b'\0' * 4
    if len(data) % 2:
        data.append(0)
    words = array.array('H')
    words.frombytes(data)
    if sys.byteorder != 'little':
        words.byteswap()
    total = sum(words)
    while total >> 16:
        total = (total & 65535) + (total >> 16)
    return (total + len(raw)) & 0xffffffff


def check_pe_carrier(raw, template, target):
    payload = payload_from_windows(raw)
    machine, optional, sections = pe_layout(raw)
    old_machine, old_optional, old_sections = pe_layout(template)
    require(machine == old_machine == {'windows-amd64': 0x8664, 'windows-arm64': 0xaa64}[target]
            and optional == old_optional and len(sections) == len(old_sections), 'PE architecture/layout changed')
    for before, after in zip(old_sections[:-1], sections[:-1]):
        require(before == after and template[before['offset']:before['offset'] + before['bytes']]
                == raw[after['offset']:after['offset'] + after['bytes']], 'PE nonresource code/data changed')
    limit = old_sections[-1]['offset']
    before, after = bytearray(template[:limit]), bytearray(raw[:limit])
    for at in (optional + 8, optional + 56, optional + 64, optional + 132,
               old_sections[-1]['header'] + 8, old_sections[-1]['header'] + 16):
        before[at:at + 4] = after[at:at + 4] = b'\0' * 4
    require(before == after, 'PE changed outside resources/six permitted header fields')
    resource, old_resource = sections[-1], old_sections[-1]
    section_alignment, file_alignment = struct.unpack_from('<II', template, optional + 32)
    require(section_alignment == 4096 and file_alignment == 512, 'PE template alignment contract')
    aligned = lambda n, alignment: (n + alignment - 1) // alignment * alignment
    directory_rva, directory_size = struct.unpack_from('<II', raw, optional + 128)
    require(resource['offset'] == old_resource['offset'] and resource['rva'] == old_resource['rva'] == directory_rva
            and resource['virtualSize'] == directory_size > 0, 'PE resource RVA/virtual/directory size')
    require(resource['bytes'] == aligned(directory_size, file_alignment), 'PE aligned resource raw size')
    require(struct.unpack_from('<I', raw, optional + 56)[0] == aligned(directory_rva + directory_size, section_alignment),
            'PE aligned SizeOfImage')
    old_initialized = struct.unpack_from('<I', template, optional + 8)[0]
    require(struct.unpack_from('<I', raw, optional + 8)[0] == old_initialized - old_resource['bytes'] + resource['bytes'],
            'PE SizeOfInitializedData')
    resource_end = resource['offset'] + resource['bytes']
    footer_bytes = 32 + 8 + len(b'VIBEREAL-GAME-v1!')
    require(resource_end == len(raw) - len(payload) - footer_bytes, 'PE resource end does not meet payload start')
    require(not any(raw[resource['offset'] + directory_size:resource_end]), 'PE resource padding is not zero')
    require(struct.unpack_from('<I', raw, optional + 64)[0] == pe_checksum(raw, optional), 'PE full-file checksum')
    return payload


def check_windows_icons(resources):
    group = resources[(14, 1, 0x409)]
    require(len(group) == 90 and struct.unpack_from('<HHH', group) == (0, 1, 6), 'Windows icon group')
    for i, size in enumerate((16, 32, 48, 64, 128, 256)):
        at = 6 + i * 14
        width, height, colors, reserved, planes, bits, length, identifier = struct.unpack_from('<BBBBHHIH', group, at)
        require((width or 256, height or 256) == (size, size), 'Windows icon directory dimensions')
        require((colors, reserved, planes, bits) == (0, 0, 1, 32), 'Windows icon directory format')
        frame = resources[(3, identifier, 0x409)]
        require(len(frame) == length, 'Windows icon byte count')
        png_pixels(frame, size)


def check_windows_version(fixed, values, original_fixed, release, engine):
    require(fixed[6:] == original_fixed[6:], 'Windows VERSIONINFO flags/OS/type changed')
    numbers = [*map(int, release['versionString'].split('.')), release['build']]
    pair = (numbers[0] << 16 | numbers[1], numbers[2] << 16 | numbers[3])
    require(fixed[2:6] == pair + pair, 'Windows numeric game version')
    expected = {'ProductName': release['effectiveTitle'], 'FileDescription': release['effectiveTitle'],
                'FileVersion': release['versionString'] + '.' + str(release['build']),
                'ProductVersion': release['versionString'], 'InternalName': 'Game', 'OriginalFilename': 'Game.exe',
                'ViberealEngineVersion': engine['engineVersion'], 'ViberealEngineBuild': str(engine['engineBuild'])}
    require(values == expected, 'Windows game/engine string identity')


def check_windows(raw, template, target, release, engine, icon_size):
    payload = check_pe_carrier(raw, template, target)
    resources, originals = pe_resources(raw), pe_resources(template)
    fixed, values = version_info(resources[(16, 1, 0x409)])
    original_fixed, _ = version_info(originals[(16, 1, 0x409)])
    check_windows_version(fixed, values, original_fixed, release, engine)
    require((10, 12, 0x409) not in originals, 'template already owns the reserved creator-window resource')
    require((10, 13, 0x409) not in originals, 'template already owns the reserved creator-window-mode resource')
    require((10, 14, 0x409) not in originals, 'template already owns the reserved creator-graphics-quality resource')
    require((10, 15, 0x409) not in originals, 'template already owns the reserved creator-interaction-key resource')
    require(resources.get((10, 12, 0x409)) == struct.pack('<I', release.get('windowPreset', 0)),
            'Windows creator window preset resource')
    require(resources.get((10, 13, 0x409)) == struct.pack('<I', release.get('windowMode', 0)),
            'Windows creator window mode resource')
    require(resources.get((10, 14, 0x409)) == struct.pack('<I', release.get('graphicsQuality', 0)),
            'Windows creator graphics quality resource')
    require(resources.get((10, 15, 0x409)) == release.get('interactionKey', 'KeyE').encode('ascii'),
            'Windows creator interaction key resource')
    for key, value in originals.items():
        if key[0] == 16 or icon_size and (key[0] == 3 or key[0] == 14 and key[1] == 1):
            continue
        require(resources[key] == value, 'unrelated/default Windows resource changed')
    if icon_size:
        check_windows_icons(resources)
    return payload


def check_mac(path, template, project_name, release, engine, icon_size):
    files = archive_files(path)
    prefix = game_filename(release['effectiveTitle']) + '.app/'
    expected = set(template) | {'Contents/Info.plist', 'Contents/Resources/game.json', 'Contents/_CodeSignature/CodeResources'}
    require(len(files) == 8 and set(files) == {prefix + n for n in expected}, 'Mac exact eight-file output')
    info = plistlib.loads(files[prefix + 'Contents/Info.plist'][0])
    for key, value in {'CFBundleName': release['effectiveTitle'], 'CFBundleDisplayName': release['effectiveTitle'],
                       'CFBundleShortVersionString': release['versionString'], 'CFBundleVersion': str(release['build']),
                       'CFBundleIdentifier': 'studio.vibereal.game.' + digest(project_name.encode())[:16],
                       'ViberealDefaultWindowPreset': release.get('windowPreset', 0),
                       'ViberealDefaultWindowMode': release.get('windowMode', 0),
                       'ViberealDefaultGraphicsQuality': release.get('graphicsQuality', 0),
                       'ViberealDefaultInteractionKey': release.get('interactionKey', 'KeyE'),
                       'ViberealEngineVersion': engine['engineVersion'], 'ViberealEngineBuild': str(engine['engineBuild']),
                       'CFBundleIconFile': 'Game.icns'}.items():
        require(info[key] == value, 'Mac game/engine identity: ' + key)
    for name, (data, mode) in files.items():
        require(mode == (0o755 if '/MacOS/' in name else 0o644), 'Mac exported file mode')
    for name in ('Contents/MacOS/GameUI', 'Contents/Resources/licenses.txt', 'Contents/Resources/engine.json'):
        require(files[prefix + name] == template[name], 'Mac template helper/license/identity changed')
    for name in ('Contents/MacOS/Game', 'Contents/MacOS/GameUI'):
        require(macho_sections(files[prefix + name][0], 'exported ' + name) ==
                macho_sections(template[name][0], 'template ' + name),
                'Mac Universal architectures or file-backed code/data sections changed')
    icon = files[prefix + 'Contents/Resources/Game.icns'][0]
    if icon_size:
        icns_frames(icon, icon_size)
    else:
        require(icon == template['Contents/Resources/Game.icns'][0], 'Mac default icon changed')
    seal = plistlib.loads(files[prefix + 'Contents/_CodeSignature/CodeResources'][0])['files2']
    for name in ('game.json', 'Game.icns', 'engine.json', 'licenses.txt'):
        require(seal['Resources/' + name]['hash2'] == hashlib.sha256(files[prefix + 'Contents/Resources/' + name][0]).digest(), 'Mac resource seal: ' + name)
    return files[prefix + 'Contents/Resources/game.json'][0], files


@contextmanager
def player_environment(tmp):
    old = dict(os.environ)
    clean = clean_environment(tmp)
    os.environ.clear()
    os.environ.update(clean)
    try:
        yield
    finally:
        os.environ.clear()
        os.environ.update(old)


def play_mac(acceptance, label, files, title, start_level):
    destination = acceptance.output / ('relocated-' + label)
    destination.mkdir()
    for name, (data, mode) in files.items():
        path = destination / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)
        path.chmod(mode)
    app = next(destination.glob('*.app'))
    verified = subprocess.run(['/usr/bin/codesign', '--verify', '--all-architectures', '--deep', '--strict', str(app)],
                              capture_output=True, timeout=30, env=clean_environment(acceptance.tmp))
    for stream in ('stdout', 'stderr'):
        (acceptance.logs / (label + '.codesign.' + stream)).write_bytes(getattr(verified, stream))
    require(verified.returncode == 0, 'Mac exported bundle local signature')
    before = {str(p.relative_to(app)): digest(p.read_bytes()) for p in app.rglob('*') if p.is_file()}
    peer = None
    try:
        with player_environment(acceptance.tmp):
            peer = Studio(app / 'Contents/MacOS/Game', destination, arguments=['--player-pipe'])
        peer.send('ready')
        state = peer.expect('state', lambda s: s.get('playing'))
        require(state['player'] and state['projectName'] == title and state['activeLevelId'] == start_level,
                'relocated Mac player did not use release/core start identity')
        frame = peer.expect('frame')
        require(frame['frame']['poses'], 'relocated Mac player has no CPU frame')
        (acceptance.logs / (label + '.player.json')).write_text(json.dumps({'state': state, 'frame': frame}, ensure_ascii=False) + '\n')
    finally:
        if peer is not None:
            peer.close()
    after = {str(p.relative_to(app)): digest(p.read_bytes()) for p in app.rglob('*') if p.is_file()}
    require(before == after, 'Mac player changed sealed game files')


def reject_saved_file_in_player(acceptance, files, saved_wrapper):
    """A private damaged package must fail before scratch/helper initialization."""
    package = acceptance.output / 'invalid-saved-file-payload'
    executable = package / 'Contents/MacOS/Game'
    executable.parent.mkdir(parents=True)
    player = next(data for name, (data, _) in files.items() if name.endswith('/Contents/MacOS/Game'))
    executable.write_bytes(player)
    executable.chmod(0o755)
    payload = package / 'Contents/Resources/game.json'
    payload.parent.mkdir()
    payload.write_bytes(saved_wrapper)
    blocked = acceptance.output / 'not-a-scratch-directory'
    blocked.write_bytes(b'preserve')
    before = {str(p.relative_to(package)): digest(p.read_bytes()) for p in package.rglob('*') if p.is_file()}
    result = subprocess.run([str(executable), '--player-pipe'], input=b'', capture_output=True,
                            timeout=15, env=clean_environment(blocked))
    for stream in ('stdout', 'stderr'):
        (acceptance.logs / ('saved-file-player.' + stream)).write_bytes(getattr(result, stream))
    require(result.returncode == 1 and not result.stdout and SAVED_FILE_REJECTED in result.stderr.decode('utf-8'),
            'player did not reject authoring file14 before scratch/helper')
    require(before == {str(p.relative_to(package)): digest(p.read_bytes()) for p in package.rglob('*') if p.is_file()}
            and blocked.read_bytes() == b'preserve', 'damaged package rejection changed inputs')
    acceptance.report['cases'].append(dict(name='saved-file14-player-rejection',status='PASS',exit=result.returncode,
                                           stderrSHA256=digest(result.stderr),sourceSHA256=digest(saved_wrapper)))
    acceptance.save()


def run(editor, templates, output, engine_version, engine_build):
    output = reserve_output(output)
    acceptance = Acceptance(editor, output)
    acceptance.report.update(scope='Actual saved envelope14 CLI all-target export, artifact inspection and relocated Mac --player-pipe CPU execution',
                             limitations=['No native GUI/GPU, icon display, Windows execution, Wine, real provider or credential store.',
                                          'CPU pipe acknowledgement and local ad-hoc codesign verification do not prove graphics, signing identity or notarization.'])
    acceptance.save()
    try:
        require(editor.is_file() and os.access(editor, os.X_OK), 'editor executable is missing')
        acceptance.report['inputs'] = {'editor': str(editor), 'editorSHA256': digest(editor.read_bytes()),
                                       'driverSHA256': digest(Path(__file__).read_bytes()), 'templateDirectory': str(templates)}
        caps = json.loads((templates / 'capabilities.json').read_bytes())
        require(caps['version'] == 6 and caps['gameReleaseVersion'] == 1 and
                caps['savegameRuntimeVersion'] == 1 and caps['windowsProjectCompressionVersion'] == 1,
                'current contract6 templates with Windows project compression required')
        carriers = {target: (templates / name).read_bytes() for target, name in TEMPLATE_FILES.items()}
        require(all(caps['hashes'][target] == digest(raw) for target, raw in carriers.items()), 'template manifest hash mismatch')
        mac_template = archive_files(templates / TEMPLATE_FILES['macos-universal'])
        require(len(mac_template) == 5, 'Mac current template needs five files')
        engine = json.loads(mac_template['Contents/Resources/engine.json'][0])
        require(engine == dict(format=1, engineVersion=engine_version, engineBuild=int(engine_build)), 'engine identity differs from requested package')
        acceptance.report['inputs']['templates'] = {target: digest(raw) for target, raw in carriers.items()}
        base = json.loads((ROOT / 'examples/Portal-Trail.vibereal.json').read_bytes())
        base['name'], base['activeLevelId'] = '원본 출시 프로젝트', 'frost-ruins'
        base['assets'].append(dict(base['assets'][0], id='unused', name='미사용 모델'))
        for label, icon_size, window_preset, window_mode, graphics_quality in [('defaults', 0, 0, 0, 0), ('custom256', 256, 1, 0, 0), ('custom1024', 1024, 2, 1, 1), ('inherited-title', 0, 3, 0, 0), ('quality-only', 0, 0, 0, 1), ('interaction-key', 0, 0, 0, 0)]:
            project = copy.deepcopy(base)
            settings = dict(version=4 if label == 'interaction-key' else 3 if graphics_quality else 2 if window_mode else 1, title='', versionString='1.0.0', build=1)
            if window_preset:
                settings['windowPreset'] = window_preset
            if window_mode:
                settings['windowMode'] = window_mode
            if graphics_quality:
                settings['graphicsQuality'] = graphics_quality
            if label == 'interaction-key':
                settings['interactionKey'] = 'KeyQ'
            if label != 'defaults':
                settings.update(title='출시 <게임> & ' + label + ' 🚀', versionString='2.3.4', build=7)
            if label == 'inherited-title':
                settings['title'] = ''
            if icon_size:
                settings['icon'] = {'png': base64.b64encode(rgba_png(icon_size)).decode()}
            release = dict(settings, effectiveTitle=settings['title'] or project['name'])
            release.setdefault('windowPreset', 0)
            release.setdefault('windowMode', 0)
            release.setdefault('graphicsQuality', 0)
            release.setdefault('interactionKey', 'KeyE')
            source = output / (label + '.vibereal.json')
            original = (json.dumps(dict(version=14, project=project, release=settings), ensure_ascii=False) + '\n').encode()
            source.write_bytes(original)
            destination = output / ('export-' + label)
            value, stdout = acceptance.invoke(label, acceptance.cli(source, 'all', destination), 0)
            require(value['project'] == str(source) and value['output'] == str(destination) and value['requestedTarget'] == 'all'
                    and value['sourceSHA256'] == digest(original), 'CLI source snapshot identity')
            require((destination / 'export-report.json').read_bytes() == stdout, 'CLI stdout/disk report mismatch')
            require([item['target'] for item in value['targets']] == list(TARGETS) and
                    {p.name for p in destination.iterdir()} == {'export-report.json', *TARGETS.values()}, 'CLI output target/file set')
            expected = copy.deepcopy(project)
            expected['name'], expected['activeLevelId'] = release['effectiveTitle'], project['startLevelId']
            expected['assets'] = [asset for asset in expected['assets'] if asset['id'] != 'unused']
            for item in value['targets']:
                target = item['target']
                require(item['status'] == 'succeeded' and item['file'] == TARGETS[target], 'CLI target result')
                path = destination / item['file']
                raw = path.read_bytes()
                require(item['sha256'] == digest(raw), 'CLI artifact SHA mismatch')
                if target == 'macos-universal':
                    payload, files = check_mac(path, mac_template, project['name'], release, engine, icon_size)
                else:
                    payload = check_windows(raw, gzip.decompress(carriers[target]), target, release, engine, icon_size)
                core = json.loads(payload)
                require('release' not in core and 'project' not in core and core == expected, 'runtime core payload differs from source or contains envelope14')
                acceptance.report['artifacts'].append(dict(case=label,target=target,path=str(path.relative_to(output)),sha256=digest(raw),payloadSHA256=digest(payload)))
                acceptance.save()
                if target == 'macos-universal':
                    play_mac(acceptance, label, files, release['effectiveTitle'], project['startLevelId'])
                    if label == 'custom256':
                        reject_saved_file_in_player(acceptance, files, original)
            require(source.read_bytes() == original, 'CLI changed saved envelope/icon/source')
        for label, project in ui_cases():
            source = output / ('ui13-' + label + '.json')
            original = json.dumps(dict(version=14, project=project, release=dict(version=1,title='UI Guard',versionString='1.2.3',build=2))).encode()
            source.write_bytes(original)
            destination = output / ('rejected-' + label)
            acceptance.early_failure('ui13-' + label, acceptance.cli(source, 'all', destination), destination, message=UNAVAILABLE)
            require(source.read_bytes() == original, 'UI13 rejection changed saved wrapper')
        acceptance.report['result'] = 'PASS'
    except BaseException as error:
        acceptance.report.update(result='FAIL', error=str(error))
        raise
    finally:
        acceptance.save()
    return acceptance.report


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--editor', type=Path, required=True)
    parser.add_argument('--templates', type=Path, required=True)
    parser.add_argument('--output', type=Path, required=True)
    parser.add_argument('--engine-version', required=True)
    parser.add_argument('--engine-build', required=True)
    args = parser.parse_args()
    if sys.platform != 'darwin':
        parser.error('Run on macOS for local signature and relocated CPU player checks; Windows/Wine execution is not used.')
    print(json.dumps(run(args.editor.absolute(), args.templates.absolute(), args.output.absolute(),
                         args.engine_version, args.engine_build), ensure_ascii=False))
