#pragma once

#include <algorithm>
#include <cstddef>
#include <cstdint>
#include <cstring>

namespace vibeaudio {

constexpr size_t maxWavBytes = 8u * 1024u * 1024u;

struct PCMView {
    uint16_t channels{};
    uint32_t sampleRate{};
    uint16_t bitsPerSample{};
    uint16_t bytesPerFrame{};
    size_t dataOffset{};
    size_t dataBytes{};
};

inline uint16_t read16(const uint8_t *bytes) {
    return static_cast<uint16_t>(bytes[0] | (uint16_t(bytes[1]) << 8));
}

inline uint32_t read32(const uint8_t *bytes) {
    return uint32_t(bytes[0]) | (uint32_t(bytes[1]) << 8) |
           (uint32_t(bytes[2]) << 16) | (uint32_t(bytes[3]) << 24);
}

inline bool inspectPCM(const uint8_t *wav, size_t size, PCMView &view) {
    if (!wav || size < 44 || size > maxWavBytes || std::memcmp(wav, "RIFF", 4) ||
        std::memcmp(wav + 8, "WAVE", 4) || read32(wav + 4) != size - 8)
        return false;

    bool hasFormat = false;
    bool hasData = false;
    uint16_t formatTag = 0;
    uint32_t byteRate = 0;
    uint16_t blockAlign = 0;
    size_t offset = 12;
    while (offset < size) {
        if (size - offset < 8)
            return false;
        const size_t chunkBytes = static_cast<size_t>(read32(wav + offset + 4));
        const size_t body = offset + 8;
        if (chunkBytes > size - body)
            return false;
        if (!std::memcmp(wav + offset, "fmt ", 4)) {
            if (hasFormat || chunkBytes < 16)
                return false;
            formatTag = read16(wav + body);
            view.channels = read16(wav + body + 2);
            view.sampleRate = read32(wav + body + 4);
            byteRate = read32(wav + body + 8);
            blockAlign = read16(wav + body + 12);
            view.bitsPerSample = read16(wav + body + 14);
            if (chunkBytes != 16 &&
                (chunkBytes < 18 || read16(wav + body + 16) != chunkBytes - 18))
                return false;
            hasFormat = true;
        } else if (!std::memcmp(wav + offset, "data", 4)) {
            if (hasData || chunkBytes == 0)
                return false;
            view.dataOffset = body;
            view.dataBytes = chunkBytes;
            hasData = true;
        }

        const size_t padded = chunkBytes + (chunkBytes & 1u);
        if (padded > size - body)
            return false;
        offset = body + padded;
    }
    if (!hasFormat || !hasData || formatTag != 1 || view.channels < 1 || view.channels > 2 ||
        view.sampleRate < 8000 || view.sampleRate > 48000 ||
        (view.bitsPerSample != 8 && view.bitsPerSample != 16))
        return false;

    const uint16_t expectedAlign = static_cast<uint16_t>(view.channels * (view.bitsPerSample / 8));
    if (blockAlign != expectedAlign || byteRate != view.sampleRate * expectedAlign ||
        view.dataBytes % expectedAlign != 0)
        return false;
    view.bytesPerFrame = expectedAlign;
    return true;
}

class PCMStream {
  public:
    PCMStream(const uint8_t *wav, size_t size, const PCMView &view)
        : wav_(wav), view_(view),
          valid_(wav && view.dataOffset <= size && view.dataBytes <= size - view.dataOffset &&
                 view.bytesPerFrame != 0 && view.dataBytes % view.bytesPerFrame == 0) {}

    bool readNext(uint8_t *output, size_t capacity, bool loop, size_t &written) {
        written = 0;
        if (!valid_ || !output || capacity < view_.bytesPerFrame)
            return false;
        const size_t limit = capacity - capacity % view_.bytesPerFrame;
        while (written < limit) {
            const size_t remaining = view_.dataBytes - position_;
            if (remaining == 0) {
                if (!loop)
                    break;
                position_ = 0;
                continue;
            }
            const size_t requested = limit - written;
            size_t count = std::min(requested, remaining);
            count -= count % view_.bytesPerFrame;
            if (count == 0)
                break;
            std::memcpy(output + written, wav_ + view_.dataOffset + position_, count);
            position_ += count;
            written += count;
        }
        return written > 0;
    }

    bool finished() const { return position_ >= view_.dataBytes; }
    size_t position() const { return position_; }
    size_t frameCount() const { return view_.bytesPerFrame ? view_.dataBytes / view_.bytesPerFrame : 0; }
    size_t framePosition() const { return view_.bytesPerFrame ? position_ / view_.bytesPerFrame : 0; }

    bool seekFrame(size_t frame) {
        const size_t frames = frameCount();
        if (!valid_ || frame > frames)
            return false;
        position_ = frame * view_.bytesPerFrame;
        return true;
    }

  private:
    const uint8_t *wav_{};
    PCMView view_{};
    size_t position_{};
    bool valid_{};
};

} // namespace vibeaudio
