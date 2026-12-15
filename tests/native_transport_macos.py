"""macOS: python3 tests/native_transport_macos.py

Compiles the product bridge to a temporary fixture. Real OS pipes, native main-loop
callbacks/timers, fixed production deadlines. Does not replace native/bin/release.
"""
from pathlib import Path
import base64
import concurrent.futures
import json
import queue
import subprocess
import struct
import tempfile
import threading
import time

ROOT = Path(__file__).resolve().parents[1]
FEATURES = ['scene.v12','mesh.v2','mesh.indexed.v1','mesh.pbr.textureMaps.v1','mesh.pbr.alphaMode.v1','behavior.v7','input.edges.v1','heartbeat.v1','prefabs.v1','runtime.registry.v1','mesh.catalog.v1','runtime.pbr.v1','runtime.pbr.baseColorTexture.v1','runtime.pbr.normalMap.v1','runtime.pbr.metalRoughnessMap.v1','game.ui.runtime.v1','runtime.debugger.v1']
LIMITS = dict(requestBytes=25165824,messageBytes=67108864,pendingMessages=64,pendingBytes=100663296,
              sendPendingBytes=33554432,heartbeatMs=2000,timeoutMs=10000,handshakeMs=5000,writeTimeoutMs=5000)
SESSION = '0123456789ABCDEFGHIJKLMNOP'

class Peer:
    def __init__(self,binary,role='editor',stop_after_ready=False):
        self.p=subprocess.Popen([str(binary),role],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE)
        self.stop_after_ready=stop_after_ready
        self.role=role; self.seq=0; self.sent=[]; self.q=queue.Queue();self.events=[]
        self.reader=threading.Thread(target=self.read,daemon=True);self.reader.start()
        self.logs=threading.Thread(target=self.log,daemon=True);self.logs.start()
    def read(self):
        for line in self.p.stdout:
            p=json.loads(line);self.q.put(p)
            if self.stop_after_ready and p.get('type')=='ready':return
        self.q.put(None)
    def log(self):
        for line in self.p.stderr:
            try:self.events.append(json.loads(line))
            except ValueError:self.events.append({'stderr':line.decode(errors='replace')})
    def raw(self,data):
        self.p.stdin.write(data);self.p.stdin.flush()
    def send(self,p):
        self.seq+=1;p={**p,'ipc':{'session':SESSION,'seq':self.seq}}
        self.raw(json.dumps(p,separators=(',',':')).encode()+b'\n')
    def next(self,timeout=3):
        p=self.q.get(timeout=timeout)
        assert p is not None,self.events
        self.sent.append(p);return p
    def hello(self):
        p=self.next();assert p==dict(type='hello',protocol='vibereal.desktop',minVersion=1,maxVersion=1,role=self.role,features=FEATURES),p
        assert self.q.empty(), 'ready escaped before welcome'
        return dict(type='welcome',protocol='vibereal.desktop',version=1,role=self.role,session=SESSION,features=FEATURES,limits=LIMITS.copy())
    def welcome(self,p=None):
        self.raw(json.dumps(p or self.hello()).encode()+b'\n')
        ready=self.next();assert ready['type']=='ready' and ready['ipc']==dict(session=SESSION,seq=1),ready
    def finish(self,error=True,min_ticks=0):
        self.p.wait(timeout=14);self.logs.join(2);assert self.p.returncode==0,self.events
        closed=[e for e in self.events if e.get('type')=='closed'];assert len(closed)==1,self.events
        assert closed[0]['errors']==int(error),self.events
        assert closed[0]['ticks']>=min_ticks,closed
        seqs=[p['ipc']['seq'] for p in self.sent if 'ipc' in p]
        assert seqs==sorted(set(seqs)),seqs
        return self.events
    def cleanup(self):
        if self.p.poll() is None:self.p.kill();self.p.wait()
        for stream in (self.p.stdin,self.p.stdout,self.p.stderr):stream.close()


def check(binary,name):
    peer=Peer(binary,'player' if name=='player' else 'editor',name in ('writeTimeout','queueOverflow'))
    try:
        if name.startswith('welcome:'):
            p=peer.hello();what=name.split(':')[1]
            if what=='version':p['version']=2
            elif what=='boolean':p['version']=True
            elif what=='floatVersion':p['version']=1.0
            elif what=='floatLimit':p['limits']['heartbeatMs']=2000.0
            elif what=='role':p['role']='other'
            elif what=='missingFeature':p['features']=FEATURES[:-1]
            elif what=='duplicateFeature':p['features']=FEATURES+[FEATURES[0]]
            elif what=='unicodeFeature':p['features']=FEATURES+['한글']
            elif what=='emptyFeature':p['features']=FEATURES+['']
            elif what=='limit':p['limits']['pendingBytes']-=1
            elif what=='case':p['Limits']=p.pop('limits')
            elif what=='null':p['limits']=None
            elif what=='session':p['session']='x'*25+'!'
            peer.raw(json.dumps(p).encode()+b'\n');peer.finish();return
        if name=='handshakeTimeout':peer.hello();peer.finish(min_ticks=350);return
        if name=='emptyError':peer.hello();peer.raw(b'{"type":"connectionError","message":""}\n');peer.finish();return
        if name=='bareError':peer.hello();peer.raw(b'{"type":"connectionError","message":"incompatible"}\n');peer.finish();return
        if name=='duplicateKey':
            peer.hello();peer.raw(b'{"type":"welcome","t\\u0079pe":"welcome"}\n');peer.finish();return
        peer.welcome()
        if name in ('normal','player'):
            peer.send({'type':'mesh','parts':[{'id':'actor','vertices':'A'*96}]})
            peer.send({'type':'notice','action':'edges'})
            inputs=[peer.next() for _ in range(20)]
            assert [p['keys'] for p in inputs]==[['KeyE'] if i%2==0 else [] for i in range(20)]
            assert [p['jump'] for p in inputs]==[i//2 for i in range(20)]
            ping=peer.next(4);assert ping['type']=='ping' and ping['nonce']==1,ping
            peer.send({'type':'pong','nonce':ping['nonce']})
            peer.send({'type':'notice','action':'quit'})
            assert peer.next()['type']=='quit'
            peer.p.stdin.close();events=peer.finish(error=False,min_ticks=100)
            assert any(e.get('type')=='mesh' and e['parts']==1 for e in events)
        elif name=='runtimeUI':
            peer.send({'type':'notice','action':'runtimeUI'})
            packets=[peer.next() for _ in range(3)]
            assert [p['type'] for p in packets]==['runtimePrepared','runtimeUIViewport','runtimeUICommand'],packets
            assert packets[0]['uiViewport']==dict(width=200,height=100,revision=1)
            assert packets[1]['viewportRevision']==2 and packets[1]['width']==400
            assert packets[2]['command']==dict(seq=1,visitEpoch='ui_visit',resourceRevision=3,frame=9,viewportRevision=2,kind='activate',screenId='hud',nodeId='button',x=12.5,y=20)
            ack=dict(type='runtimeUIAck',visitEpoch='ui_visit',resourceRevision=3,ack=dict(seq=1,visitEpoch='ui_visit',status='applied',phase='playing'))
            peer.send({'type':'notice','action':'sleep'})
            peer.send({'type':'frame','frame':{'index':1}})
            peer.send(ack)
            peer.send({'type':'frame','frame':{'index':2}})
            peer.send({'type':'frame','frame':{'index':3}})
            time.sleep(1);peer.send({'type':'notice','action':'quit'});assert peer.next()['type']=='quit';peer.p.stdin.close()
            events=peer.finish(error=False)
            ordered=[e for e in events if e.get('type') in ('frame','runtimeUIAck')]
            assert ordered==[dict(type='frame',frame=dict(index=1)),ack,dict(type='frame',frame=dict(index=3))],ordered
        elif name=='gameUIResponses':
            packets=[
                {'type':'gameUIPreview','uiRequestId':'ui-preview-1','projectRevision':'revision-1',
                 'draftRevision':'draft-1','screenId':'title','viewport':{'width':1280,'height':720},
                 'nodes':[{'id':'label','text':'게임 시작\u0000끝','visible':True}]},
                {'type':'gameUIImage','uiRequestId':'ui-image-1','projectRevision':'revision-1',
                 'imageId':'logo','name':'공유 이미지','png':'iVBORw0KGgo=',
                 'width':1,'height':1,'sha256':'0'*64},
            ]
            for packet in packets:peer.send(packet)
            peer.send({'type':'notice','action':'quit'})
            assert peer.next()['type']=='quit'
            peer.p.stdin.close();events=peer.finish(error=False)
            delivered=[e for e in events if e.get('type') in ('gameUIPreview','gameUIImage')]
            assert delivered==packets,(delivered,packets)
        elif name=='wrongSession':peer.raw(b'{"type":"notice","ipc":{"session":"bad","seq":1}}\n');peer.finish()
        elif name=='duplicateSeq':
            peer.send({'type':'notice'});peer.seq=0;peer.send({'type':'notice'});peer.finish()
        elif name=='fractionSeq':peer.raw(json.dumps(dict(type='notice',ipc=dict(session=SESSION,seq=1.5))).encode()+b'\n');peer.finish()
        elif name=='floatSeq':peer.raw(json.dumps(dict(type='notice',ipc=dict(session=SESSION,seq=1.0))).encode()+b'\n');peer.finish()
        elif name=='alias':peer.send({'type':'notice','Type':'notice'});peer.finish()
        elif name=='floatPong':
            ping=peer.next(4);peer.send({'type':'pong','nonce':float(ping['nonce'])});peer.finish()
        elif name=='booleanSeq':peer.raw(json.dumps(dict(type='notice',ipc=dict(session=SESSION,seq=True))).encode()+b'\n');peer.finish()
        elif name=='missingIPC':peer.raw(b'{"type":"notice"}\n');peer.finish()
        elif name=='wrongPong':peer.send({'type':'pong','nonce':10});peer.finish()
        elif name=='trailing':peer.raw(b'{"type":"notice"}{}\n');peer.finish()
        elif name=='invalidUTF8':peer.raw(b'{"type":"\xff"}\n');peer.finish()
        elif name=='partialEOF':peer.raw(b'{"type":');peer.p.stdin.close();peer.finish()
        elif name=='partialTimeout':peer.raw(b'{"type":');peer.finish(min_ticks=350)
        elif name=='heartbeatTimeout':peer.finish(min_ticks=700)
        elif name=='boundary':
            peer.send({'type':'notice','action':'boundary'});packet=peer.next();assert packet['type']=='testLarge'
            assert len(json.dumps(packet,separators=(',',':')).encode())==25165824
            peer.send({'type':'notice','action':'quit'});assert peer.next()['type']=='quit';peer.p.stdin.close();peer.finish(error=False)
        elif name=='unknownType':peer.send({'type':'futureUnknown'});peer.finish()
        elif name=='oversized':peer.send({'type':'notice','action':'oversized'});peer.finish()
        elif name=='queueOverflow':
            peer.send({'type':'notice','action':'overflow'});events=peer.finish()
            assert '대기 한도' in next(e['message'] for e in events if e.get('type')=='connectionError'),events
        elif name=='writeTimeout':
            peer.send({'type':'notice','action':'large'});events=peer.finish(min_ticks=350)
            assert '5초 동안 막혔' in next(e['message'] for e in events if e.get('type')=='connectionError'),events
        elif name=='wireOversize':
            try:peer.raw(b' '*(67108864+1))
            except BrokenPipeError:pass
            events=peer.finish();assert '크기 한도' in next(e['message'] for e in events if e.get('type')=='connectionError'),events
        elif name=='decodedMeshOverflow':
            try:peer.send({'type':'mesh','parts':[{'id':'large','vertices':'AAAA'*(60*1024*1024//4)}]})
            except BrokenPipeError:pass
            events=peer.finish();assert '메모리 한도' in next(e['message'] for e in events if e.get('type')=='connectionError'),events
        elif name=='invalidMesh':peer.send({'type':'mesh','parts':[{'id':'bad','vertices':'%%%='}]});peer.finish()
        elif name.startswith('runtime:'):
            # Product bridge decoding/queue checks only: no GPU or semantic stage is faked.
            triangle=struct.pack('<18f',-1,0,0,1,0,0,1,0,0,0,1,0,0,1,0,0,0,1)
            packet={'type':'runtimePrepare','visitEpoch':'visit_1','resourceRevision':1,
                    'registryConfig':{'session':'session','levelId':'level','catalog':[],'actors':[]},
                    'theme':'grove','environmentMeshKey':'env','prototypeMeshes':[],
                    'parts':[{'id':'env','vertices':base64.b64encode(triangle).decode(),
                              'indices':base64.b64encode(struct.pack('<3I',0,1,2)).decode()}]}
            what=name.split(':')[1]
            if what.startswith('pbr'):
                pbr_vertices=struct.pack('<27f',0,0,0,.7,.4,.2,0,1,0, 1,0,0,.7,.4,.2,0,1,0, 0,0,1,.7,.4,.2,0,1,0)
                packet['parts']=[{'id':'env','vertices':base64.b64encode(pbr_vertices).decode(),
                                  'pbr':{'roughness':.18,'metalness':.72}}]
            if what=='pbrBadRange':packet['parts'][0]['pbr']['roughness']=1.01
            elif what=='pbrBadShape':packet['parts'][0]['pbr']['extra']=True
            elif what=='pbrBadStride':packet['parts'][0]['vertices']=base64.b64encode(triangle).decode()
            if what=='tooManyParts':packet['parts']*=4354
            elif what=='unknownPartKey':packet['parts'][0]['extra']=True
            elif what=='invalidBase64':packet['parts'][0]['vertices']='%%%='
            elif what=='nonfinite':packet['parts'][0]['vertices']=base64.b64encode(struct.pack('<f',float('nan'))+triangle[4:]).decode()
            elif what=='badIndex':packet['parts'][0]['indices']=base64.b64encode(struct.pack('<3I',0,1,3)).decode()
            elif what=='boundary':packet['parts'][0]['vertices']=base64.b64encode(triangle*200000).decode();packet['parts'][0].pop('indices')
            elif what=='overBudget':packet['parts'][0]['vertices']=base64.b64encode(triangle*200001).decode();packet['parts'][0].pop('indices')
            elif what=='barrier':
                peer.send({'type':'notice','action':'sleep'});time.sleep(.1)
                peer.send({'type':'frame','frame':{'index':1}})
            peer.send(packet)
            if what in ('valid','pbrValid','boundary','barrier'):
                if what=='barrier':
                    peer.send({'type':'frame','frame':{'index':2}})
                    peer.send({'type':'frame','frame':{'index':3}})
                time.sleep(1 if what=='barrier' else .1)
                peer.send({'type':'notice','action':'quit'});assert peer.next()['type']=='quit';peer.p.stdin.close()
                events=peer.finish(error=False)
                prepares=[p for p in events if p.get('type')=='runtimePrepare']
                assert len(prepares)==1 and prepares[0]['parts']==1,events
                expected_bytes=14400000 if what=='boundary' else 108 if what=='pbrValid' else 72
                assert prepares[0]['bytes']==expected_bytes,prepares
                assert prepares[0]['indices']==(12 if what=='valid' else 0),prepares
                if what=='barrier':
                    ordered=[p for p in events if p.get('type') in ('frame','runtimePrepare')]
                    assert [p['type'] for p in ordered]==['frame','runtimePrepare','frame'],ordered
                    assert ordered[0]['frame']['index']==1 and ordered[-1]['frame']['index']==3,ordered
            else:
                events=peer.finish()
                assert not any(p.get('type')=='runtimePrepare' for p in events),events
        elif name=='receiveOverflow':
            peer.send({'type':'notice','action':'sleep'});time.sleep(.1)
            for _ in range(70):
                try:peer.send({'type':'notice'})
                except BrokenPipeError:break
            peer.finish()
        elif name=='frameCoalescing':
            peer.send({'type':'notice','action':'sleep'});time.sleep(.1)
            for i in range(100):peer.send({'type':'frame','frame':{'index':i}})
            time.sleep(1);peer.send({'type':'notice','action':'quit'});assert peer.next()['type']=='quit';peer.p.stdin.close()
            events=peer.finish(error=False);frames=[p for p in events if p.get('type')=='frame'];assert frames[-1]['frame']['index']==99 and len(frames)<100,frames
        else:raise AssertionError(name)
        print('PASS',name)
    finally:peer.cleanup()


def main():
    with tempfile.TemporaryDirectory(prefix='vibereal-transport-mac-') as directory:
        binary=Path(directory)/'transport-test'
        subprocess.run(['xcrun','clang','-fobjc-arc','-O1','-mmacosx-version-min=12.0',str(ROOT/'tests/native_transport_macos.m'),str(ROOT/'native/desktop/macos/HostBridge.m'),str(ROOT/'native/desktop/macos/HostBridgeJSON.m'),'-framework','Foundation','-o',str(binary)],check=True)
        names=['normal','player','gameUIResponses','runtimeUI','bareError','emptyError','unknownType','boundary','duplicateKey','handshakeTimeout','wrongSession','duplicateSeq','fractionSeq','floatSeq','floatPong','alias','booleanSeq','missingIPC','wrongPong','trailing','invalidUTF8','partialEOF','partialTimeout','heartbeatTimeout','oversized','writeTimeout','queueOverflow','invalidMesh','receiveOverflow','frameCoalescing']
        names+=['welcome:'+x for x in ['version','boolean','floatVersion','floatLimit','role','missingFeature','duplicateFeature','unicodeFeature','emptyFeature','limit','case','null','session']]
        names+=['runtime:'+x for x in ['valid','pbrValid','pbrBadRange','pbrBadShape','pbrBadStride','tooManyParts','unknownPartKey','invalidBase64','nonfinite','badIndex','barrier']]
        with concurrent.futures.ThreadPoolExecutor(max_workers=5) as pool:
            list(pool.map(lambda name:check(binary,name),names))
        for name in ('wireOversize','decodedMeshOverflow','runtime:boundary','runtime:overBudget'):check(binary,name)
        print(f'PASS {len(names)+4} native transport cases')
if __name__=='__main__':main()
