#pragma once

#include <atomic>
#include <cstdint>
#include <cstring>
#include <memory>
#include <mmsystem.h>
#include <string>
#include <vector>
#include <nlohmann/json.hpp>

namespace runtimeaudio {
using Json = nlohmann::json;
constexpr size_t maxWavBytes = 8u * 1024u * 1024u;

struct Playback {
    HWAVEOUT output{};
    std::vector<uint8_t> wav;
    WAVEHDR header{};
    bool loop{};
    std::atomic_bool completed{false};
};

class Player {
  public:
    ~Player() { stop(); }

    void resetSession() {
        stop();
        visitEpoch_.clear();
        lastSequence_ = 0;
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
        for (const auto &playback : playbacks_) {
            if (!playback->output)
                continue;
            waveOutReset(playback->output);
            if (playback->header.dwFlags & WHDR_PREPARED)
                waveOutUnprepareHeader(playback->output, &playback->header, sizeof(playback->header));
            waveOutClose(playback->output);
            playback->output = nullptr;
        }
        playbacks_.clear();
    }

    void consume(const Json &frame, const Json &scene) {
        const auto epoch = frame.value("visitEpoch", std::string{});
        if (!epoch.empty() && epoch != visitEpoch_) {
            resetSession();
            visitEpoch_ = epoch;
        }
        if (!frame.contains("audioEvents") || !frame.at("audioEvents").is_array())
            return;
        cleanupCompleted();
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
            play(encoded, event.value("loop", false));
        }
        if (frame.contains("status") && frame.at("status").is_object() && frame.at("status").value("mode", std::string{}) != "play")
            stop();
    }

  private:
    static void CALLBACK onMessage(HWAVEOUT, UINT message, DWORD_PTR instance, DWORD_PTR, DWORD_PTR) {
        if (message == WOM_DONE && instance)
            reinterpret_cast<Playback *>(instance)->completed.store(true, std::memory_order_release);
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
            if (a < 0 || b < 0 || c == -1 || d == -1 || (!last && (c == -2 || d == -2)) || c == -2 && d != -2)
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

    static uint16_t read16(const uint8_t *p) { return static_cast<uint16_t>(p[0] | (uint16_t(p[1]) << 8)); }
    static uint32_t read32(const uint8_t *p) { return uint32_t(p[0]) | (uint32_t(p[1]) << 8) | (uint32_t(p[2]) << 16) | (uint32_t(p[3]) << 24); }

    static bool parseWave(const std::vector<uint8_t> &wav, WAVEFORMATEX &format, size_t &dataOffset, size_t &dataBytes) {
        if (wav.size() < 44 || std::memcmp(wav.data(), "RIFF", 4) || std::memcmp(wav.data() + 8, "WAVE", 4) || read32(wav.data() + 4) != wav.size() - 8)
            return false;
        bool hasFormat = false, hasData = false;
        size_t at = 12;
        while (at + 8 <= wav.size()) {
            const auto chunkBytes = static_cast<size_t>(read32(wav.data() + at + 4));
            const size_t body = at + 8;
            if (chunkBytes > wav.size() - body)
                return false;
            if (!std::memcmp(wav.data() + at, "fmt ", 4)) {
                if (chunkBytes < 16 || hasFormat)
                    return false;
                format = {};
                format.wFormatTag = read16(wav.data() + body);
                format.nChannels = read16(wav.data() + body + 2);
                format.nSamplesPerSec = read32(wav.data() + body + 4);
                format.nAvgBytesPerSec = read32(wav.data() + body + 8);
                format.nBlockAlign = read16(wav.data() + body + 12);
                format.wBitsPerSample = read16(wav.data() + body + 14);
                hasFormat = true;
            } else if (!std::memcmp(wav.data() + at, "data", 4)) {
                if (hasData || chunkBytes == 0)
                    return false;
                dataOffset = body;
                dataBytes = chunkBytes;
                hasData = true;
            }
            const size_t padded = chunkBytes + (chunkBytes & 1u);
            if (padded > wav.size() - body)
                return false;
            at = body + padded;
        }
        if (at != wav.size() || !hasFormat || !hasData || format.wFormatTag != WAVE_FORMAT_PCM ||
            format.nChannels < 1 || format.nChannels > 2 || format.nSamplesPerSec < 8000 || format.nSamplesPerSec > 48000 ||
            (format.wBitsPerSample != 8 && format.wBitsPerSample != 16))
            return false;
        const auto expectedAlign = static_cast<uint16_t>(format.nChannels * (format.wBitsPerSample / 8));
        return format.nBlockAlign == expectedAlign && format.nAvgBytesPerSec == format.nSamplesPerSec * expectedAlign && dataBytes % expectedAlign == 0;
    }

    static const Json *findAudioAsset(const Json &scene, const std::string &id) {
        if (!scene.is_object() || !scene.contains("assets") || !scene.at("assets").is_array())
            return nullptr;
        for (const auto &asset : scene.at("assets"))
            if (asset.is_object() && asset.value("id", std::string{}) == id && asset.value("kind", std::string{}) == "audio")
                return &asset;
        return nullptr;
    }

    void play(const std::string &encoded, bool loop) {
        cleanupCompleted();
        while (playbacks_.size() >= 8) {
            stopOldest();
        }
        auto playback = std::make_unique<Playback>();
        playback->loop = loop;
        WAVEFORMATEX format{};
        size_t dataOffset = 0, dataBytes = 0;
        if (!decodeBase64(encoded, playback->wav) || !parseWave(playback->wav, format, dataOffset, dataBytes))
            return;
        auto *raw = playback.get();
        if (waveOutOpen(&raw->output, WAVE_MAPPER, &format, reinterpret_cast<DWORD_PTR>(&onMessage), reinterpret_cast<DWORD_PTR>(raw), CALLBACK_FUNCTION) != MMSYSERR_NOERROR)
            return;
        raw->header = {};
        raw->header.lpData = reinterpret_cast<LPSTR>(raw->wav.data() + dataOffset);
        raw->header.dwBufferLength = static_cast<DWORD>(dataBytes);
        if (loop) {
            raw->header.dwFlags = WHDR_BEGINLOOP | WHDR_ENDLOOP;
            raw->header.dwLoops = 0xffffffffu;
        }
        if (waveOutPrepareHeader(raw->output, &raw->header, sizeof(raw->header)) != MMSYSERR_NOERROR ||
            waveOutWrite(raw->output, &raw->header, sizeof(raw->header)) != MMSYSERR_NOERROR) {
            waveOutReset(raw->output);
            if (raw->header.dwFlags & WHDR_PREPARED)
                waveOutUnprepareHeader(raw->output, &raw->header, sizeof(raw->header));
            waveOutClose(raw->output);
            raw->output = nullptr;
            return;
        }
        if (paused_)
            waveOutPause(raw->output);
        playbacks_.push_back(std::move(playback));
    }

    void stopOldest() {
        if (playbacks_.empty())
            return;
        auto playback = std::move(playbacks_.front());
        playbacks_.erase(playbacks_.begin());
        waveOutReset(playback->output);
        if (playback->header.dwFlags & WHDR_PREPARED)
            waveOutUnprepareHeader(playback->output, &playback->header, sizeof(playback->header));
        waveOutClose(playback->output);
    }

    void cleanupCompleted() {
        for (size_t i = playbacks_.size(); i > 0; --i) {
            if (!playbacks_[i - 1]->completed.load(std::memory_order_acquire))
                continue;
            auto playback = std::move(playbacks_[i - 1]);
            playbacks_.erase(playbacks_.begin() + static_cast<ptrdiff_t>(i - 1));
            waveOutUnprepareHeader(playback->output, &playback->header, sizeof(playback->header));
            waveOutClose(playback->output);
        }
    }

    std::vector<std::unique_ptr<Playback>> playbacks_;
    std::string visitEpoch_;
    uint64_t lastSequence_{};
    bool paused_{};
};
} // namespace runtimeaudio
