"""CPU/static VERSIONINFO fixtures; no compiler or product is executed here."""
import contextlib
import io
import os
from pathlib import Path
import struct
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

TOOLS = Path(__file__).resolve().parents[1] / 'tools'
sys.path.insert(0, str(TOOLS))
import windows_resources as wr
import release
import build_game_templates
import build_windows_desktop
import native
import verify_release


def block(key, kind, value=b'', children=()):
    def align(b):return b + b'\0' * (-len(b) % 4)
    header = struct.pack('<HHH', 0, len(value) // 2 if kind else len(value), kind) + (key+'\0').encode('utf-16le')
    data = align(header) + value
    for child in children:
        data = align(data) + child
    return struct.pack('<H', len(data)) + data[2:]


def version_fixture(strings=None, version=(1, 17, 0, 18), language='040904b0', translation=(0x409,1200)):
    strings = strings if strings is not None else {'FileDescription':'Vibereal Game Player', 'FileVersion':'1.17.0.18',
        'InternalName':'Game', 'OriginalFilename':'Game.exe', 'ProductName':'Vibereal Studio', 'ProductVersion':'1.17.0'}
    a,b,c,d=version
    fixed=struct.pack('<13I',0xfeef04bd,0x10000,(a<<16)|b,(c<<16)|d,(a<<16)|b,(c<<16)|d,0x3f,0,0x40004,1,0,0,0)
    leaves=[block(k,1,(v+'\0').encode('utf-16le')) for k,v in strings.items()]
    return block('VS_VERSION_INFO',0,fixed,[block('StringFileInfo',1,children=[block(language,1,children=leaves)]),
        block('VarFileInfo',1,children=[block('Translation',0,struct.pack('<HH',*translation))])])


def pe_fixture(raw=None, machine=0x8664, language=0x409, resource_type=16):
    raw=version_fixture() if raw is None else raw
    image=bytearray(0x200)
    image[:2]=b'MZ';struct.pack_into('<I',image,60,0x80);image[0x80:0x84]=b'PE\0\0'
    struct.pack_into('<HHIIIHH',image,0x84,machine,1,0,0,0,240,0x22)
    struct.pack_into('<H',image,0x98,0x20b);struct.pack_into('<I',image,0x98+108,16)
    # Three one-entry directories, one data entry, then actual version bytes.
    resource=bytearray(88)
    for offset,key,child in [(0,resource_type,0x80000018),(24,1,0x80000030),(48,language,72)]:
        struct.pack_into('<HHII',resource,offset+12,0,1,key,child)
    struct.pack_into('<IIII',resource,72,0x1000+88,len(raw),0,0)
    resource+=raw
    struct.pack_into('<II',image,0x98+128,0x1000,len(resource))
    section=0x98+240;image[section:section+8]=b'.rsrc\0\0\0'
    struct.pack_into('<IIII',image,section+8,len(resource),0x1000,len(resource),0x200)
    return bytes(image+resource)


class WindowsResources(unittest.TestCase):
    def test_word_identity_boundaries_and_no_coercion(self):
        self.assertEqual(wr.identity('0.65535.1','65535'),('0.65535.1','65535'))
        for v,b in [('65536.0.0','1'),('1.65536.0','1'),('1.0.65536','1'),('1.0.0','65536'),
                    ('1.0.0','0'),('01.0.0','1'),('1.0.0','01'),('1.0','1'),('1.0.0.1','1'),
                    ('-1.0.0','1'),('1.0.0','1\n'),('1.0.0',True),(True,'1'),('1.0.0','1;echo')]:
            with self.subTest(v=v,b=b),self.assertRaises(ValueError):wr.identity(v,b)

    def test_role_and_numeric_string_fixture(self):
        for arch,machine in [('amd64',0x8664),('arm64',0xaa64)]:
            for role in wr.ROLES:
                strings=wr.expected_strings('1.17.0','18',role,arch)
                got=wr.verify(pe_fixture(version_fixture(strings),machine), '1.17.0','18',role,arch)
                self.assertEqual(got['fileVersion'],[1,17,0,18])
                self.assertEqual(got['strings']['ProductVersion'],'1.17.0')
        self.assertEqual(wr.verify(pe_fixture(),'1.17.0','18','player','amd64')['strings']['FileDescription'],'Vibereal Game Player')

    def test_stale_missing_wrong_role_and_numeric_string_disagreement(self):
        for data in [pe_fixture(version_fixture(version=(1,16,0,17))), pe_fixture(resource_type=10),
                     pe_fixture(version_fixture(dict(wr.expected_strings('1.16.0','17','player','amd64')))),
                     pe_fixture(version_fixture(wr.expected_strings('1.17.0','18','editor','amd64'))),
                     pe_fixture(language=0),pe_fixture(version_fixture(language='041204b0')),
                     pe_fixture(version_fixture(translation=(0x412,1200)))]:
            with self.subTest(size=len(data)),self.assertRaises(ValueError):wr.verify(data,'1.17.0','18','player','amd64')
        with self.assertRaisesRegex(ValueError,'architecture'):
            wr.verify(pe_fixture(),'1.17.0','18','player','arm64')

    def test_historical_absence_is_explicit_and_present_metadata_stays_strict(self):
        missing=pe_fixture(resource_type=10)
        with self.assertRaises(ValueError):verify_release.verify_windows_version(missing,'1.17.0','18','player','amd64')
        self.assertFalse(verify_release.verify_windows_version(missing,'1.17.0','18','player','amd64',historical_v2=True))
        self.assertTrue(verify_release.verify_windows_version(pe_fixture(),'1.17.0','18','player','amd64',historical_v2=True))
        for role,version,build in [('helper','1.17.0','18'),('player','1.16.0','17')]:
            with self.subTest(role=role),self.assertRaises(ValueError):
                verify_release.verify_windows_version(pe_fixture(),version,build,role,'amd64',historical_v2=True)

    def test_fixed_metadata_and_duplicate_strings_rejected(self):
        raw=bytearray(version_fixture());fixed=raw.index(struct.pack('<I',0xfeef04bd))
        for index in (0,1,6,7,8,9,10,11,12):
            bad=bytearray(raw);struct.pack_into('<I',bad,fixed+index*4,0x12345678)
            with self.subTest(index=index),self.assertRaises(ValueError):wr.verify(pe_fixture(bytes(bad)),'1.17.0','18','player','amd64')
        raw=version_fixture({'X':'a','Y':'b'}).replace('Y\0'.encode('utf-16le'),'X\0'.encode('utf-16le'))
        with self.assertRaisesRegex(ValueError,'duplicate'):wr.version_info(raw)

    def test_truncation_cycles_and_invalid_rva_do_not_scan_bytes(self):
        valid=pe_fixture()
        for end in (0,60,0x84,0x100,0x200,0x240,len(valid)-1):
            with self.subTest(end=end),self.assertRaises(ValueError):wr.verify(valid[:end],'1.17.0','18','player','amd64')
        for offset,value in [(0x200+20,0x80000000),(0x200+72,0x7fffffff),(0x200+76,0xffffffff),
                             (0x200+64,0x80000001),(0x200+68,0x80000000)]:
            bad=bytearray(valid);struct.pack_into('<I',bad,offset,value)
            with self.subTest(offset=offset),self.assertRaises(ValueError):wr.verify(bytes(bad),'1.17.0','18','player','amd64')
        missing=bytearray(valid);struct.pack_into('<II',missing,0x98+128,0,0)
        with self.assertRaisesRegex(ValueError,'RT_VERSION'):wr.verify(bytes(missing),'1.17.0','18','player','amd64')
        with self.assertRaises(ValueError):wr.version_info(version_fixture()+b'bad trailing bytes')

    def test_generation_is_explicit_atomic_and_preserves_extra_resources(self):
        with tempfile.TemporaryDirectory() as folder:
            root=Path(folder);source=root/'studio.rc';source.write_text('1 ICON "icon.ico"\n11 RCDATA "font.ttf"\n10 BITMAP "actors.bmp"\n')
            output=root/'existing.o';output.write_bytes(b'old-resource')
            def compile_fixture(argv,**kwargs):
                self.assertEqual(kwargs['cwd'],root)
                text=Path(argv[argv.index('-i')+1]).read_text()
                self.assertTrue(text.startswith(source.read_text()))
                self.assertIn('FILEVERSION 1,17,0,18',text)
                self.assertIn('VALUE "FileDescription", "Vibereal Native UI"',text)
                Path(argv[argv.index('-o')+1]).write_bytes(struct.pack('<H',0x8664)+b'\0'*18)
            with patch.object(wr,'windres',return_value='fake-windres'),patch.object(wr.subprocess,'run',side_effect=compile_fixture):
                wr.compile_resource(root,'amd64','helper','1.17.0','18',output,source)
            before=output.read_bytes()
            with patch.object(wr,'windres',return_value='fake'),patch.object(wr.subprocess,'run',side_effect=subprocess.CalledProcessError(1,['fake'])):
                with self.assertRaises(subprocess.CalledProcessError):wr.compile_resource(root,'amd64','helper','1.17.0','18',output,source)
            self.assertEqual(output.read_bytes(),before)
            self.assertEqual(sorted(p.name for p in root.iterdir()),['existing.o','studio.rc'])

    def test_invalid_metadata_precedes_writes_and_processes(self):
        with patch.object(wr,'windres',side_effect=AssertionError('compiler lookup')):
            with self.assertRaises(ValueError):wr.compile_resource(Path('/unused'),'amd64','helper','1.0.0','65536',Path('/unused/out'))
        for main in (release.main,native.main,build_game_templates.main,build_windows_desktop.main):
            with patch.object(subprocess,'run',side_effect=AssertionError('command')),patch.object(Path,'mkdir',side_effect=AssertionError('write')):
                with contextlib.redirect_stderr(io.StringIO()),self.assertRaises(SystemExit):main(['--version','65536.0.0','--build','1'])

    def test_go_builds_select_the_right_role_before_link(self):
        for module,role in [(release,'editor'),(build_game_templates,'player')]:
            calls=[]
            with patch.object(module.windows_resources,'go_resource',side_effect=lambda *a:calls.append(('resource',a))),patch.object(module,'run',side_effect=lambda *a,**k:calls.append(('build',a))):
                module.build('windows','arm64',Path('/unused.exe'),'1.17.0','18')
            self.assertEqual([c[0]for c in calls],['resource','build'])
            self.assertEqual(calls[0][1][1:],('arm64',role,'1.17.0','18'))
            self.assertEqual('-tags' in calls[1][1], role=='player')


if __name__=='__main__':
    unittest.main(verbosity=2)
