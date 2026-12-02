"""Verify final Windows editor help and a relocated format-7 exported game.

Uses the real Windows hosts and engine children through --desktop-pipe and
--player-pipe. Reuses functions_pipe.play_example's independent value/travel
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
from functions_pipe import play_example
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
    assert initial['version']==7 and initial['activeLevelId']==initial['startLevelId']=='workshop'
    assert all(level['scene']['logic']['version']==3 for level in initial['levels'])
    def native(path):return 'Z:'+str(path.resolve()).replace('/','\\') if args.wine else str(path.resolve())
    def run(path,stage,arguments):return Studio(args.wine.resolve(),stage,[str(path.resolve()),*arguments]) if args.wine else Studio(path.resolve(),stage,arguments)
    with tempfile.TemporaryDirectory(prefix='vibereal-final-function-win-') as tmp:
        stage=Path(tmp)
        host=run(host_path,stage,['--desktop-pipe','--data-dir',native(stage/'author')])
        try:
            host.send('ready');host.expect('state');host.expect('mesh')
            host.send('help');document=host.expect('document')
            assert document['title']=='사용 설명서'
            assert document['text']==(ROOT/'web/native-help.ko.txt').read_text(encoding='utf-8')
            assert hashlib.sha256(document['text'].encode('utf-8')).hexdigest()=='d24fc8d66ac09444fbc85db9f2724c729ebc50583e7a2e0359b484708318d0bf'
            assert document['text'].startswith('Vibereal Studio 1.10 사용 설명서')
            assert '동작 속성과 재사용 함수' in document['text']
        finally:host.close()
        print('PASS final Windows host returns exact 1.10 native help',flush=True)
        relocated=stage/'옮긴 게임'/'Function-Workshop.exe';relocated.parent.mkdir();shutil.copy2(game_path,relocated)
        assert digest(relocated)==original_game
        game=run(relocated,stage,['--player-pipe'])
        try:
            game.send('ready')
            state=game.expect('state',lambda p:p['playing'] and p['activeLevelId']=='workshop')
            assert state['player'] and state['scene']['version']==7
            assert 'settings' not in state and 'canUndo' not in state
            play_example(game,start=False)
            forbidden=stage/'forbidden-save.json'
            game.send('save',path=native(forbidden))
            game.expect('notice',lambda p:'사용할 수 없는' in p.get('message',''))
            assert not forbidden.exists()
        finally:game.close()
        assert digest(relocated)==original_game and windows_payload(relocated,'windows-amd64')==initial
        assert not list(relocated.parent.rglob('settings.json')) and not list(relocated.parent.rglob('project.json'))
    assert digest(host_path)==original_host and digest(game_path)==original_game
    print('PASS relocated Windows format7 game: actor function reuse, recursion, local values/returns and dynamic properties, held-E suppression, level roundtrip, restart, readonly player and unchanged embedded initial project',flush=True)


if __name__=='__main__':main()
