"""Draw a real triangle with each supported native viewer on this computer."""
import platform
from pathlib import Path
import struct
import subprocess
import tempfile

def preview_protocol(folder):
    """Read the protocol implemented by the checked-in viewer executable."""
    marker = folder / "preview-protocol"
    try:
        version = int(marker.read_text(encoding="ascii").strip())
    except (OSError, ValueError) as exc:
        raise RuntimeError(f"invalid native preview protocol marker: {marker}") from exc
    if version not in (1, 2):
        raise RuntimeError(f"unsupported native preview protocol {version}: {marker}")
    return version


def smoke_frame(protocol):
    """Build a triangle packet compatible with a checked-in viewer version."""
    camera = [1,0,0,0,0,1,0,0,0,0,1,0,0,0,0,1]
    pivot = [0,0,0]
    if protocol == 1:
        triangle = [-.8,-.8,0,1,0,0, .8,-.8,0,0,1,0, 0,.8,0,0,0,1]
        return struct.pack("<37f", *(camera+pivot+triangle))
    if protocol == 2:
        header = camera+pivot+[0,0,1]+[0,0,1]+[1,1,1]+[1]+[0,0,0]+[2]
        triangle = [
            -.8,-.8,0, 1,0,0, 0,0,1, 1,0,0,0,
             .8,-.8,0, 0,1,0, 0,0,1, 1,0,0,0,
              0, .8,0, 0,0,1, 0,0,1, 1,0,0,0,
        ]
        return struct.pack("<72f", *(header+triangle))
    raise ValueError(f"unsupported native preview protocol {protocol}")


def main():
    root = Path(__file__).resolve().parent.parent / "native/bin"
    if platform.system() == "Darwin":
        folder = root / "macos"
        names = ["opengl"]
        if int(platform.mac_ver()[0].split(".")[0]) >= 14:
            names.append("metal")
    elif platform.system() == "Windows":
        folder = root / ("windows-arm64" if platform.machine().lower() in ("arm64","aarch64") else "windows-amd64")
        names = ["d3d11.exe","opengl.exe"]
    else:
        raise SystemExit("Use macOS or Windows.")

    frame = smoke_frame(preview_protocol(folder))
    for name in names:
        with tempfile.TemporaryDirectory() as directory:
            work = Path(directory)
            (work/"frame.bin").write_bytes(frame)
            subprocess.run([str(folder/name),"--smoke"],cwd=work,timeout=25,check=True)
            result=(work/"ready").read_text().splitlines()
            assert len(result)==2 and result[1]=="1", result
            print(f"{result[0]} rendered one triangle")


if __name__ == "__main__":
    main()
