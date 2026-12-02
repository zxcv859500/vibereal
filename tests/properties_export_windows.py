"""Verify final Windows editor help and a relocated format-9 exported game.

Uses the real Windows hosts and engine children through --desktop-pipe and
--player-pipe. Reuses properties_pipe.play_example's independent value/travel
assertions. GPU rendering and native-window shutdown are separate regressions.
Pass --wine and an existing isolated --wine-prefix when running on macOS.
"""
import argparse
import hashlib
import os
from pathlib import Path
import shutil
import tempfile

from behavior_export import windows_payload
from properties_pipe import play_example, assert_initial
from expressions_pipe import frame
from native_pipe import Studio

ROOT=Path(__file__).resolve().parents[1]


def digest(path):return hashlib.sha256(path.read_bytes()).hexdigest()


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--host',type=Path,required=True)
    parser.add_argument('--game',type=Path,required=True)
    parser.add_argument('--wine',type=Path);parser.add_argument('--wine-prefix',type=Path)
    args=parser.parse_args()
    if args.wine:
        assert args.wine_prefix
        os.environ.update(WINEPREFIX=str(args.wine_prefix.resolve()),WINEDEBUG='-all',MVK_CONFIG_LOG_LEVEL='0')
    host_path=args.host.resolve(strict=True);game_path=args.game.resolve(strict=True)
    original_host=digest(host_path);original_game=digest(game_path)
    initial=windows_payload(game_path,'windows-amd64')
    assert initial['version']==9 and initial['activeLevelId']==initial['startLevelId']=='lab'
    assert [(level['scene']['version'],level['scene']['logic']['version']) for level in initial['levels']]==[(9,5),(8,4)]
    def native(path):return 'Z:'+str(path.resolve()).replace('/','\\') if args.wine else str(path.resolve())
    def run(path,stage,arguments):return Studio(args.wine.resolve(),stage,[str(path.resolve()),*arguments]) if args.wine else Studio(path.resolve(),stage,arguments)
    with tempfile.TemporaryDirectory(prefix='vibereal-final-property-win-') as tmp:
        stage=Path(tmp)
        host=run(host_path,stage,['--desktop-pipe','--data-dir',native(stage/'author')])
        try:
            host.send('ready');host.expect('state');host.expect('mesh')
            host.send('help');document=host.expect('document')
            assert document['title']=='사용 설명서'
            assert document['text']==(ROOT/'web/native-help.ko.txt').read_text(encoding='utf-8')
            assert hashlib.sha256(document['text'].encode('utf-8')).hexdigest()==hashlib.sha256((ROOT/'web/native-help.ko.txt').read_bytes()).hexdigest()
            assert document['text'].startswith('Vibereal Studio 1.12')
            assert '실행 중 액터 속성 조회 · 1.12' in document['text']
        finally:host.close()
        print('PASS final Windows host returns exact 1.12 native help',flush=True)
        relocated=stage/'옮긴 게임'/'Property-Lab.exe';relocated.parent.mkdir();shutil.copy2(game_path,relocated)
        assert digest(relocated)==original_game
        game=run(relocated,stage,['--player-pipe'])
        try:
            game.send('ready')
            state=game.expect('state',lambda p:p['playing'] and p['activeLevelId']=='lab')
            assert state['player'] and state['scene']['version']==9
            assert 'settings' not in state and 'canUndo' not in state
            # Player state deliberately omits authoring-only library metadata.
            # The embedded payload above and shared-call execution below verify it.
            assert 'projectFunctions' not in state and 'projectFunctions' not in state['scene']
            play_example(game,start=False)
            forbidden=stage/'forbidden-save.json'
            for kind,data in [
                ('save',dict(path=native(forbidden))),('open',dict(path=native(forbidden))),
                ('logicSet',dict(logic=dict(version=1,variables=[],rules=[]),projectFunctions=[],levelId='lab',baseProjectRevision='forbidden')),
                ('undo',{}),('redo',{}),('exportNative',dict(target='windows-amd64',path=native(forbidden))),('settings',dict(backend='auto'))]:
                game.send(kind,**data);game.expect('notice',lambda p:'사용할 수 없는' in p.get('message',''));assert not forbidden.exists(),kind
            game.send('playGame');reset=game.expect('state',lambda p:p['playing'] and p['activeLevelId']=='lab')
            assert reset['scene']['logic']==initial['levels'][0]['scene']['logic']
            assert_initial(frame(game))
        finally:game.close()
        assert digest(relocated)==original_game and windows_payload(relocated,'windows-amd64')==initial
        assert not list(relocated.parent.rglob('settings.json')) and not list(relocated.parent.rglob('project.json'))
    assert digest(host_path)==original_host and digest(game_path)==original_game
    print('PASS relocated Windows format9 game: live body motion, local/function/shared property reads, same-tick position6/yaw30/collisionfalse, same-ID other-level position9/speed0, held-E suppression, roundtrip state, restart, seven readonly commands and unchanged embedded initial project',flush=True)


if __name__=='__main__':main()
