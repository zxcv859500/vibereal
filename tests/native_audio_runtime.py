"""Guard native player wiring for bounded project WAV runtime actions."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def require(source: str, snippet: str, label: str) -> None:
    if snippet not in source:
        raise AssertionError(f"{label} is missing")


def main() -> None:
    mac_player = (ROOT / "native/desktop/macos/GamePlayer.m").read_text()
    win_player = (ROOT / "native/desktop/windows/player.cpp").read_text()
    win_audio = (ROOT / "native/desktop/windows/runtime_audio.hpp").read_text()

    for snippet, label in (
        ('consumeRuntimeAudioEvents:frame[@"audioEvents"] frame:frame', "macOS frame event consumer"),
        ('initWithBase64EncodedString:encoded options:0', "macOS WAV payload decode"),
        ('sound.loops=[event[@"loop"] boolValue]', "macOS loop option"),
        ('while(_runtimeSounds.count>=8)', "macOS active sound cap"),
        ('[sound pause]', "macOS pause"),
        ('[sound resume]', "macOS resume"),
        ('if(![frame[@"status"][@"mode"] isEqual:@"play"])[self stopRuntimeAudioPlayback]', "macOS terminal stop"),
        ('[self stopRuntimeAudioSession];_audioVisitEpoch=epoch', "macOS visit reset"),
        ('[self stopRuntimeAudioSession];\n        [_graphicsRecovery close]', "macOS app shutdown stop"),
        ('if (player) { [player stopRuntimeAudioSession]; [player->_graphicsRecovery close]; [player->_viewport closeRuntime]; }', "macOS host-close stop"),
        ('_connectionFailed=YES;_running=NO;_pause.enabled=NO;\n        [self stopRuntimeAudioSession];', "macOS connection-failure stop"),
    ):
        require(mac_player, snippet, label)

    for snippet, label in (
        ("constexpr size_t maxWavBytes = 8u * 1024u * 1024u", "Windows WAV byte cap"),
        ("format.wFormatTag != WAVE_FORMAT_PCM", "Windows PCM-only check"),
        ("format.nChannels < 1 || format.nChannels > 2", "Windows channel cap"),
        ("format.nSamplesPerSec < 8000 || format.nSamplesPerSec > 48000", "Windows sample-rate cap"),
        ("(format.wBitsPerSample != 8 && format.wBitsPerSample != 16)", "Windows sample-width check"),
        ("raw->header.dwFlags = WHDR_BEGINLOOP | WHDR_ENDLOOP", "Windows loop option"),
        ("while (playbacks_.size() >= 8)", "Windows active sound cap"),
        ("waveOutPause(playback->output)", "Windows pause"),
        ("waveOutRestart(playback->output)", "Windows resume"),
        ('frame.at("status").value("mode", std::string{}) != "play"', "Windows terminal stop"),
        ("~Player() { stop(); }", "Windows player shutdown cleanup"),
        ("runtimeAudio.consume(frame,playerState.value(\"scene\",Json::object()))", "Windows frame event consumer"),
        ("runtimeAudio.stop();", "Windows explicit player stop"),
        ('connectionFailed = true; playing = paused = false; keys.clear(); runtimeAudio.resetSession();', "Windows connection-failure stop"),
    ):
        require(win_audio + win_player, snippet, label)

    print("PASS: macOS and Windows native runtime audio event, pause/resume, cap, and shutdown source wiring")


if __name__ == "__main__":
    main()
