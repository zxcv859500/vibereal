#import "RuntimeAudio.h"
#import <AudioToolbox/AudioToolbox.h>

#include "../shared/audio_mixer.hpp"
#include "../shared/pcm_audio_stream.hpp"
#include <array>
#include <atomic>
#include <cstdint>
#include <cmath>
#include <memory>

namespace {
constexpr UInt32 outputChunkBytes = 64u * 1024u;
constexpr size_t outputBuffersPerVoice = 3;

void outputCallback(void *userData, AudioQueueRef, AudioQueueBufferRef buffer);
}

@interface VRRuntimeAudioPlayback () {
    AudioQueueRef _queue;
    std::array<AudioQueueBufferRef, outputBuffersPerVoice> _buffers;
    NSData *_wavData;
    std::unique_ptr<vibeaudio::PCMStream> _stream;
    BOOL _loop;
    std::atomic<UInt32> _queuedBuffers;
    std::atomic_bool _finished;
    std::atomic_bool _stopping;
    std::atomic_bool _queueFailed;
    float _volume;
}
- (BOOL)fillBuffer:(AudioQueueBufferRef)buffer;
- (void)completeBuffer:(AudioQueueBufferRef)buffer;
@end

@implementation VRRuntimeAudioPlayback
- (instancetype)initWithWAVData:(NSData *)data looping:(BOOL)loop volume:(float)volume {
    if ((self = [super init])) {
        vibeaudio::PCMView view{};
        if (!data.length || !vibeaudio::inspectPCM(static_cast<const uint8_t *>(data.bytes), data.length, view))
            return nil;
        _wavData = data;
        _stream = std::make_unique<vibeaudio::PCMStream>(static_cast<const uint8_t *>(_wavData.bytes), _wavData.length, view);
        _loop = loop;
        _queuedBuffers.store(0);
        _finished.store(false);
        _stopping.store(false);
        _queueFailed.store(false);
        _volume = -1.0f;

        AudioStreamBasicDescription format{};
        format.mSampleRate = view.sampleRate;
        format.mFormatID = kAudioFormatLinearPCM;
        format.mFormatFlags = kLinearPCMFormatFlagIsPacked |
            (view.bitsPerSample == 16 ? kLinearPCMFormatFlagIsSignedInteger : 0);
        format.mBytesPerPacket = view.bytesPerFrame;
        format.mFramesPerPacket = 1;
        format.mBytesPerFrame = view.bytesPerFrame;
        format.mChannelsPerFrame = view.channels;
        format.mBitsPerChannel = view.bitsPerSample;
        if (AudioQueueNewOutput(&format, outputCallback, (__bridge void *)self, nullptr,
                                kCFRunLoopCommonModes, 0, &_queue) != noErr)
            return nil;
        [self setVolume:volume];
        for (auto &buffer : _buffers) {
            if (AudioQueueAllocateBuffer(_queue, outputChunkBytes, &buffer) != noErr) {
                [self stop];
                return nil;
            }
        }
    }
    return self;
}

- (BOOL)start {
    if (!_queue || _finished.load())
        return NO;
    for (AudioQueueBufferRef buffer : _buffers) {
        if (![self fillBuffer:buffer] && (_queuedBuffers.load() == 0 || _queueFailed.load())) {
            [self stop];
            return NO;
        }
    }
    if (AudioQueueStart(_queue, nullptr) != noErr) {
        [self stop];
        return NO;
    }
    return YES;
}

- (BOOL)isPlaying {
    return _queue && !_finished.load(std::memory_order_acquire) && !_stopping.load(std::memory_order_acquire);
}

- (void)setVolume:(float)volume {
    if (!std::isfinite(volume)) volume = 0.0f;
    volume = std::clamp(volume, 0.0f, 1.0f);
    if (std::abs(_volume - volume) < 0.005f) return;
    _volume = volume;
    if (_queue) AudioQueueSetParameter(_queue, kAudioQueueParam_Volume, volume);
}

- (void)pause {
    if (_queue)
        AudioQueuePause(_queue);
}

- (void)resume {
    if (_queue && !_stopping.load())
        AudioQueueStart(_queue, nullptr);
}

- (void)stop {
    if (!_queue)
        return;
    _stopping.store(true, std::memory_order_release);
    AudioQueueStop(_queue, true);
    AudioQueueDispose(_queue, true);
    _queue = nullptr;
    _buffers.fill(nullptr);
    _queuedBuffers.store(0);
    _finished.store(true, std::memory_order_release);
}

- (BOOL)fillBuffer:(AudioQueueBufferRef)buffer {
    if (!_queue || _stopping.load(std::memory_order_acquire) || _queueFailed.load(std::memory_order_acquire))
        return NO;
    size_t written = 0;
    if (!_stream->readNext(static_cast<uint8_t *>(buffer->mAudioData), buffer->mAudioDataBytesCapacity,
                           _loop, written)) {
        if (_queuedBuffers.load(std::memory_order_acquire) == 0)
            _finished.store(true, std::memory_order_release);
        return NO;
    }
    buffer->mAudioDataByteSize = static_cast<UInt32>(written);
    if (AudioQueueEnqueueBuffer(_queue, buffer, 0, nullptr) != noErr) {
        _queueFailed.store(true, std::memory_order_release);
        if (_queuedBuffers.load(std::memory_order_acquire) == 0)
            _finished.store(true, std::memory_order_release);
        return NO;
    }
    _queuedBuffers.fetch_add(1, std::memory_order_acq_rel);
    return YES;
}

- (void)completeBuffer:(AudioQueueBufferRef)buffer {
    if (_stopping.load(std::memory_order_acquire))
        return;
    const UInt32 remaining = _queuedBuffers.fetch_sub(1, std::memory_order_acq_rel) - 1;
    if (_queueFailed.load(std::memory_order_acquire)) {
        if (remaining == 0)
            _finished.store(true, std::memory_order_release);
        return;
    }
    [self fillBuffer:buffer];
}

- (void)dealloc {
    [self stop];
}
@end

float VRRuntimeAudioDistanceGain(float listenerX, float listenerY, float listenerZ,
                                 float sourceX, float sourceY, float sourceZ) {
    return vibeaudio::distanceGain({listenerX, listenerY, listenerZ}, {sourceX, sourceY, sourceZ});
}

namespace {
void outputCallback(void *userData, AudioQueueRef, AudioQueueBufferRef buffer) {
    VRRuntimeAudioPlayback *playback = (__bridge VRRuntimeAudioPlayback *)userData;
    [playback completeBuffer:buffer];
}
}
