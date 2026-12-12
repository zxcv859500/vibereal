#include "../native/desktop/shared/audio_mixer.hpp"

#include <array>
#include <cmath>
#include <cstdlib>
#include <iostream>
#include <string>

static void require(bool condition, const std::string &message) {
    if (!condition) {
        std::cerr << message << '\n';
        std::exit(1);
    }
}

int main() {
    using namespace vibeaudio;
    MixSettings settings{35, 80};
    require(validVolume(0) && validVolume(100) && !validVolume(-1) && !validVolume(101),
            "volume settings must stay within 0..100");
    require(std::abs(effectiveGain(settings, Bus::Music, true, {}, {23, 0, 0}) - .35f) < 1e-6f,
            "music volume must ignore the source position");
    require(std::abs(effectiveGain(settings, Bus::Effects, false, {}, {23, 0, 0}) - .8f) < 1e-6f,
            "effects without a source actor must remain non-spatial");
    require(std::abs(distanceGain({0, 0, 0}, {1, 0, 0}) - 1.0f) < 1e-6f,
            "sound must remain full through one scene unit");
    require(std::abs(distanceGain({0, 0, 0}, {12.5f, 0, 0}) - .5f) < 1e-6f,
            "spatial attenuation must be linear");
    require(distanceGain({0, 0, 0}, {24, 0, 0}) == 0.0f &&
            distanceGain({0, 0, 0}, {30, 0, 0}) == 0.0f,
            "sound must be silent at and beyond 24 scene units");
    require(effectiveGain(settings, Bus::Effects, true, {0, 0, 0}, {12.5f, 0, 0}) == .4f,
            "bus and spatial gains must multiply");
    require(distanceGain({NAN, 0, 0}, {12, 0, 0}) == 1.0f,
            "invalid spatial coordinates must not mute a sound");
    require(bufferChunkBytes(48000, 4) == 6144 && bufferChunkBytes(48000, 4) % 4 == 0,
            "high-rate stereo chunks must preserve frame alignment at the target duration");
    require(bufferChunkBytes(8000, 1) == 256 && bufferChunkBytes(8000, 1) <= maxOutputChunkBytes,
            "low-rate mono chunks must preserve a bounded time-based queue depth");
    require(bufferChunkBytes(0, 1) == 0 && bufferChunkBytes(48000, 3) == 0,
            "invalid output formats must not create buffer sizes");

    std::array<uint8_t, 4> pcm8{0, 64, 192, 255};
    require(scalePCM(pcm8.data(), pcm8.size(), 1, 8, .5f), "valid unsigned 8-bit PCM was rejected");
    require(pcm8 == std::array<uint8_t, 4>{64, 96, 160, 192},
            "8-bit gain must scale around the unsigned silence midpoint");
    std::array<uint8_t, 8> pcm16{0x00, 0x80, 0xF0, 0xD8, 0x00, 0x00, 0x10, 0x27};
    require(scalePCM(pcm16.data(), pcm16.size(), 2, 16, .5f), "valid signed 16-bit PCM was rejected");
    require(pcm16 == std::array<uint8_t, 8>{0x00, 0xC0, 0x78, 0xEC, 0x00, 0x00, 0x88, 0x13},
            "16-bit gain must preserve sign, frame shape, and little-endian samples");
    std::array<uint8_t, 2> silence{0x00, 0x80};
    require(scalePCM(silence.data(), silence.size(), 1, 16, 0.0f) && silence == std::array<uint8_t, 2>{0, 0},
            "zero volume must produce PCM silence");
    require(!scalePCM(pcm16.data(), 7, 2, 16, .5f) &&
            !scalePCM(pcm16.data(), pcm16.size(), 3, 16, .5f) &&
            !scalePCM(pcm16.data(), pcm16.size(), 2, 16, 1.1f),
            "malformed frame shapes and gains must be rejected");

    std::cout << "PASS: native audio buses, spatial attenuation, and bounded PCM gain\n";
}
