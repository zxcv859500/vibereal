"""Draw a real triangle in each supported native renderer on the local computer."""
import platform
from pathlib import Path
import struct
import subprocess
import tempfile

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

camera = [1,0,0,0,0,1,0,0,0,0,1,0,0,0,0,1]
pivot = [0,0,0]
camera_position = [0,0,1]
light_direction = [0,0,1]
light_color = [1,1,1]
sun_intensity = [1]
fog_color = [0,0,0]
version = [2]
triangle = [
    -.8,-.8,0, 1,0,0, 0,0,1, 1,0,0,0,
     .8,-.8,0, 0,1,0, 0,0,1, 1,0,0,0,
      0, .8,0, 0,0,1, 0,0,1, 1,0,0,0,
]
header = camera+pivot+camera_position+light_direction+light_color+sun_intensity+fog_color+version
for name in names:
    with tempfile.TemporaryDirectory() as directory:
        work = Path(directory)
        (work/"frame.bin").write_bytes(struct.pack("<72f",*(header+triangle)))
        subprocess.run([str(folder/name),"--smoke"],cwd=work,timeout=25,check=True)
        result=(work/"ready").read_text().splitlines()
        assert len(result)==2 and result[1]=="1", result
        print(f"{result[0]} rendered one triangle")
