#include "../native/desktop/shared/pcm_audio_stream.hpp"

#include <cstdlib>
#include <iostream>
#include <string>
#include <vector>

using vibeaudio::PCMStream;
using vibeaudio::PCMView;

static void require(bool condition, const std::string &message) {
    if (!condition) {
        std::cerr << message << '\n';
        std::exit(1);
    }
}

static void put16(std::vector<uint8_t> &data, size_t at, uint16_t value) {
    data[at] = static_cast<uint8_t>(value);
    data[at + 1] = static_cast<uint8_t>(value >> 8);
}

static void put32(std::vector<uint8_t> &data, size_t at, uint32_t value) {
    for (unsigned shift = 0; shift < 32; shift += 8)
        data[at + shift / 8] = static_cast<uint8_t>(value >> shift);
}

static void putTag(std::vector<uint8_t> &data, size_t at, const char *tag) {
    for (size_t i = 0; i < 4; ++i)
        data[at + i] = static_cast<uint8_t>(tag[i]);
}

static std::vector<uint8_t> makeWave() {
    const std::vector<uint8_t> samples{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12};
    std::vector<uint8_t> wav(12 + 8 + 16 + 8 + 3 + 1 + 8 + samples.size());
    putTag(wav, 0, "RIFF");
    put32(wav, 4, static_cast<uint32_t>(wav.size() - 8));
    putTag(wav, 8, "WAVE");
    putTag(wav, 12, "fmt ");
    put32(wav, 16, 16);
    put16(wav, 20, 1);
    put16(wav, 22, 2);
    put32(wav, 24, 8000);
    put32(wav, 28, 32000);
    put16(wav, 32, 4);
    put16(wav, 34, 16);
    putTag(wav, 36, "JUNK");
    put32(wav, 40, 3);
    wav[44] = 0xA1;
    wav[45] = 0xA2;
    wav[46] = 0xA3;
    wav[47] = 0;
    putTag(wav, 48, "data");
    put32(wav, 52, static_cast<uint32_t>(samples.size()));
    for (size_t i = 0; i < samples.size(); ++i)
        wav[56 + i] = samples[i];
    return wav;
}

int main() {
    auto wav = makeWave();
    PCMView view{};
    require(vibeaudio::inspectPCM(wav.data(), wav.size(), view), "valid PCM WAV rejected");
    require(view.channels == 2 && view.sampleRate == 8000 && view.bitsPerSample == 16 &&
            view.bytesPerFrame == 4 && view.dataOffset == 56 && view.dataBytes == 12,
            "WAV metadata or padded chunk offset was parsed incorrectly");

    PCMStream oneShot(wav.data(), wav.size(), view);
    uint8_t output[8]{};
    size_t written = 0;
    require(oneShot.readNext(output, sizeof(output), false, written) && written == 8,
            "first streaming chunk has the wrong size");
    require(output[0] == 1 && output[7] == 8 && oneShot.position() == 8 && oneShot.framePosition() == 2,
            "first streaming chunk contains the wrong samples");
    require(oneShot.readNext(output, sizeof(output), false, written) && written == 4 && oneShot.finished(),
            "final partial streaming chunk was not frame aligned");
    require(output[0] == 9 && output[3] == 12, "final streaming chunk contains the wrong samples");
    require(!oneShot.readNext(output, sizeof(output), false, written) && written == 0,
            "completed one-shot stream produced extra samples");
    require(oneShot.frameCount() == 3 && !oneShot.seekFrame(4),
            "stream frame bounds were not enforced");

    PCMStream resumed(wav.data(), wav.size(), view);
    require(resumed.seekFrame(2) && resumed.framePosition() == 2,
            "stream could not restore a completed-buffer frame checkpoint");
    require(resumed.readNext(output, sizeof(output), false, written) && written == 4 &&
            output[0] == 9 && output[3] == 12 && resumed.finished(),
            "resumed one-shot stream did not continue at the saved frame");

    PCMStream loopResume(wav.data(), wav.size(), view);
    require(loopResume.seekFrame(2), "loop stream could not seek to a frame checkpoint");
    uint8_t loopedResume[8]{};
    require(loopResume.readNext(loopedResume, sizeof(loopedResume), true, written) && written == sizeof(loopedResume) &&
            loopedResume[0] == 9 && loopedResume[3] == 12 && loopedResume[4] == 1 && loopedResume[7] == 4,
            "looping stream did not resume and wrap at the saved frame");

    PCMStream frameAligned(wav.data(), wav.size(), view);
    uint8_t unalignedOutput[7]{};
    require(frameAligned.readNext(unalignedOutput, sizeof(unalignedOutput), false, written) && written == 4,
            "stream split a PCM frame to fill an unaligned output capacity");
    require(unalignedOutput[0] == 1 && unalignedOutput[3] == 4,
            "frame-aligned partial output contains the wrong samples");

    PCMStream looping(wav.data(), wav.size(), view);
    uint8_t wrapped[16]{};
    require(looping.readNext(wrapped, sizeof(wrapped), true, written) && written == sizeof(wrapped),
            "loop stream did not fill its output buffer");
    require(wrapped[0] == 1 && wrapped[11] == 12 && wrapped[12] == 1 && wrapped[15] == 4,
            "loop stream did not wrap cleanly at the WAV data boundary");

    auto badSize = wav;
    badSize[4]--;
    require(!vibeaudio::inspectPCM(badSize.data(), badSize.size(), view), "bad RIFF size was accepted");
    auto badFormat = wav;
    put16(badFormat, 20, 3);
    require(!vibeaudio::inspectPCM(badFormat.data(), badFormat.size(), view), "compressed WAV was accepted");
    auto badAlign = wav;
    put16(badAlign, 32, 2);
    require(!vibeaudio::inspectPCM(badAlign.data(), badAlign.size(), view), "bad PCM alignment was accepted");

    std::cout << "PASS: bounded PCM WAV parsing, frame-aligned streaming, loop wrap, and route-resume checkpoints\n";
    return 0;
}
