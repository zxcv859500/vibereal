#pragma once

#include "../shared/pcm_audio_stream.hpp"
#include <array>
#include <cstddef>
#include <cstdint>
#include <memory>
#include <mmsystem.h>
#include <string>
#include <unordered_map>
#include <vector>
#include <nlohmann/json.hpp>

namespace runtimeaudio {
using Json = nlohmann::json;
constexpr size_t maxWavBytes = vibeaudio::maxWavBytes;
constexpr size_t outputChunkBytes = 64u * 1024u;
constexpr size_t outputBuffersPerVoice = 3;

struct OutputBuffer {
    WAVEHDR header{};
    std::array<uint8_t, outputChunkBytes> bytes{};
    bool prepared{};
    bool queued{};
};

struct Playback {
    HWAVEOUT output{};
    std::shared_ptr<std::vector<uint8_t>> wav;
    std::unique_ptr<vibeaudio::PCMStream> stream;
    bool loop{};
    bool endQueued{};
    std::array<OutputBuffer, outputBuffersPerVoice> buffers;
};

class Player {
  public:
    ~Player() {
        stop();
        // A driver that refuses to release a handle must not outlive its WAVEHDR memory.
        for (auto &playback : playbacks_)
            if (playback->output)
                playback.release();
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
                play(assetID, encoded, event.value("loop", false));
            }
        }
        if (frame.contains("status") && frame.at("status").is_object() &&
            frame.at("status").value("mode", std::string{}) != "play")
            stop();
        pump();
    }

  private:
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
        if (!playback.stream->readNext(buffer.bytes.data(), buffer.bytes.size(), playback.loop, written)) {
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
            return false;
        }
        buffer.prepared = true;
        if (waveOutWrite(playback.output, &buffer.header, sizeof(buffer.header)) != MMSYSERR_NOERROR) {
            playback.endQueued = true;
            if (waveOutUnprepareHeader(playback.output, &buffer.header, sizeof(buffer.header)) == MMSYSERR_NOERROR) {
                buffer.prepared = false;
                buffer.header = {};
            } else {
                buffer.queued = (buffer.header.dwFlags & WHDR_INQUEUE) != 0;
            }
            return false;
        }
        buffer.queued = true;
        return true;
    }

    void play(const std::string &assetID, const std::string &encoded, bool loop) {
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
        playback->loop = loop;
        WAVEFORMATEX format{};
        format.wFormatTag = WAVE_FORMAT_PCM;
        format.nChannels = view.channels;
        format.nSamplesPerSec = view.sampleRate;
        format.nBlockAlign = view.bytesPerFrame;
        format.wBitsPerSample = view.bitsPerSample;
        format.nAvgBytesPerSec = view.sampleRate * view.bytesPerFrame;

        if (waveOutOpen(&playback->output, WAVE_MAPPER, &format, 0, 0, CALLBACK_NULL) != MMSYSERR_NOERROR)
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
            for (auto &buffer : playback.buffers) {
                if (buffer.queued && (buffer.header.dwFlags & WHDR_DONE)) {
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
};
} // namespace runtimeaudio
