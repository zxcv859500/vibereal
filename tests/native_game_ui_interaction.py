"""CPU-only real JS projection -> native gesture -> real JS candidate validation."""
from pathlib import Path
import os
import subprocess
import sys
import tempfile
ROOT=Path(__file__).resolve().parents[1]
def main():
    env={k:v for k,v in os.environ.items() if not k.endswith('_API_KEY') and not k.startswith('VIBEREAL_TEST_') and k not in ('VIBEREAL_VAULT_CHECK','VIBEREAL_JOB_FIXTURE','VIBEREAL_AUTHORING_STATE_OUTPUT')}
    with tempfile.TemporaryDirectory(prefix='vibereal-ui-interaction-') as d:
        out=Path(d)
        fixture=ROOT/'tests/native_game_ui_interaction_fixtures.cjs'
        (out/'input.json').write_bytes(subprocess.check_output(['node',str(fixture)],env=env))
        command=['c++','-std=c++17','-O1']
        if sys.platform=='darwin':
            sdk=subprocess.check_output(['xcrun','--sdk','macosx','--show-sdk-path'],text=True).strip()
            command=['xcrun','clang++','-std=c++17','-O1','-isysroot',sdk,'-isystem',sdk+'/usr/include/c++/v1']
        command += [str(ROOT/'tests/native_game_ui_interaction.cpp'),str(ROOT/'native/desktop/shared/game_ui_interaction.cpp'),'-o',str(out/'test')]
        subprocess.run(command,check=True,env=env)
        subprocess.run([str(out/'test'),str(out/'input.json'),str(out/'candidates.json')],check=True,env=env)
        subprocess.run(['node',str(fixture),'verify',str(out/'candidates.json')],check=True,env=env)
if __name__=='__main__': main()
