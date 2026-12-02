"""macOS GUI session: python3 tests/native_transport_ui_macos.py

Builds current native sources in a temporary directory, connects a rejecting peer,
and checks the actual editor/player error window persists and blocks editing.
"""
from pathlib import Path
import json
import subprocess
import tempfile
import time
import sys
from native_transport_macos import FEATURES, LIMITS, SESSION

ROOT=Path(__file__).resolve().parents[1]
SOURCE=ROOT/'native/desktop/macos'
with tempfile.TemporaryDirectory(prefix='vibereal-transport-ui-') as directory:
    directory=Path(directory)
    sdk=Path(subprocess.check_output(['xcrun','--sdk','macosx','--show-sdk-path'],text=True).strip())
    objects=[]
    for source in sorted([*SOURCE.glob('*.m'),*SOURCE.glob('*.mm')]):
        if source.name=='main.m':continue
        obj=directory/(source.name+'.o');cmd=['xcrun','clang','-isysroot',str(sdk),'-fobjc-arc','-O1','-mmacosx-version-min=12.0','-Wno-deprecated-declarations']
        if source.suffix=='.mm':cmd+=['-std=c++17','-isystem',str(sdk/'usr/include/c++/v1')]
        subprocess.run([*cmd,'-c',str(source),'-o',str(obj)],check=True);objects.append(str(obj))
    obj=directory/'test.o';subprocess.run(['xcrun','clang','-fobjc-arc','-c',str(ROOT/'tests/native_transport_ui_macos.m'),'-o',str(obj)],check=True);objects.append(str(obj))
    binary=directory/'transport-ui'
    subprocess.run(['xcrun','clang++',*objects,'-framework','AppKit','-framework','QuartzCore','-framework','MetalKit','-framework','Metal','-framework','OpenGL','-Xlinker','-sectcreate','-Xlinker','__TEXT','-Xlinker','__vractors','-Xlinker',str(ROOT/'native/desktop/assets/actor-previews.bmp'),'-o',str(binary)],check=True)
    for role in ('editor','player'):
      for mode in ('error','quit','close','drain','blocked'):
        p=subprocess.Popen([str(binary),role,mode],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE)
        try:
            line=p.stdout.readline()
            assert line, p.stderr.read().decode()
            hello=json.loads(line);assert hello['type']=='hello' and hello['role']==role
            if mode=='error':
                message='검사: 통신 버전이 다릅니다. '+('자세한 원인과 복구 안내입니다. '*60)
                p.stdin.write(json.dumps(dict(type='connectionError',message=message),ensure_ascii=False).encode()+b'\n');p.stdin.flush()
                output=p.communicate(timeout=14)[1].decode()
                expected='PASS native connection failure UI:'
            else:
                p.stdin.write(json.dumps(dict(type='welcome',protocol='vibereal.desktop',version=1,role=role,session=SESSION,features=FEATURES,limits=LIMITS)).encode()+b'\n');p.stdin.flush()
                assert json.loads(p.stdout.readline())['type']=='ready'
                if mode in ('drain','blocked'):
                    time.sleep(1)
                    assert p.poll() is None, 'application exited before the pending request was written'
                if mode=='blocked':
                    p.wait(timeout=7)
                    output=p.stderr.read().decode()
                else:
                    if mode=='drain':assert json.loads(p.stdout.readline())['type']=='testLarge'
                    assert json.loads(p.stdout.readline())['type']=='quit', 'normal application exit lost quit'
                    time.sleep(.2)
                    assert p.poll() is None, 'application exited before host EOF'
                    late=dict(type='notice',message='x'*2000000,ipc=dict(session=SESSION,seq=1))
                    p.stdin.write(json.dumps(late).encode()+b'\n');p.stdin.flush()
                    output=p.communicate(timeout=7)[1].decode()
                expected='PASS native normal termination:'
            artifacts=ROOT/'build/qa-transport-macos';artifacts.mkdir(parents=True,exist_ok=True)
            (artifacts/f'ui-{role}-{mode}.log').write_text(output)
            print(role,mode,'\n'.join(line for line in output.splitlines() if line.startswith('PASS ')))
            assert p.returncode==0 and expected in output,(p.returncode,output)
        finally:
            if p.poll() is None:p.kill();p.wait()
            for stream in (p.stdin,p.stdout,p.stderr):stream.close()
    if len(sys.argv)>1:
      for mode in ('hostState','hostFrame'):
        with (ROOT/f'build/qa-transport-macos/ui-editor-{mode}.log').open('w') as log:
            host=subprocess.Popen([str(Path(sys.argv[1]).resolve()),'--desktop-pipe','--data-dir',str(directory/mode)],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=log)
            ui=subprocess.Popen([str(binary),'editor',mode],stdin=host.stdout,stdout=host.stdin,stderr=log)
            host.stdout.close();host.stdin.close()
            try:
                u=ui.wait(timeout=14);h=host.wait(timeout=7)
            finally:
                for p in (ui,host):
                    if p.poll() is None:p.kill();p.wait()
        report=(ROOT/f'build/qa-transport-macos/ui-editor-{mode}.log').read_text()
        assert u==h==0 and 'PASS native normal termination:' in report,(u,h,report)
        print('PASS actual host concurrent shutdown',mode,'UI/host exit 0')
