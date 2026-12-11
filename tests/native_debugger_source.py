"""Source guards for the editor-only runtime debugger controls.

The Linux test environment cannot build the AppKit or Win32 desktop apps. These
assertions verify that both native editors advertise and send the debugger
contract, but they do not replace builds or GUI acceptance on those systems.
"""
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[1]


class NativeDebuggerSource(unittest.TestCase):
    def test_macos_advertises_and_sends_debugger_commands(self):
        transport = (ROOT / "native/desktop/macos/HostBridge.m").read_text()
        editor = (ROOT / "native/desktop/macos/BehaviorEditing.m").read_text()
        self.assertIn('@"runtime.debugger.v1"', transport)
        for title in ("일시 중단", "계속", "한 단계", "중단점 적용"):
            self.assertIn(title, editor)
        self.assertIn('@"debugger":@{@"sequence"', editor)
        self.assertIn('packet[@"frame"][@"debuggerTrace"]', editor)

    def test_windows_advertises_and_sends_debugger_commands(self):
        transport = (ROOT / "native/desktop/windows/transport.cpp").read_text()
        editor = (ROOT / "native/desktop/windows/behavior_editor.cpp").read_text()
        self.assertIn('"runtime.debugger.v1"', transport)
        for command in ("RuntimePauseCommand", "RuntimeResumeCommand", "RuntimeStepCommand", "RuntimeApplyCommand"):
            self.assertIn(command, editor)
        self.assertIn('{"debugger",{{"sequence"', editor)
        self.assertIn('frame.value("debuggerTrace"', editor)


if __name__ == "__main__":
    unittest.main()
