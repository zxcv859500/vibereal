#pragma once

#include <algorithm>
#include <array>
#include <cmath>
#include <cstddef>
#include <cstdint>

namespace vibeaudio {

constexpr int defaultBusVolume = 100;
constexpr float spatialMaxDistance = 24.0f;
constexpr size_t targetOutputChunkMs = 32u;
constexpr size_t maxOutputChunkBytes = 8u * 1024u;

enum class Bus { Effects, Music };

struct MixSettings {
    int music{defaultBusVolume};
    int effects{defaultBusVolume};
};

inline bool validVolume(int value) { return value >= 0 && value <= 100; }

inline int busVolume(const MixSettings &settings, Bus bus) {
    const int value = bus == Bus::Music ? settings.music : settings.effects;
    return validVolume(value) ? value : defaultBusVolume;
}

inline size_t bufferChunkBytes(uint32_t sampleRate, uint16_t bytesPerFrame) {
    if (sampleRate < 8000 || sampleRate > 48000 ||
        (bytesPerFrame != 1 && bytesPerFrame != 2 && bytesPerFrame != 4))
        return 0;
    size_t bytes = static_cast<size_t>(sampleRate) * bytesPerFrame * targetOutputChunkMs / 1000;
    bytes -= bytes % bytesPerFrame;
    return std::clamp(bytes, static_cast<size_t>(bytesPerFrame), maxOutputChunkBytes);
}

// Match the standalone HTML player's Web Audio linear distance model: full
// volume through one scene unit, then attenuation to silence at 24 units.
inline float distanceGain(const std::array<float, 3> &listener,
                          const std::array<float, 3> &source) {
    float squared = 0.0f;
    for (size_t axis = 0; axis < listener.size(); ++axis) {
        if (!std::isfinite(listener[axis]) || !std::isfinite(source[axis]))
            return 1.0f;
        const float difference = source[axis] - listener[axis];
        squared += difference * difference;
    }
    const float distance = std::sqrt(squared);
    if (distance <= 1.0f) return 1.0f;
    if (distance >= spatialMaxDistance) return 0.0f;
    return (spatialMaxDistance - distance) / (spatialMaxDistance - 1.0f);
}

inline float effectiveGain(const MixSettings &settings, Bus bus, bool hasSpatialSource,
                           const std::array<float, 3> &listener = {},
                           const std::array<float, 3> &source = {}) {
    const float volume = static_cast<float>(busVolume(settings, bus)) / 100.0f;
    return volume * (bus == Bus::Effects && hasSpatialSource ? distanceGain(listener, source) : 1.0f);
}

// Apply a scalar gain to little-endian PCM in place. WAV PCM uses unsigned
// 8-bit samples and signed 16-bit samples; frame shape is checked so malformed
// lengths cannot cause an over-read at a mixer boundary.
inline bool scalePCM(uint8_t *samples, size_t bytes, uint16_t channels,
                     uint16_t bitsPerSample, float gain) {
    if (!samples || (channels != 1 && channels != 2) ||
        (bitsPerSample != 8 && bitsPerSample != 16) || !std::isfinite(gain) ||
        gain < 0.0f || gain > 1.0f)
        return false;
    const size_t bytesPerFrame = channels * (bitsPerSample / 8);
    if (bytes == 0 || bytes % bytesPerFrame != 0) return false;
    if (gain == 1.0f) return true;

    if (bitsPerSample == 8) {
        for (size_t i = 0; i < bytes; ++i) {
            const int centered = static_cast<int>(samples[i]) - 128;
            const int scaled = static_cast<int>(std::lround(centered * gain)) + 128;
            samples[i] = static_cast<uint8_t>(std::clamp(scaled, 0, 255));
        }
        return true;
    }
    for (size_t i = 0; i < bytes; i += 2) {
        const uint16_t raw = static_cast<uint16_t>(samples[i]) |
                             (static_cast<uint16_t>(samples[i + 1]) << 8);
        const int32_t input = raw >= 0x8000u ? static_cast<int32_t>(raw) - 0x10000 : static_cast<int32_t>(raw);
        const long scaled = std::lround(static_cast<double>(input) * gain);
        const int16_t output = static_cast<int16_t>(std::clamp<long>(scaled, -32768, 32767));
        const uint16_t encoded = static_cast<uint16_t>(output);
        samples[i] = static_cast<uint8_t>(encoded & 0xff);
        samples[i + 1] = static_cast<uint8_t>(encoded >> 8);
    }
    return true;
}

} // namespace vibeaudio
