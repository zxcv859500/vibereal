"""Close actual Windows native windows while their real Go host is active.

This does not adapt the protocol: the Windows host launches its embedded helper
with native Win32 pipes. Wine is optional; no physical Windows result is implied.
Only temporary local-provider settings are used. --game accepts an exported game.
"""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--host", required=True, type=Path)
    parser.add_argument("--controller", required=True, type=Path)
    parser.add_argument("--game", type=Path)
    parser.add_argument("--wine", type=Path)
    parser.add_argument("--wine-prefix", type=Path)
    args = parser.parse_args()
    launch = []
    if args.wine:
        assert args.wine_prefix
        os.environ.update(WINEPREFIX=str(args.wine_prefix.resolve()), WINEDEBUG="-all", MVK_CONFIG_LOG_LEVEL="0")
        launch = [str(args.wine.resolve())]
    scenarios = ["editor-initial", "editor-ready", "editor-play-shortcut"]
    if args.game: scenarios += ["player-initial", "player-ready-shortcut"]
    for scenario in scenarios:
        with tempfile.TemporaryDirectory(prefix="vibereal-shutdown-") as temporary:
            directory = Path(temporary)
            (directory / "graphics.json").write_text(json.dumps(dict(backend="opengl")))
            (directory / "settings.json").write_text(json.dumps(dict(provider="local")))
            def native_path(path):
                value = str(path.resolve())
                return "Z:" + value.replace("/", "\\") if args.wine else value
            data_path = native_path(directory)
            player = scenario.startswith("player")
            # A unique executable path lets the Win32 controller identify the
            # UI's parent process even when Wine's Unix PID differs from WinPID.
            owned_host = directory / "owned-test-host.exe"
            shutil.copy2(args.game if player else args.host, owned_host)
            command = launch + ([str(owned_host.resolve()), "--backend", "opengl"] if player else
                                [str(owned_host.resolve()), "--data-dir", data_path])
            process = subprocess.Popen(command, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
            try:
                result = subprocess.run(launch + [str(args.controller.resolve()), "close-" + scenario,native_path(owned_host)],
                                        capture_output=True, text=True, timeout=30)
                assert result.returncode == 0, (scenario, result.returncode, result.stdout, result.stderr)
                stdout, stderr = process.communicate(timeout=12)
                assert process.returncode == 0, (scenario, process.returncode, stdout.decode(errors="replace"), stderr.decode(errors="replace"))
                print("PASS", scenario, "actual UI and host exit 0", flush=True)
            finally:
                if process.poll() is None: process.kill(); process.wait()
                process.stdout.close(); process.stderr.close()


if __name__ == "__main__": main()
