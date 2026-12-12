#import "RuntimeAudio.h"
#import <AudioToolbox/AudioToolbox.h>
#import <CoreAudio/AudioHardware.h>

#include "../shared/audio_mixer.hpp"
#include "../shared/pcm_audio_stream.hpp"
#include <algorithm>
#include <array>
#include <atomic>
#include <cstdint>
#include <cmath>
#include <memory>
#include <mutex>

namespace {
constexpr size_t outputBuffersPerVoice = 3;
std::atomic<uint64_t> defaultOutputGeneration{0};
std::mutex defaultOutputListenerMutex;
size_t defaultOutputListenerUsers{};
bool defaultOutputListenerInstalled{};

void outputCallback(void *userData, AudioQueueRef, AudioQueueBufferRef buffer);
OSStatus defaultOutputChanged(AudioObjectID, UInt32, const AudioObjectPropertyAddress[], void *) {
    defaultOutputGeneration.fetch_add(1, std::memory_order_release);
    return noErr;
}

void retainDefaultOutputListener() {
    std::lock_guard<std::mutex> lock(defaultOutputListenerMutex);
    ++defaultOutputListenerUsers;
    if (defaultOutputListenerInstalled) return;
    AudioObjectPropertyAddress property{kAudioHardwarePropertyDefaultOutputDevice,
                                       kAudioObjectPropertyScopeGlobal,
                                       kAudioObjectPropertyElementMain};
    defaultOutputListenerInstalled = AudioObjectAddPropertyListener(
        kAudioObjectSystemObject, &property, defaultOutputChanged, nullptr) == noErr;
}

void releaseDefaultOutputListener() {
    std::lock_guard<std::mutex> lock(defaultOutputListenerMutex);
    if (defaultOutputListenerUsers == 0 || --defaultOutputListenerUsers != 0) return;
    if (defaultOutputListenerInstalled) {
        AudioObjectPropertyAddress property{kAudioHardwarePropertyDefaultOutputDevice,
                                           kAudioObjectPropertyScopeGlobal,
                                           kAudioObjectPropertyElementMain};
        AudioObjectRemovePropertyListener(kAudioObjectSystemObject, &property,
                                          defaultOutputChanged, nullptr);
        defaultOutputListenerInstalled = false;
    }
}
}

@interface VRRuntimeAudioPlayback () {
    AudioQueueRef _queue;
    std::array<AudioQueueBufferRef, outputBuffersPerVoice> _buffers;
    std::array<uint64_t, outputBuffersPerVoice> _bufferSequences;
    std::array<size_t, outputBuffersPerVoice> _bufferEndFrames;
    NSData *_wavData;
    std::unique_ptr<vibeaudio::PCMStream> _stream;
    vibeaudio::PCMView _view;
    AudioStreamBasicDescription _format;
    size_t _chunkBytes;
    BOOL _loop;
    BOOL _paused;
    BOOL _routeListenerHeld;
    BOOL _routeRecoveryPending;
    BOOL _stopCleanupScheduled;
    BOOL _routeRetryScheduled;
    UInt32 _routeRetryDelayMilliseconds;
    uint64_t _routeGeneration;
    uint64_t _nextBufferSequence;
    std::atomic<UInt32> _queuedBuffers;
    std::atomic<uint64_t> _completedSequence;
    std::atomic<size_t> _completedFrame;
    std::atomic_bool _finished;
    std::atomic_bool _stopping;
    std::atomic_bool _queueFailed;
    float _volume;
}
- (BOOL)fillBuffer:(AudioQueueBufferRef)buffer;
- (void)completeBuffer:(AudioQueueBufferRef)buffer;
- (BOOL)openQueue;
- (BOOL)disposeQueue;
- (BOOL)startQueue;
- (void)scheduleStopCleanup;
- (void)scheduleRouteRecoveryRetry;
@end

@implementation VRRuntimeAudioPlayback
- (instancetype)initWithWAVData:(NSData *)data looping:(BOOL)loop volume:(float)volume {
    if ((self = [super init])) {
        if (!data.length || !vibeaudio::inspectPCM(static_cast<const uint8_t *>(data.bytes), data.length, _view))
            return nil;
        _chunkBytes = vibeaudio::bufferChunkBytes(_view.sampleRate, _view.bytesPerFrame);
        if (!_chunkBytes) return nil;
        _wavData = data;
        _stream = std::make_unique<vibeaudio::PCMStream>(static_cast<const uint8_t *>(_wavData.bytes), _wavData.length, _view);
        _loop = loop;
        _paused = NO;
        _routeListenerHeld = YES;
        _routeRetryDelayMilliseconds = 100;
        retainDefaultOutputListener();
        _routeGeneration = defaultOutputGeneration.load(std::memory_order_acquire);
        _nextBufferSequence = 0;
        _queuedBuffers.store(0);
        _completedSequence.store(0);
        _completedFrame.store(0);
        _finished.store(false);
        _stopping.store(false);
        _queueFailed.store(false);
        _volume = -1.0f;
        AudioStreamBasicDescription format{};
        format.mSampleRate = _view.sampleRate;
        format.mFormatID = kAudioFormatLinearPCM;
        format.mFormatFlags = kLinearPCMFormatFlagIsPacked |
            (_view.bitsPerSample == 16 ? kLinearPCMFormatFlagIsSignedInteger : 0);
        format.mBytesPerPacket = _view.bytesPerFrame;
        format.mFramesPerPacket = 1;
        format.mBytesPerFrame = _view.bytesPerFrame;
        format.mChannelsPerFrame = _view.channels;
        format.mBitsPerChannel = _view.bitsPerSample;
        _format = format;
        if (![self openQueue]) {
            [self stop];
            return nil;
        }
        [self setVolume:volume];
    }
    return self;
}

- (BOOL)start {
    if (!_queue || _finished.load())
        return NO;
    if (![self startQueue]) {
        [self stop];
        return NO;
    }
    return YES;
}

- (BOOL)startQueue {
    if (!_queue || _finished.load()) return NO;
    for (AudioQueueBufferRef buffer : _buffers) {
        if (![self fillBuffer:buffer] && (_queuedBuffers.load() == 0 || _queueFailed.load())) {
            return NO;
        }
    }
    if (AudioQueueStart(_queue, nullptr) != noErr) {
        return NO;
    }
    if (_paused) AudioQueuePause(_queue);
    return YES;
}

- (BOOL)isPlaying {
    return !_finished.load(std::memory_order_acquire) &&
        (!_stopping.load(std::memory_order_acquire) || _routeRecoveryPending);
}

- (void)setVolume:(float)volume {
    if (!std::isfinite(volume)) volume = 0.0f;
    volume = std::clamp(volume, 0.0f, 1.0f);
    if (std::abs(_volume - volume) < 0.005f) return;
    _volume = volume;
    if (_queue) AudioQueueSetParameter(_queue, kAudioQueueParam_Volume, volume);
}

- (void)pause {
    _paused = YES;
    if (_queue)
        AudioQueuePause(_queue);
}

- (void)resume {
    _paused = NO;
    if (_queue && !_stopping.load())
        AudioQueueStart(_queue, nullptr);
}

- (void)refreshOutputRoute {
    if (!_routeListenerHeld ||
        (_stopping.load(std::memory_order_acquire) && !_routeRecoveryPending)) return;
    if (_routeRetryScheduled) return;
    const uint64_t generation = defaultOutputGeneration.load(std::memory_order_acquire);
    if ((!_routeRecoveryPending && generation == _routeGeneration) ||
        _finished.load(std::memory_order_acquire)) return;

    _routeRecoveryPending = YES;
    _stopping.store(true, std::memory_order_release);
    if (![self disposeQueue]) {
        [self scheduleRouteRecoveryRetry];
        return;
    }
    _routeGeneration = generation;
    _routeRecoveryPending = NO;
    const size_t totalFrames = _stream->frameCount();
    const size_t completed = _completedFrame.load(std::memory_order_acquire);
    const size_t resumeFrame = _loop && totalFrames ? completed % totalFrames : completed;
    _stream = std::make_unique<vibeaudio::PCMStream>(static_cast<const uint8_t *>(_wavData.bytes), _wavData.length, _view);
    if (resumeFrame >= totalFrames && !_loop) {
        _finished.store(true, std::memory_order_release);
        _stopping.store(false, std::memory_order_release);
        return;
    }
    if (!_stream->seekFrame(resumeFrame)) {
        _finished.store(true, std::memory_order_release);
        _stopping.store(false, std::memory_order_release);
        return;
    }
    _queuedBuffers.store(0);
    _queueFailed.store(false, std::memory_order_release);
    _finished.store(false, std::memory_order_release);
    _stopping.store(false, std::memory_order_release);
    if (![self openQueue] || ![self startQueue]) {
        _stopping.store(true, std::memory_order_release);
        if (![self disposeQueue]) {
            _routeRecoveryPending = YES;
            _finished.store(false, std::memory_order_release);
            [self scheduleRouteRecoveryRetry];
            return;
        }
        _stopping.store(false, std::memory_order_release);
        _routeRecoveryPending = YES;
        _finished.store(false, std::memory_order_release);
        [self scheduleRouteRecoveryRetry];
        return;
    }
    _routeRetryDelayMilliseconds = 100;
}

- (void)stop {
    _stopping.store(true, std::memory_order_release);
    _finished.store(true, std::memory_order_release);
    _routeRecoveryPending = NO;
    if (![self disposeQueue]) [self scheduleStopCleanup];
}

- (BOOL)openQueue {
    if (AudioQueueNewOutput(&_format, outputCallback, (__bridge void *)self, nullptr,
                            kCFRunLoopCommonModes, 0, &_queue) != noErr)
        return NO;
    for (auto &buffer : _buffers) {
        if (AudioQueueAllocateBuffer(_queue, static_cast<UInt32>(_chunkBytes), &buffer) != noErr) {
            [self disposeQueue];
            return NO;
        }
    }
    if (_volume >= 0.0f) AudioQueueSetParameter(_queue, kAudioQueueParam_Volume, _volume);
    return YES;
}

- (BOOL)disposeQueue {
    if (_queue) {
        const OSStatus stopResult = AudioQueueStop(_queue, true);
        const OSStatus disposeResult = AudioQueueDispose(_queue, true);
        if (disposeResult != noErr) return NO;
        // A successful immediate dispose is the callback lifetime barrier even
        // if Stop reports that the queue was already stopped.
        (void)stopResult;
        _queue = nullptr;
    }
    _buffers.fill(nullptr);
    _queuedBuffers.store(0, std::memory_order_release);
    return YES;
}

- (void)scheduleStopCleanup {
    if (_stopCleanupScheduled) return;
    _stopCleanupScheduled = YES;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 100 * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
        self->_stopCleanupScheduled = NO;
        if (!self->_finished.load(std::memory_order_acquire) ||
            !self->_stopping.load(std::memory_order_acquire)) return;
        if (![self disposeQueue]) [self scheduleStopCleanup];
    });
}

- (void)scheduleRouteRecoveryRetry {
    if (_routeRetryScheduled || _finished.load(std::memory_order_acquire)) return;
    _routeRetryScheduled = YES;
    const UInt32 delay = _routeRetryDelayMilliseconds;
    _routeRetryDelayMilliseconds = std::min<UInt32>(delay * 2, 2000);
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)delay * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
        self->_routeRetryScheduled = NO;
        if (self->_finished.load(std::memory_order_acquire)) return;
        [self refreshOutputRoute];
    });
}

- (BOOL)fillBuffer:(AudioQueueBufferRef)buffer {
    if (!_queue || _stopping.load(std::memory_order_acquire) || _queueFailed.load(std::memory_order_acquire))
        return NO;
    size_t written = 0;
    if (!_stream->readNext(static_cast<uint8_t *>(buffer->mAudioData), _chunkBytes,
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
    for (size_t i = 0; i < _buffers.size(); ++i) {
        if (_buffers[i] == buffer) {
            _bufferSequences[i] = ++_nextBufferSequence;
            _bufferEndFrames[i] = _stream->framePosition();
            break;
        }
    }
    _queuedBuffers.fetch_add(1, std::memory_order_acq_rel);
    return YES;
}

- (void)completeBuffer:(AudioQueueBufferRef)buffer {
    if (_stopping.load(std::memory_order_acquire))
        return;
    for (size_t i = 0; i < _buffers.size(); ++i) {
        if (_buffers[i] == buffer && _bufferSequences[i] > _completedSequence.load(std::memory_order_relaxed)) {
            _completedFrame.store(_bufferEndFrames[i], std::memory_order_relaxed);
            _completedSequence.store(_bufferSequences[i], std::memory_order_release);
            break;
        }
    }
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
    if (_routeListenerHeld) {
        releaseDefaultOutputListener();
        _routeListenerHeld = NO;
    }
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
