"""CPU peer negotiation/preparation regressions using real stdio subprocesses.

No product, native window, GPU, credentials or external service is launched.
The synthetic viewport acknowledges receipt only, never actual GPU display.
"""
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

from native_pipe import Studio


def host(mode):
    hello = json.loads(sys.stdin.readline())
    assert 'game.ui.runtime.v1' in hello['features'], hello
    assert 'runtime.pbr.v1' in hello['features'], hello
    assert 'runtime.pbr.baseColorTexture.v1' in hello['features'], hello
    assert 'runtime.pbr.normalMap.v1' in hello['features'], hello
    assert 'runtime.pbr.metalRoughnessMap.v1' in hello['features'], hello
    assert 'mesh.pbr.textureMaps.v1' in hello['features'], hello
    assert 'mesh.pbr.alphaMode.v1' in hello['features'], hello
    assert 'runtime.debugger.v1' in hello['features'], hello
    session = '0123456789ABCDEFGHIJKLMNOP'
    sequence = 0
    last_request = 0

    def emit(kind, **data):
        nonlocal sequence
        sequence += 1
        print(json.dumps(dict(type=kind, **data, ipc=dict(session=session, seq=sequence))), flush=True)

    def receive():
        nonlocal last_request
        while True:
            packet = json.loads(sys.stdin.readline())
            meta = packet['ipc']
            assert meta['session'] == session and meta['seq'] > last_request
            last_request = meta['seq']
            if packet['type'] == 'ping':
                emit('pong', nonce=packet['nonce'])
                continue
            return packet

    print(json.dumps(dict(type='welcome', protocol='vibereal.desktop', version=1,
                          role='editor', session=session, features=Studio.features,
                          limits=dict(requestBytes=24 << 20, messageBytes=64 << 20,
                                      pendingMessages=64, pendingBytes=96 << 20,
                                      sendPendingBytes=32 << 20, heartbeatMs=2000,
                                      timeoutMs=10000, handshakeMs=5000, writeTimeoutMs=5000))), flush=True)
    data = dict(visitEpoch='fixture-visit', resourceRevision=7)
    if mode != 'legacy':
        data['ui'] = dict(version=1, images=[], referenceSize=[960, 540])
    emit('runtimePrepare', **data)
    request = receive()
    if mode != 'manual':
        assert request['type'] == 'runtimePrepared', request
        assert request['visitEpoch'] == 'fixture-visit' and request['resourceRevision'] == 7
        assert request['ok'] is True
        if mode == 'legacy':
            assert 'uiViewport' not in request
        else:
            assert request['uiViewport'] == dict(width=1536, height=864, revision=1), request
        emit('fixtureReceipt', request=request)
        request = receive()
    assert request['type'] == 'quit', request
    assert sys.stdin.read() == ''


class RuntimePeerFixture(unittest.TestCase):
    def run_host(self, mode):
        with tempfile.TemporaryDirectory(prefix='vibereal-peer-runtime-') as directory:
            peer = Studio(sys.executable, directory,
                          arguments=[str(Path(__file__).resolve()), '--host', mode],
                          auto_runtime_ack=mode != 'manual', ui_viewport=(1536, 864))
            try:
                prepare = peer.expect('runtimePrepare')
                self.assertEqual(prepare['resourceRevision'], 7)
                if mode != 'manual':
                    receipt = peer.expect('fixtureReceipt')['request']
                    self.assertEqual(receipt['visitEpoch'], prepare['visitEpoch'])
            finally:
                peer.close()
            self.assertEqual(peer.process.returncode, 0)
            self.assertFalse(peer.reader.is_alive())

    def test_legacy_preparation_has_no_ui_viewport(self):
        self.run_host('legacy')

    def test_ui_preparation_uses_explicit_physical_size_not_reference_size(self):
        self.run_host('ui')

    def test_manual_preparation_is_not_automatically_acknowledged(self):
        self.run_host('manual')

    def test_invalid_viewport_is_rejected_before_any_process_starts(self):
        with patch('native_pipe.subprocess.Popen', side_effect=AssertionError('unexpected launch')):
            for value in [None, (1,), (1, 2, 3), (True, 10), (0, 10), (10, 16385),
                          (float('nan'), 10), (10, float('inf')), ('10', 10)]:
                with self.subTest(viewport=value), self.assertRaises(ValueError):
                    Studio('unused', '.', ui_viewport=value)


if __name__ == '__main__':
    if len(sys.argv) > 1 and sys.argv[1] == '--host':
        host(sys.argv[2])
    else:
        unittest.main()
