"""Test Studio.close against real subprocesses that emit final output after quit.

python3 tests/native_pipe_fixture.py
No product binary, graphical session, ports or external service is needed.
"""
import json
from pathlib import Path
import sys
import tempfile
import unittest

from native_pipe import Studio


def peer(mode, receipt):
    session = '0123456789ABCDEFGHIJKLMNOP'
    hello = json.loads(sys.stdin.readline())
    assert hello['type'] == 'hello'
    welcome = dict(type='welcome', protocol='vibereal.desktop', version=1,
                   role='editor', session=session, features=Studio.features,
                   limits=dict(requestBytes=14 << 20, messageBytes=64 << 20,
                               pendingMessages=64, pendingBytes=96 << 20,
                               sendPendingBytes=16 << 20, heartbeatMs=2000,
                               timeoutMs=10000, handshakeMs=5000, writeTimeoutMs=5000))
    print(json.dumps(welcome), flush=True)
    if mode == 'preexited-failure':
        raise SystemExit(7)
    command = json.loads(sys.stdin.readline())
    assert command['type'] == 'quit' and command['ipc'] == dict(session=session, seq=1)
    # The quit must be complete and precede request EOF. Final output still has
    # to be drained after this half-close, including more than an OS pipe buffer.
    assert sys.stdin.read() == ''
    Path(receipt).write_text(json.dumps(command))

    def notice(seq, message='final output'):
        return dict(type='notice', message=message, ipc=dict(session=session, seq=seq))

    if mode == 'valid':
        print(json.dumps(notice(1)))
        print(json.dumps(notice(2, 'x' * (512 << 10))))
    elif mode == 'malformed-json':
        print('{"type":')
    elif mode == 'repeated-sequence':
        print(json.dumps(notice(1)))
        print(json.dumps(notice(1)))
    else:
        raise AssertionError(mode)
    sys.stdout.flush()
    # Deliberately return success even for malformed output: close() must inspect
    # the reader's result rather than accepting the process return code alone.


class ShutdownFixture(unittest.TestCase):
    def run_peer(self, mode, expected_cause=None):
        with tempfile.TemporaryDirectory(prefix='vibereal-fixture-close-') as directory:
            receipt = Path(directory) / 'quit.json'
            studio = Studio(sys.executable, directory,
                            arguments=[str(Path(__file__).resolve()), '--peer', mode, str(receipt)])
            try:
                if expected_cause:
                    with self.assertRaisesRegex(AssertionError, 'Invalid desktop host output during shutdown') as failure:
                        studio.close()
                    self.assertIsInstance(failure.exception.__cause__, expected_cause)
                else:
                    studio.close()
                self.assertEqual(studio.process.returncode, 0)
                self.assertFalse(studio.reader.is_alive())
                self.assertTrue(studio.process.stdout.closed)
                self.assertEqual(json.loads(receipt.read_text())['type'], 'quit')
            finally:
                if studio.process.poll() is None:
                    studio.process.kill()
                    studio.process.wait()
                studio.process.stdin.close()
                studio.process.stdout.close()

    def test_quit_precedes_eof_and_large_final_output_is_drained(self):
        self.run_peer('valid')

    def test_success_exit_does_not_hide_malformed_final_json(self):
        self.run_peer('malformed-json', json.JSONDecodeError)

    def test_success_exit_does_not_hide_repeated_final_sequence(self):
        self.run_peer('repeated-sequence', AssertionError)

    def test_preexited_failure_does_not_bypass_shutdown_status(self):
        with tempfile.TemporaryDirectory(prefix='vibereal-fixture-exited-') as directory:
            studio = Studio(sys.executable, directory,
                            arguments=[str(Path(__file__).resolve()), '--peer',
                                       'preexited-failure', str(Path(directory) / 'unused')])
            try:
                self.assertEqual(studio.process.wait(timeout=3), 7)
                with self.assertRaisesRegex(AssertionError, 'Desktop host failed on shutdown'):
                    studio.close()
                self.assertFalse(studio.reader.is_alive())
                self.assertTrue(studio.process.stdout.closed)
            finally:
                if studio.process.poll() is None:
                    studio.process.kill()
                    studio.process.wait()
                studio.process.stdin.close()
                studio.process.stdout.close()


if __name__ == '__main__':
    if len(sys.argv) > 1 and sys.argv[1] == '--peer':
        peer(sys.argv[2], sys.argv[3])
    else:
        unittest.main()
