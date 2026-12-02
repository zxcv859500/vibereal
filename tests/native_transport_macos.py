"""macOS: python3 tests/native_transport_macos.py

Compiles the product bridge to a temporary fixture. Real OS pipes, native main-loop
callbacks/timers, fixed production deadlines. Does not replace native/bin/release.
"""
from pathlib import Path
import concurrent.futures
import json
import queue
import subprocess
import tempfile
import threading
import time

ROOT = Path(__file__).resolve().parents[1]
FEATURES = ['scene.v10','mesh.v2','behavior.v6','input.edges.v1','heartbeat.v1','prefabs.v1']
LIMITS = dict(requestBytes=3145728,messageBytes=67108864,pendingMessages=64,pendingBytes=100663296,
              sendPendingBytes=16777216,heartbeatMs=2000,timeoutMs=10000,handshakeMs=5000,writeTimeoutMs=5000)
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
            assert len(json.dumps(packet,separators=(',',':')).encode())==3145728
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
        names=['normal','player','bareError','emptyError','unknownType','boundary','duplicateKey','handshakeTimeout','wrongSession','duplicateSeq','fractionSeq','floatSeq','floatPong','alias','booleanSeq','missingIPC','wrongPong','trailing','invalidUTF8','partialEOF','partialTimeout','heartbeatTimeout','oversized','writeTimeout','queueOverflow','invalidMesh','receiveOverflow','frameCoalescing']
        names+=['welcome:'+x for x in ['version','boolean','floatVersion','floatLimit','role','missingFeature','duplicateFeature','unicodeFeature','emptyFeature','limit','case','null','session']]
        with concurrent.futures.ThreadPoolExecutor(max_workers=5) as pool:
            list(pool.map(lambda name:check(binary,name),names))
        for name in ('wireOversize','decodedMeshOverflow'):check(binary,name)
        print(f'PASS {len(names)+2} native transport cases')
if __name__=='__main__':main()
