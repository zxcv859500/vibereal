#pragma once

#include "../shared/audio_mixer.hpp"
#include "../shared/pcm_audio_stream.hpp"
#include <array>
#include <atomic>
#include <cmath>
#include <cstddef>
#include <cstdint>
#include <memory>
#include <windows.h>
#include <mmdeviceapi.h>
#include <mmsystem.h>
#include <string>
#include <unordered_map>
#include <vector>
#include "vendor/json.hpp"

namespace runtimeaudio {
using Json = nlohmann::json;
constexpr size_t maxWavBytes = vibeaudio::maxWavBytes;
// Use short duration-based chunks with enough queued headroom to survive
// ordinary frame scheduling jitter.
constexpr size_t outputBuffersPerVoice = 4;
constexpr UINT outputDeviceChangedMessage = WM_APP + 0x37;

struct OutputBuffer {
    WAVEHDR header{};
    std::array<uint8_t, vibeaudio::maxOutputChunkBytes> bytes{};
    bool prepared{};
    bool queued{};
    uint64_t sequence{};
    size_t endFrame{};
};

struct Playback {
    HWAVEOUT output{};
    std::shared_ptr<std::vector<uint8_t>> wav;
    std::unique_ptr<vibeaudio::PCMStream> stream;
    vibeaudio::Bus bus{vibeaudio::Bus::Effects};
    std::string sourceActorId;
    std::array<float, 3> sourcePosition{};
    uint16_t channels{};
    uint16_t bitsPerSample{};
    size_t chunkBytes{};
    float spatialGain{1.0f};
    float outputGain{1.0f};
    bool hasSourcePosition{};
    bool loop{};
    bool endQueued{};
    WAVEFORMATEX format{};
    uint64_t nextBufferSequence{};
    uint64_t completedSequence{};
    size_t completedFrame{};
    bool routeRecoveryPending{};
    bool awaitingOutputDevice{};
    bool outputSubmissionFailed{};
    bool recoveryResetSucceeded{};
    ULONGLONG routeRetryAtTick{};
    DWORD routeRetryDelayMs{100};
    std::array<OutputBuffer, outputBuffersPerVoice> buffers;
};

class OutputDeviceNotifications final : public IMMNotificationClient {
  public:
    explicit OutputDeviceNotifications(HWND window) : window_(window) {}

    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID iid, void **object) override {
        if (!object) return E_POINTER;
        *object = nullptr;
        if (IsEqualIID(iid, IID_IUnknown) || IsEqualIID(iid, __uuidof(IMMNotificationClient))) {
            *object = static_cast<IMMNotificationClient *>(this);
            AddRef();
            return S_OK;
        }
        return E_NOINTERFACE;
    }
    ULONG STDMETHODCALLTYPE AddRef() override { return references_.fetch_add(1, std::memory_order_relaxed) + 1; }
    ULONG STDMETHODCALLTYPE Release() override {
        const ULONG remaining = references_.fetch_sub(1, std::memory_order_acq_rel) - 1;
        if (!remaining) delete this;
        return remaining;
    }
    HRESULT STDMETHODCALLTYPE OnDeviceStateChanged(LPCWSTR, DWORD) override { return S_OK; }
    HRESULT STDMETHODCALLTYPE OnDeviceAdded(LPCWSTR) override { return S_OK; }
    HRESULT STDMETHODCALLTYPE OnDeviceRemoved(LPCWSTR) override { return S_OK; }
    HRESULT STDMETHODCALLTYPE OnDefaultDeviceChanged(EDataFlow flow, ERole role, LPCWSTR) override {
        if (flow == eRender && role != eCommunications) postChange();
        return S_OK;
    }
    HRESULT STDMETHODCALLTYPE OnPropertyValueChanged(LPCWSTR, const PROPERTYKEY) override { return S_OK; }
    void acknowledge() { pending_.store(false, std::memory_order_release); }

  private:
    void postChange() {
        bool expected = false;
        if (!pending_.compare_exchange_strong(expected, true, std::memory_order_acq_rel)) return;
        if (!window_ || !PostMessageW(window_, outputDeviceChangedMessage, 0, 0))
            pending_.store(false, std::memory_order_release);
    }

    std::atomic<ULONG> references_{1};
    std::atomic_bool pending_{};
    HWND window_{};
};

class Player {
  public:
    ~Player() {
        shutdownOutputDeviceNotifications();
        stop();
        // A driver that refuses to release a handle must not outlive its WAVEHDR memory.
        for (auto &playback : playbacks_)
            if (playback->output)
                playback.release();
    }

    void watchDefaultOutputDevice(HWND window) {
        if (!window || enumerator_) return;
        const HRESULT initialized = CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);
        if (SUCCEEDED(initialized)) comUninitializeRequired_ = true;
        else if (initialized != RPC_E_CHANGED_MODE) return;
        if (FAILED(CoCreateInstance(CLSID_MMDeviceEnumerator, nullptr, CLSCTX_INPROC_SERVER,
                                    IID_IMMDeviceEnumerator, reinterpret_cast<void **>(&enumerator_)))) {
            enumerator_ = nullptr;
            return;
        }
        notificationClient_ = new OutputDeviceNotifications(window);
        if (FAILED(enumerator_->RegisterEndpointNotificationCallback(notificationClient_))) {
            notificationClient_->Release();
            notificationClient_ = nullptr;
            enumerator_->Release();
            enumerator_ = nullptr;
        }
    }

    void shutdownOutputDeviceNotifications() {
        if (enumerator_ && notificationClient_)
            enumerator_->UnregisterEndpointNotificationCallback(notificationClient_);
        if (notificationClient_) {
            notificationClient_->Release();
            notificationClient_ = nullptr;
        }
        if (enumerator_) {
            enumerator_->Release();
            enumerator_ = nullptr;
        }
        if (comUninitializeRequired_) {
            CoUninitialize();
            comUninitializeRequired_ = false;
        }
    }

    void defaultOutputDeviceChanged() {
        if (notificationClient_) notificationClient_->acknowledge();
        for (auto &playback : playbacks_) {
            playback->awaitingOutputDevice = false;
            playback->routeRetryAtTick = 0;
            playback->routeRetryDelayMs = 100;
            if (!playback->routeRecoveryPending) {
                playback->recoveryResetSucceeded = false;
            }
            playback->routeRecoveryPending = true;
        }
        pump();
    }

    void resetSession() {
        stop();
        visitEpoch_.clear();
        lastSequence_ = 0;
        audioCache_.clear();
    }

    void setPaused(bool paused) {
        paused_ = paused;
        for (const auto &playback : playbacks_) {
            if (!playback->output)
                continue;
            if (paused_)
                waveOutPause(playback->output);
            else
                waveOutRestart(playback->output);
        }
    }

    bool setBusVolume(vibeaudio::Bus bus, int volume) {
        if (!vibeaudio::validVolume(volume)) return false;
        if (bus == vibeaudio::Bus::Music) settings_.music = volume;
        else settings_.effects = volume;
        for (auto &playback : playbacks_) updateOutputGain(*playback);
        return true;
    }

    const vibeaudio::MixSettings &settings() const { return settings_; }

    void stop() {
        for (size_t i = playbacks_.size(); i > 0; --i) {
            auto &playback = *playbacks_[i - 1];
            playback.endQueued = true;
            if (stopPlayback(playback))
                playbacks_.erase(playbacks_.begin() + static_cast<std::ptrdiff_t>(i - 1));
        }
    }

    void consume(const Json &frame, const Json &scene) {
        const auto epoch = frame.value("visitEpoch", std::string{});
        if (!epoch.empty() && epoch != visitEpoch_) {
            resetSession();
            visitEpoch_ = epoch;
        }
        updateSpatialGains(frame);
        pump();
        if (frame.contains("audioEvents") && frame.at("audioEvents").is_array()) {
            for (const auto &event : frame.at("audioEvents")) {
                if (!event.is_object())
                    continue;
                const auto sequence = event.value("seq", uint64_t{});
                if (sequence <= lastSequence_)
                    continue;
                lastSequence_ = sequence;
                const auto type = event.value("type", std::string{});
                if (type == "stop") {
                    stop();
                    continue;
                }
                if (type != "play")
                    continue;
                const auto assetID = event.value("assetId", std::string{});
                const auto asset = findAudioAsset(scene, assetID);
                if (!asset)
                    continue;
                const auto encoded = asset->value("audioWav", std::string{});
                const auto busName = event.contains("bus") && event["bus"].is_string()
                    ? event["bus"].get<std::string>() : std::string{};
                const auto sourceActorId = event.contains("sourceActorId") && event["sourceActorId"].is_string()
                    ? event["sourceActorId"].get<std::string>() : std::string{};
                const auto bus = busName == "music"
                    ? vibeaudio::Bus::Music : vibeaudio::Bus::Effects;
                play(assetID, encoded, event.value("loop", false), bus,
                     sourceActorId, frame);
            }
        }
        if (frame.contains("status") && frame.at("status").is_object() &&
            frame.at("status").value("mode", std::string{}) != "play")
            stop();
        pump();
    }

  private:
    static bool position(const Json &value, std::array<float, 3> &out) {
        if (!value.is_array() || value.size() != out.size()) return false;
        for (size_t i = 0; i < out.size(); ++i) {
            if (!value[i].is_number()) return false;
            const double coordinate = value[i].get<double>();
            if (!std::isfinite(coordinate) || coordinate < -1.0e6 || coordinate > 1.0e6) return false;
            out[i] = static_cast<float>(coordinate);
        }
        return true;
    }

    static bool actorPosition(const Json &frame, const std::string &actorID, std::array<float, 3> &out) {
        if (actorID.empty() || !frame.contains("poses") || !frame.at("poses").is_array()) return false;
        for (const auto &pose : frame.at("poses")) {
            if (pose.is_object() && pose.contains("id") && pose.at("id").is_string() &&
                pose.at("id").get<std::string>() == actorID &&
                position(pose.value("p", Json{}), out)) return true;
        }
        return false;
    }

    static bool listenerPosition(const Json &frame, std::array<float, 3> &out) {
        if (frame.contains("camera") && frame.at("camera").is_object()) {
            const auto &camera = frame.at("camera");
            if (position(camera.value("focus", Json{}), out)) return true;
            if (camera.contains("controller") && camera.at("controller").is_object() &&
                actorPosition(frame, camera.at("controller").value("actorId", std::string{}), out)) return true;
        }
        out = {0.0f, 0.0f, 0.0f};
        return true;
    }

    static float spatialGain(Playback &playback, const Json &frame) {
        if (playback.bus != vibeaudio::Bus::Effects || playback.sourceActorId.empty()) return 1.0f;
        std::array<float, 3> listener{}, source{};
        if (actorPosition(frame, playback.sourceActorId, source)) {
            playback.sourcePosition = source;
            playback.hasSourcePosition = true;
        }
        if (!playback.hasSourcePosition || !listenerPosition(frame, listener)) return 1.0f;
        return vibeaudio::distanceGain(listener, playback.sourcePosition);
    }

    void updateOutputGain(Playback &playback) {
        playback.outputGain = vibeaudio::effectiveGain(settings_, playback.bus, false) * playback.spatialGain;
    }

    void updateSpatialGains(const Json &frame) {
        for (auto &playback : playbacks_) {
            playback->spatialGain = spatialGain(*playback, frame);
            updateOutputGain(*playback);
        }
    }

    static bool decodeBase64(const std::string &encoded, std::vector<uint8_t> &decoded) {
        if (encoded.empty() || encoded.size() % 4 != 0 || encoded.size() > ((maxWavBytes + 2) / 3) * 4)
            return false;
        auto value = [](unsigned char c) -> int {
            if (c >= 'A' && c <= 'Z') return c - 'A';
            if (c >= 'a' && c <= 'z') return c - 'a' + 26;
            if (c >= '0' && c <= '9') return c - '0' + 52;
            if (c == '+') return 62;
            if (c == '/') return 63;
            return -1;
        };
        decoded.clear();
        decoded.reserve((encoded.size() / 4) * 3);
        for (size_t i = 0; i < encoded.size(); i += 4) {
            const bool last = i + 4 == encoded.size();
            const int a = value(static_cast<unsigned char>(encoded[i]));
            const int b = value(static_cast<unsigned char>(encoded[i + 1]));
            const int c = encoded[i + 2] == '=' ? -2 : value(static_cast<unsigned char>(encoded[i + 2]));
            const int d = encoded[i + 3] == '=' ? -2 : value(static_cast<unsigned char>(encoded[i + 3]));
            if (a < 0 || b < 0 || c == -1 || d == -1 || (!last && (c == -2 || d == -2)) ||
                (c == -2 && d != -2))
                return false;
            decoded.push_back(static_cast<uint8_t>((a << 2) | (b >> 4)));
            if (c != -2) {
                decoded.push_back(static_cast<uint8_t>((b << 4) | (c >> 2)));
                if (d != -2)
                    decoded.push_back(static_cast<uint8_t>((c << 6) | d));
            }
        }
        return !decoded.empty() && decoded.size() <= maxWavBytes;
    }

    static const Json *findAudioAsset(const Json &scene, const std::string &id) {
        if (!scene.is_object() || !scene.contains("assets") || !scene.at("assets").is_array())
            return nullptr;
        for (const auto &asset : scene.at("assets"))
            if (asset.is_object() && asset.value("id", std::string{}) == id && asset.value("kind", std::string{}) == "audio")
                return &asset;
        return nullptr;
    }

    std::shared_ptr<std::vector<uint8_t>> audioBytes(const std::string &assetID, const std::string &encoded) {
        const auto cached = audioCache_.find(assetID);
        if (cached != audioCache_.end())
            return cached->second;
        auto bytes = std::make_shared<std::vector<uint8_t>>();
        if (!decodeBase64(encoded, *bytes))
            return {};
        audioCache_.emplace(assetID, bytes);
        return bytes;
    }

    bool queueChunk(Playback &playback, OutputBuffer &buffer) {
        if (!playback.output || playback.endQueued || buffer.queued)
            return false;
        size_t written = 0;
        if (!playback.stream->readNext(buffer.bytes.data(), playback.chunkBytes, playback.loop, written)) {
            playback.endQueued = true;
            return false;
        }
        if (!vibeaudio::scalePCM(buffer.bytes.data(), written, playback.channels,
                                 playback.bitsPerSample, playback.outputGain)) {
            playback.endQueued = true;
            return false;
        }
        if (!playback.loop && playback.stream->finished())
            playback.endQueued = true;

        buffer.header = {};
        buffer.header.lpData = reinterpret_cast<LPSTR>(buffer.bytes.data());
        buffer.header.dwBufferLength = static_cast<DWORD>(written);
        buffer.header.dwUser = reinterpret_cast<DWORD_PTR>(&buffer);
        if (waveOutPrepareHeader(playback.output, &buffer.header, sizeof(buffer.header)) != MMSYSERR_NOERROR) {
            playback.endQueued = true;
            playback.outputSubmissionFailed = true;
            return false;
        }
        buffer.prepared = true;
        if (waveOutWrite(playback.output, &buffer.header, sizeof(buffer.header)) != MMSYSERR_NOERROR) {
            playback.endQueued = true;
            playback.outputSubmissionFailed = true;
            if (waveOutUnprepareHeader(playback.output, &buffer.header, sizeof(buffer.header)) == MMSYSERR_NOERROR) {
                buffer.prepared = false;
                buffer.header = {};
            } else {
                buffer.queued = (buffer.header.dwFlags & WHDR_INQUEUE) != 0;
            }
            return false;
        }
        buffer.queued = true;
        buffer.sequence = ++playback.nextBufferSequence;
        buffer.endFrame = playback.stream->framePosition();
        return true;
    }

    void play(const std::string &assetID, const std::string &encoded, bool loop,
              vibeaudio::Bus bus, std::string sourceActorId, const Json &frame) {
        pump();
        while (playbacks_.size() >= 8)
            if (!stopOldest())
                return;
        auto wav = audioBytes(assetID, encoded);
        if (!wav)
            return;
        vibeaudio::PCMView view{};
        if (!vibeaudio::inspectPCM(wav->data(), wav->size(), view))
            return;

        auto playback = std::make_unique<Playback>();
        playback->wav = std::move(wav);
        playback->stream = std::make_unique<vibeaudio::PCMStream>(playback->wav->data(), playback->wav->size(), view);
        playback->bus = bus;
        playback->sourceActorId = std::move(sourceActorId);
        playback->channels = view.channels;
        playback->bitsPerSample = view.bitsPerSample;
        playback->chunkBytes = vibeaudio::bufferChunkBytes(view.sampleRate, view.bytesPerFrame);
        if (!playback->chunkBytes) return;
        playback->loop = loop;
        playback->spatialGain = spatialGain(*playback, frame);
        updateOutputGain(*playback);
        playback->format.wFormatTag = WAVE_FORMAT_PCM;
        playback->format.nChannels = view.channels;
        playback->format.nSamplesPerSec = view.sampleRate;
        playback->format.nBlockAlign = view.bytesPerFrame;
        playback->format.wBitsPerSample = view.bitsPerSample;
        playback->format.nAvgBytesPerSec = view.sampleRate * view.bytesPerFrame;

        if (!openOutput(*playback))
            return;
        playbacks_.push_back(std::move(playback));
        auto &active = *playbacks_.back();
        for (auto &buffer : active.buffers)
            queueChunk(active, buffer);
        if (paused_ && active.output)
            waveOutPause(active.output);
        if (active.endQueued && !hasQueuedBuffers(active))
            removeFinished(playbacks_.size() - 1);
    }

    static bool hasQueuedBuffers(const Playback &playback) {
        for (const auto &buffer : playback.buffers)
            if (buffer.queued)
                return true;
        return false;
    }

    void pump() {
        for (size_t i = playbacks_.size(); i > 0; --i) {
            auto &playback = *playbacks_[i - 1];
            if (playback.awaitingOutputDevice && GetTickCount64() >= playback.routeRetryAtTick) {
                playback.awaitingOutputDevice = false;
                playback.routeRecoveryPending = true;
            }
            if (playback.routeRecoveryPending) {
                if (GetTickCount64() < playback.routeRetryAtTick) continue;
                if (!recoverOutputRoute(playback)) continue;
                if (playback.awaitingOutputDevice) continue;
            }
            if (playback.awaitingOutputDevice) continue;
            for (auto &buffer : playback.buffers) {
                if (buffer.queued && (buffer.header.dwFlags & WHDR_DONE)) {
                    recordCompletedBuffer(playback, buffer);
                    if (buffer.prepared &&
                        waveOutUnprepareHeader(playback.output, &buffer.header, sizeof(buffer.header)) != MMSYSERR_NOERROR) {
                        playback.endQueued = true;
                        continue;
                    }
                    buffer.prepared = false;
                    buffer.queued = false;
                    buffer.header = {};
                }
                if (!buffer.queued && !playback.endQueued)
                    queueChunk(playback, buffer);
            }
            if (playback.endQueued && !hasQueuedBuffers(playback))
                removeFinished(i - 1);
        }
    }

    bool stopPlayback(Playback &playback) {
        if (!playback.output)
            return true;
        playback.endQueued = true;
        const MMRESULT resetResult = waveOutReset(playback.output);
        if (playback.routeRecoveryPending && resetResult == MMSYSERR_NOERROR)
            playback.recoveryResetSucceeded = true;
        if (resetResult != MMSYSERR_NOERROR) {
            for (const auto &buffer : playback.buffers)
                if (buffer.queued && !(buffer.header.dwFlags & WHDR_DONE))
                    return false;
        }
        for (auto &buffer : playback.buffers) {
            if (buffer.queued && !(buffer.header.dwFlags & WHDR_DONE))
                return false;
            if (buffer.prepared &&
                waveOutUnprepareHeader(playback.output, &buffer.header, sizeof(buffer.header)) != MMSYSERR_NOERROR)
                return false;
            buffer.prepared = false;
            buffer.queued = false;
            buffer.header = {};
        }
        if (waveOutClose(playback.output) != MMSYSERR_NOERROR)
            return false;
        playback.output = nullptr;
        return true;
    }

    static bool openOutput(Playback &playback) {
        if (waveOutOpen(&playback.output, WAVE_MAPPER, &playback.format, 0, 0, CALLBACK_NULL) == MMSYSERR_NOERROR)
            return true;
        playback.output = nullptr;
        return false;
    }

    bool recoverOutputRoute(Playback &playback) {
        if (!playback.recoveryResetSucceeded) {
            recordCompletedBuffers(playback);
        }
        playback.endQueued = true;
        if (!stopPlayback(playback)) {
            scheduleOutputRetry(playback);
            return false;
        }
        playback.routeRecoveryPending = false;
        playback.recoveryResetSucceeded = false;
        if (playback.awaitingOutputDevice) return true;
        vibeaudio::PCMView view{};
        if (!vibeaudio::inspectPCM(playback.wav->data(), playback.wav->size(), view)) return true;
        const size_t totalFrames = view.dataBytes / view.bytesPerFrame;
        if (!totalFrames || (!playback.loop && playback.completedFrame >= totalFrames)) return true;
        playback.stream = std::make_unique<vibeaudio::PCMStream>(playback.wav->data(), playback.wav->size(), view);
        const size_t resumeFrame = playback.loop ? playback.completedFrame % totalFrames : playback.completedFrame;
        if (!playback.stream->seekFrame(resumeFrame)) return true;
        playback.endQueued = false;
        if (!openOutput(playback)) {
            scheduleOutputRetry(playback);
            return true;
        }
        playback.recoveryResetSucceeded = false;
        playback.outputSubmissionFailed = false;
        for (auto &buffer : playback.buffers) queueChunk(playback, buffer);
        if (playback.outputSubmissionFailed) {
            recordCompletedBuffers(playback);
            playback.endQueued = true;
            playback.routeRecoveryPending = true;
            playback.recoveryResetSucceeded = false;
            playback.awaitingOutputDevice = true;
            if (!stopPlayback(playback)) {
                scheduleOutputRetry(playback);
                return false;
            }
            playback.routeRecoveryPending = false;
            playback.recoveryResetSucceeded = false;
            scheduleOutputRetry(playback);
            return true;
        }
        playback.routeRetryAtTick = 0;
        playback.routeRetryDelayMs = 100;
        if (paused_ && playback.output) waveOutPause(playback.output);
        return true;
    }

    static void scheduleOutputRetry(Playback &playback) {
        playback.awaitingOutputDevice = true;
        const DWORD delay = playback.routeRetryDelayMs;
        playback.routeRetryAtTick = GetTickCount64() + delay;
        playback.routeRetryDelayMs = delay >= 2500 ? 5000 : delay * 2;
    }

    static void recordCompletedBuffer(Playback &playback, const OutputBuffer &buffer) {
        if (buffer.sequence > playback.completedSequence) {
            playback.completedSequence = buffer.sequence;
            playback.completedFrame = buffer.endFrame;
        }
    }

    static void recordCompletedBuffers(Playback &playback) {
        for (const auto &buffer : playback.buffers)
            if (buffer.queued && (buffer.header.dwFlags & WHDR_DONE))
                recordCompletedBuffer(playback, buffer);
    }

    bool removeFinished(size_t index) {
        if (index >= playbacks_.size())
            return false;
        if (!stopPlayback(*playbacks_[index]))
            return false;
        playbacks_.erase(playbacks_.begin() + static_cast<ptrdiff_t>(index));
        return true;
    }

    bool stopOldest() {
        if (playbacks_.empty())
            return true;
        playbacks_.front()->endQueued = true;
        return removeFinished(0);
    }

    std::vector<std::unique_ptr<Playback>> playbacks_;
    std::unordered_map<std::string, std::shared_ptr<std::vector<uint8_t>>> audioCache_;
    std::string visitEpoch_;
    uint64_t lastSequence_{};
    bool paused_{};
    vibeaudio::MixSettings settings_{};
    IMMDeviceEnumerator *enumerator_{};
    OutputDeviceNotifications *notificationClient_{};
    bool comUninitializeRequired_{};
};
} // namespace runtimeaudio
