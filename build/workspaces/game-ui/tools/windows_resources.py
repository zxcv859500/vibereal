"""Windows build identity, VERSIONINFO generation and bounded static PE inspection.

All writers are explicit calls used in an isolated package source copy. Importing
this module never runs a process. Engine build identity is not an authored game's
version/title. Game exports use the separate portable Go resource writer to
apply authored branding while preserving this engine identity.

Format: https://learn.microsoft.com/en-us/windows/win32/menurc/versioninfo-resource
"""
import os
from pathlib import Path
import re
import shutil
import struct
import subprocess
import tempfile

ARCHES = {'amd64': ('x86_64', 0x8664), 'arm64': ('aarch64', 0xaa64)}
ROLES = {
    'editor': ('Vibereal Studio Editor', 'Vibereal'),
    'player': ('Vibereal Game Player', 'Game'),
    'helper': ('Vibereal Native UI', 'StudioUI'),
    'd3d11': ('Vibereal Direct3D Viewer', 'd3d11'),
    'opengl': ('Vibereal OpenGL Viewer', 'opengl'),
}


def identity(version, build):
    if not isinstance(version, str) or not re.fullmatch(r'(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})', version):
        raise ValueError('version must be three decimal components in 0..65535 without leading zeroes')
    if not isinstance(build, str) or not re.fullmatch(r'[1-9][0-9]{0,4}', build):
        raise ValueError('build must be a decimal integer in 1..65535 without leading zeroes')
    if any(int(n) > 65535 for n in version.split('.')) or int(build) > 65535:
        raise ValueError('Windows version components and build must fit an unsigned16-bit WORD (65535 maximum)')
    return version, build


def expected_strings(version, build, role, arch):
    identity(version, build)
    if role not in ROLES or arch not in ARCHES:
        raise ValueError('unknown Windows resource role or architecture')
    description, internal = ROLES[role]
    original = {'editor': 'Vibereal-Studio-Windows-' + ('x64' if arch == 'amd64' else 'ARM64') + '.exe',
                'player': 'Game.exe', 'helper': 'studio.exe'}.get(role, role + '.exe')
    return {'FileDescription': description, 'FileVersion': version + '.' + build,
            'InternalName': internal, 'OriginalFilename': original,
            'ProductName': 'Vibereal Studio', 'ProductVersion': version}


def rc_quote(value):
    if any(ord(c) < 32 for c in value):
        raise ValueError('control character in Windows resource string/path')
    return '"' + value.replace('\\', '\\\\').replace('"', '\\"') + '"'


def version_rc(version, build, role, arch):
    strings = expected_strings(version, build, role, arch)
    numbers = ','.join(version.split('.') + [build])
    lines = ['LANGUAGE 9, 1', '1 VERSIONINFO', ' FILEVERSION ' + numbers,
             ' PRODUCTVERSION ' + numbers, ' FILEFLAGSMASK 0x3fL', ' FILEFLAGS 0x0L',
             ' FILEOS 0x40004L', ' FILETYPE 0x1L', ' FILESUBTYPE 0x0L', 'BEGIN',
             ' BLOCK "StringFileInfo"', ' BEGIN', '  BLOCK "040904b0"', '  BEGIN']
    lines.extend('   VALUE ' + rc_quote(k) + ', ' + rc_quote(v) for k, v in strings.items())
    lines += ['  END', ' END', ' BLOCK "VarFileInfo"', ' BEGIN',
              '  VALUE "Translation", 0x0409, 1200', ' END', 'END', '']
    return '\n'.join(lines)


def windres(arch):
    if arch not in ARCHES:
        raise ValueError('unknown Windows architecture')
    name = ARCHES[arch][0] + '-w64-mingw32-windres'
    found = str(Path(os.environ['LLVM_MINGW_BIN']) / name) if 'LLVM_MINGW_BIN' in os.environ else shutil.which(name)
    if not found:
        raise ValueError('Set LLVM_MINGW_BIN to the LLVM-MinGW bin directory containing ' + name)
    return found


def compile_resource(root, arch, role, version, build, output, extra_rc=None):
    """Compile first, then atomically replace only the requested copied output."""
    text = version_rc(version, build, role, arch)  # Validate before any writes/process.
    compiler = windres(arch)
    root, output = Path(root), Path(output)
    cwd = root
    if extra_rc is not None:
        extra_rc = Path(extra_rc)
        text = extra_rc.read_text(encoding='utf-8') + '\n' + text
        cwd = extra_rc.parent
    elif role in ('editor', 'player'):
        text = ('1 ICON ' + rc_quote((root / 'packaging/icon.ico').as_posix()) + '\n'
                '1 24 ' + rc_quote((root / 'packaging/windows.manifest').as_posix()) + '\n' + text)
    output.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='vibereal-version-', dir=output.parent) as folder:
        source, obj = Path(folder) / 'version.rc', Path(folder) / 'version.o'
        source.write_text(text, encoding='utf-8')
        subprocess.run([compiler, '--codepage=65001', '-i', str(source), '-O', 'coff', '-o', str(obj)],
                       cwd=cwd, check=True)
        data = obj.read_bytes()
        if len(data) < 20 or struct.unpack_from('<H', data)[0] != ARCHES[arch][1]:
            raise ValueError('windres output has the wrong COFF architecture')
        obj.chmod(0o644)
        os.replace(obj, output)
    return output


def go_resource(root, arch, role, version, build):
    if role not in ('editor', 'player'):
        raise ValueError('Go resource role must be editor or player')
    return compile_resource(root, arch, role, version, build, Path(root) / ('icon_windows_' + arch + '.syso'))


def pe_resources(data):
    """Read numeric type/id/language resource leaves without loading the PE.

    Reject ambiguous, truncated, cyclic, oversized or duplicate directories and
    section mappings. Resource data can live outside the directory section.
    """
    def need(ok, message):
        if not ok:
            raise ValueError('PE resources: ' + message)
    def unpack(fmt, offset):
        need(0 <= offset and offset + struct.calcsize(fmt) <= len(data), 'truncated header')
        return struct.unpack_from(fmt, data, offset)
    need(len(data) >= 64 and data[:2] == b'MZ', 'missing DOS header')
    pe, = unpack('<I', 60)
    need(data[pe:pe + 4] == b'PE\0\0', 'missing PE signature')
    count, = unpack('<H', pe + 6)
    optsize, = unpack('<H', pe + 20)
    opt = pe + 24
    need(0 < count <= 96 and optsize >= 136, 'invalid section/optional header size')
    need(opt + optsize + count * 40 <= len(data), 'truncated section table')
    magic, = unpack('<H', opt)
    need(magic == 0x20b, 'expected PE32+')
    directories, = unpack('<I', opt + 108)
    need(directories >= 3, 'missing resource directory slot')
    rva, size = unpack('<II', opt + 128)
    if not rva and not size:
        return {}
    need(rva > 0 and 16 <= size <= 16 << 20, 'invalid resource directory size')
    sections = []
    for i in range(count):
        virtual_size, address, raw_size, raw = unpack('<IIII', opt + optsize + i * 40 + 8)
        need(raw + raw_size <= len(data), 'truncated section')
        sections.append((address, raw_size, raw))
    def mapped(address, length):
        matches = [raw + address - base for base, size, raw in sections
                   if base <= address and address + length <= base + size]
        need(length >= 0 and len(matches) == 1, 'unmapped or ambiguous resource RVA')
        return matches[0]
    base = mapped(rva, size)
    result, seen = {}, set()
    total = 0
    def walk(offset, path):
        nonlocal total
        need(offset not in seen and len(seen) < 512, 'duplicate/cyclic resource directory')
        seen.add(offset)
        need(0 <= offset and offset + 16 <= size, 'truncated resource directory')
        named, ids = unpack('<HH', base + offset + 12)
        need(named == 0 and ids <= 256 and offset + 16 + ids * 8 <= size, 'unsupported named or excessive resource entries')
        keys = set()
        for i in range(ids):
            key, child = unpack('<II', base + offset + 16 + i * 8)
            need(key < 0x80000000 and key not in keys, 'duplicate/named resource ID')
            keys.add(key)
            if len(path) < 2:
                need(child & 0x80000000, 'resource directory depth')
                walk(child & 0x7fffffff, path + (key,))
            else:
                need(not child & 0x80000000 and child + 16 <= size, 'invalid resource leaf')
                address, length, _codepage, reserved = unpack('<IIII', base + child)
                need(reserved == 0 and length <= 16 << 20, 'invalid resource data')
                total += length
                need(total <= 16 << 20, 'aggregate resource bytes exceed16MiB')
                start = mapped(address, length)
                result[path + (key,)] = data[start:start + length]
    walk(0, ())
    return result


def version_info(raw):
    """Parse exactly one standard Unicode VERSIONINFO tree, with bounded lengths."""
    def need(ok, message):
        if not ok:
            raise ValueError('VERSIONINFO: ' + message)
    need(0 < len(raw) <= 65535, 'invalid size')
    def block(start, limit, depth=0):
        need(depth <= 4 and start + 6 <= limit, 'truncated/deep block')
        length, value_length, kind = struct.unpack_from('<HHH', raw, start)
        end = start + length
        need(length >= 8 and end <= limit and kind in (0, 1), 'invalid block length/type')
        cursor = start + 6
        while cursor + 2 <= end and raw[cursor:cursor + 2] != b'\0\0':
            cursor += 2
        need(cursor + 2 <= end, 'unterminated key')
        key = raw[start + 6:cursor].decode('utf-16le')
        value_start = (cursor + 2 + 3) & ~3
        value_end = value_start + value_length * (2 if kind == 1 else 1)
        need(value_end <= end, 'value exceeds block')
        value = raw[value_start:value_end]
        children = {}
        cursor = (value_end + 3) & ~3
        while cursor < end:
            if end - cursor <= 3 and not any(raw[cursor:end]):
                break
            child, following = block(cursor, end, depth + 1)
            need(child['key'] not in children, 'duplicate child key')
            children[child['key']] = child
            cursor = (following + 3) & ~3
        return {'key': key, 'kind': kind, 'value': value, 'children': children}, end
    try:
        root, end = block(0, len(raw))
        need(end == len(raw) or (len(raw) - end <= 3 and not any(raw[end:])), 'trailing bytes')
        need(root['key'] == 'VS_VERSION_INFO' and root['kind'] == 0 and len(root['value']) == 52, 'invalid fixed header')
        fixed = struct.unpack('<13I', root['value'])
        need(fixed[0] == 0xfeef04bd and fixed[1] == 0x10000, 'invalid fixed signature/version')
        need(set(root['children']) == {'StringFileInfo', 'VarFileInfo'}, 'invalid info blocks')
        string_info, var_info = root['children']['StringFileInfo'], root['children']['VarFileInfo']
        need(string_info['kind'] == 1 and not string_info['value'] and var_info['kind'] == 1 and not var_info['value'], 'invalid container type/value')
        need(set(string_info['children']) == {'040904b0'} and set(var_info['children']) == {'Translation'}, 'unsupported language tables')
        table = string_info['children']['040904b0']
        need(table['kind'] == 1 and not table['value'], 'invalid string table')
        strings = {}
        for key, leaf in table['children'].items():
            need(leaf['kind'] == 1 and not leaf['children'] and leaf['value'].endswith(b'\0\0'), 'invalid string leaf')
            text = leaf['value'][:-2].decode('utf-16le')
            need('\0' not in text, 'embedded NUL string')
            strings[key] = text
        translation = var_info['children']['Translation']
        need(translation['kind'] == 0 and not translation['children'] and translation['value'] == struct.pack('<HH', 0x409, 1200), 'invalid translation')
        return fixed, strings
    except (UnicodeError, struct.error) as error:
        raise ValueError('VERSIONINFO: malformed encoded data') from error


def verify(data, version, build, role, arch):
    strings = expected_strings(version, build, role, arch)
    resources = pe_resources(data)
    pe = struct.unpack_from('<I', data, 60)[0]
    if struct.unpack_from('<H', data, pe + 4)[0] != ARCHES[arch][1]:
        raise ValueError('VERSIONINFO image architecture differs from requested target')
    versions = {key: value for key, value in resources.items() if key[0] == 16}
    if set(versions) != {(16, 1, 0x409)}:
        raise ValueError('expected exactly one RT_VERSION resource1 in language0409')
    fixed, actual = version_info(versions[(16, 1, 0x409)])
    a, b, c, d = map(int, version.split('.') + [build])
    pair = (a << 16 | b, c << 16 | d)
    if fixed[2:6] != pair + pair or fixed[6:] != (0x3f, 0, 0x40004, 1, 0, 0, 0):
        raise ValueError('VERSIONINFO numeric version/flags/OS/type differ from requested engine build')
    if actual != strings:
        raise ValueError('VERSIONINFO strings/role differ from requested engine build: ' + repr(actual))
    return {'fileVersion': list((a, b, c, d)), 'strings': actual}
