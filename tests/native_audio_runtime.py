"""Guard native player wiring for bounded project WAV runtime actions."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def require(source: str, snippet: str, label: str) -> None:
    if snippet not in source:
        raise AssertionError(f"{label} is missing")


def main() -> None:
    mac_player = (ROOT / "native/desktop/macos/GamePlayer.m").read_text()
    mac_audio = (ROOT / "native/desktop/macos/RuntimeAudio.mm").read_text()
    mac_build = (ROOT / "tools/build_macos_desktop.py").read_text()
    win_player = (ROOT / "native/desktop/windows/player.cpp").read_text()
    win_audio = (ROOT / "native/desktop/windows/runtime_audio.hpp").read_text()
    stream = (ROOT / "native/desktop/shared/pcm_audio_stream.hpp").read_text()

    for snippet, label in (
        ('consumeRuntimeAudioEvents:audioEvents frame:frame', "macOS frame event consumer"),
        ('initWithBase64EncodedString:encoded options:0', "macOS WAV payload decode"),
        ('initWithWAVData:data looping:[event[@"loop"] boolValue]', "macOS loop option"),
        ('VRRuntimeAudioPlayback', "macOS streaming playback owner"),
        ('while(_runtimeSounds.count>=8)', "macOS active sound cap"),
        ('initWithWAVData:data looping:[event[@"loop"] boolValue] volume:gain', "macOS per-voice bus/spatial gain"),
        ('[sound setVolume:[self audioGainForBus:', "macOS live mixer updates"),
        ('voice[@"sourcePosition"]=source', "macOS retains last valid effect position"),
        ('[self configureAudioPreferencesForState:packet]', "macOS per-game preference restore"),
        ('showAudioSettings:', "macOS mixer entry point"),
        ('NSSlider *', "macOS music/effects sliders"),
        ('[sound pause]', "macOS pause"),
        ('[sound resume]', "macOS resume"),
        ('if(![frame[@"status"][@"mode"] isEqual:@"play"])[self stopRuntimeAudioPlayback]', "macOS terminal stop"),
        ('[self stopRuntimeAudioSession];_audioVisitEpoch=epoch', "macOS visit reset"),
        ('[self stopRuntimeAudioSession];\n        [_graphicsRecovery close]', "macOS app shutdown stop"),
        ('if (player) { [player stopRuntimeAudioSession]; [player->_graphicsRecovery close]; [player->_viewport closeRuntime]; }', "macOS host-close stop"),
        ('_connectionFailed=YES;_running=NO;_pause.enabled=NO;\n        [self stopRuntimeAudioSession];', "macOS connection-failure stop"),
        ('AudioQueueEnqueueBuffer', "macOS bounded AudioQueue submission"),
        ('outputChunkBytes = 64u * 1024u', "macOS streaming chunk bound"),
        ('AudioQueuePause(_queue)', "macOS AudioQueue pause"),
        ('AudioQueueStart(_queue, nullptr)', "macOS AudioQueue resume"),
        ('std::atomic_bool _queueFailed', "macOS queue failure tracking"),
        ('if (remaining == 0)', "macOS queued audio drains before completion"),
    ):
        require(mac_player + mac_audio, snippet, label)
    if "NSSound" in mac_player:
        raise AssertionError("macOS player still submits full WAV to NSSound")
    if '"RuntimeAudio.mm"' not in mac_build or '"AudioToolbox"' not in mac_build:
        raise AssertionError("macOS build does not include AudioQueue runtime")

    for snippet, label in (
        ("constexpr size_t maxWavBytes = vibeaudio::maxWavBytes", "Windows WAV byte cap"),
        ("vibeaudio::inspectPCM(wav->data(), wav->size(), view)", "Windows PCM-only validation"),
        ("playback->loop = loop", "Windows loop option"),
        ("while (playbacks_.size() >= 8)", "Windows active sound cap"),
        ("waveOutPause(playback->output)", "Windows pause"),
        ("waveOutRestart(playback->output)", "Windows resume"),
        ("waveOutWrite(playback.output, &buffer.header", "Windows bounded output submission"),
        ("CALLBACK_NULL", "Windows callback-free completion polling"),
        ("outputBuffersPerVoice = 4", "Windows scheduling-jitter headroom"),
        ("vibeaudio::bufferChunkBytes(view.sampleRate, view.bytesPerFrame)", "Windows sample-rate-aware buffer duration"),
        ("const MMRESULT resetResult = waveOutReset(playback.output)", "Windows reset result handling"),
        ("waveOutClose(playback.output) != MMSYSERR_NOERROR", "Windows close result handling"),
        ("bool stopPlayback(Playback &playback)", "Windows safe buffer release gate"),
        ("playback.release()", "Windows driver-failure owner retention"),
        ('frame.at("status").value("mode", std::string{}) != "play"', "Windows terminal stop"),
        ("~Player() {", "Windows player shutdown cleanup"),
        ("        stop();", "Windows player shutdown invokes stop"),
        ("runtimeAudio.consume(frame,playerState.value(\"scene\",Json::object()))", "Windows frame event consumer"),
        ('event.contains("sourceActorId")', "Windows positioned effect sources"),
        ("playback.sourcePosition = source", "Windows retains last valid effect position"),
        ('vibeaudio::scalePCM(buffer.bytes.data(), written, playback.channels', "Windows per-chunk mixer gain"),
        ('std::wstring audioRegistrySubkey', "Windows per-game settings store"),
        ('case SoundSettings: showAudioSettings(); break;', "Windows mixer entry point"),
        ('IsDialogMessageW(audioSettingsWindow,&msg)', "Windows mixer keyboard navigation and input isolation"),
        ("runtimeAudio.stop();", "Windows explicit player stop"),
        ('connectionFailed = true; playing = paused = false; keys.clear(); runtimeAudio.resetSession();', "Windows connection-failure stop"),
    ):
        require(win_audio + win_player, snippet, label)

    for snippet, label in (
        ("inline bool inspectPCM", "shared PCM WAV validation"),
        ("class PCMStream", "shared PCM stream cursor"),
        ("bool readNext", "frame-aligned stream reads"),
    ):
        require(stream, snippet, label)

    mixer = (ROOT / "native/desktop/shared/audio_mixer.hpp").read_text()
    for snippet, label in (
        ("inline float distanceGain", "shared linear spatial attenuation"),
        ("inline size_t bufferChunkBytes", "shared duration-based output chunk size"),
        ("inline bool scalePCM", "shared bounded PCM gain"),
        ("spatialMaxDistance = 24.0f", "shared 24-unit falloff"),
    ):
        require(mixer, snippet, label)

    print("PASS: macOS and Windows native runtime audio event, pause/resume, cap, and shutdown source wiring")


if __name__ == "__main__":
    main()
