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
        ('_chunkBytes = vibeaudio::bufferChunkBytes(_view.sampleRate, _view.bytesPerFrame)', "macOS sample-rate-aware output chunk duration"),
        ('AudioQueueAllocateBuffer(_queue, static_cast<UInt32>(_chunkBytes)', "macOS bounded AudioQueue allocation"),
        ('buffer->mAudioData), _chunkBytes', "macOS duration-bounded PCM submission"),
        ('AudioQueuePause(_queue)', "macOS AudioQueue pause"),
        ('AudioQueueStart(_queue, nullptr)', "macOS AudioQueue resume"),
        ('kAudioHardwarePropertyDefaultOutputDevice', "macOS default output change listener"),
        ('AudioObjectAddPropertyListener', "macOS output route listener registration"),
        ('refreshOutputRoute', "macOS output queue recovery"),
        ('if ((!_routeRecoveryPending && generation == _routeGeneration)', "macOS route teardown retry gate"),
        ('if (![self disposeQueue]) {\n        [self scheduleRouteRecoveryRetry];', "macOS does not replace stream state before disposal succeeds"),
        ('_routeRecoveryPending = YES', "macOS failed teardown remains retryable"),
        ('if (disposeResult != noErr) return NO;', "macOS queue references survive failed disposal"),
        ('scheduleStopCleanup', "macOS stop retains failed queue cleanup owner"),
        ('scheduleRouteRecoveryRetry', "macOS output route retry is scheduled after recovery failures"),
        ('_routeRetryDelayMilliseconds = std::min<UInt32>(delay * 2, 2000);', "macOS route retries use a capped backoff"),
        ('_finished.store(false, std::memory_order_release);\n        [self scheduleRouteRecoveryRetry];', "macOS failed enqueue does not suppress route retry"),
        ('_completedFrame.load(std::memory_order_acquire)', "macOS last completed frame checkpoint"),
        ('_stream->seekFrame(resumeFrame)', "macOS bounded PCM resume position"),
        ('_bufferEndFrames[i] = _stream->framePosition()', "macOS queued buffer end-frame tracking"),
        ('std::atomic_bool _queueFailed', "macOS queue failure tracking"),
        ('if (remaining == 0)', "macOS queued audio drains before completion"),
    ):
        require(mac_player + mac_audio, snippet, label)
    if "NSSound" in mac_player:
        raise AssertionError("macOS player still submits full WAV to NSSound")
    if "[sound refreshOutputRoute]" not in mac_player:
        raise AssertionError("macOS player does not refresh active voices after output route changes")
    if "if(![playback isPlaying]){[playback stop];[_runtimeSounds removeObjectAtIndex:(NSUInteger)i];}" not in mac_player:
        raise AssertionError("macOS finished voices are not stopped before their last owner is released")
    if '"RuntimeAudio.mm"' not in mac_build or '"AudioToolbox"' not in mac_build or '"CoreAudio"' not in mac_build:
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
        ("IMMNotificationClient", "Windows Core Audio endpoint notification"),
        ("OnDefaultDeviceChanged(EDataFlow flow, ERole role", "Windows default render route change"),
        ("outputDeviceChangedMessage", "Windows device callback is posted to the player thread"),
        ("bool recoverOutputRoute(Playback &playback)", "Windows route recovery"),
        ("playback.completedFrame = buffer.endFrame", "Windows last completed frame checkpoint"),
        ("playback.stream->seekFrame(resumeFrame)", "Windows bounded PCM resume position"),
        ("buffer.endFrame = playback.stream->framePosition()", "Windows queued buffer end-frame tracking"),
        ("recordCompletedBuffers(playback)", "Windows captures completed buffers before route reset"),
        ("playback.outputSubmissionFailed = true", "Windows route submission failures are tracked"),
        ("if (playback.outputSubmissionFailed)", "Windows route submission failures trigger queue recovery"),
        ("playback.awaitingOutputDevice = true", "Windows route submission failure waits for a route notification"),
        ("if (playback.awaitingOutputDevice && GetTickCount64() >= playback.routeRetryAtTick)", "Windows retries output recovery without requiring another device event"),
        ("playback.routeRetryDelayMs = delay >= 2500 ? 5000 : delay * 2;", "Windows route retries use a capped backoff"),
        ("scheduleOutputRetry(playback);", "Windows recovery failures schedule another output attempt"),
        ("if (playback.outputSubmissionFailed) {\n            recordCompletedBuffers(playback);", "Windows records partial-reopen progress before reset"),
        ("if (playback.routeRecoveryPending && resetResult == MMSYSERR_NOERROR)", "Windows freezes the checkpoint after a successful recovery reset"),
        ("if (!playback.recoveryResetSucceeded)", "Windows refreshes completed frames while output teardown remains active"),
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
        ("runtimeAudio.shutdownOutputDeviceNotifications();", "Windows route listener shutdown before player close"),
        ('connectionFailed = true; playing = paused = false; keys.clear(); runtimeAudio.resetSession();', "Windows connection-failure stop"),
    ):
        require(win_audio + win_player, snippet, label)
    if "watchDefaultOutputDevice(window)" not in win_player or "defaultOutputDeviceChanged()" not in win_player:
        raise AssertionError("Windows player does not connect endpoint notifications to the audio runtime")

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

    print("PASS: macOS and Windows native audio route notifications, frame-boundary recovery, event, pause/resume, and shutdown source wiring")


if __name__ == "__main__":
    main()
