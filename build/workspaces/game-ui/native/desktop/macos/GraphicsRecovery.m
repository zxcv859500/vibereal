#import "GraphicsRecovery.h"
#import <OpenGL/gl3.h>

BOOL VRGraphicsFenceAllowsRecreation(unsigned int status) {
    return status == GL_ALREADY_SIGNALED || status == GL_CONDITION_SATISFIED;
}

@implementation VRGraphicsRecovery {
    BOOL _automatic, _faulted, _playing, _hasPlayingState, _scheduled, _restartRequested, _stopRequested, _stopPending, _closed;
    NSUInteger _serial;
    BOOL (^_recover)(NSString **);
    void (^_ready)(void), (^_restart)(void), (^_stop)(void);
    void (^_status)(NSString *);
    void (^_schedule)(NSTimeInterval, void (^)(void));
}
- (instancetype)initAutomatic:(BOOL)automatic
                      recover:(BOOL (^)(NSString **))recover
                        ready:(void (^)(void))ready
                      restart:(void (^)(void))restart
                         stop:(void (^)(void))stop
                       status:(void (^)(NSString *))status
                     schedule:(void (^)(NSTimeInterval, void (^)(void)))schedule {
    if ((self = [super init])) {
        _automatic = automatic; _recover = [recover copy]; _ready = [ready copy];
        _restart = [restart copy]; _stop = [stop copy]; _status = [status copy];
        if (schedule) _schedule = [schedule copy];
        else _schedule = ^(NSTimeInterval delay, void (^work)(void)) {
            dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(delay * NSEC_PER_SEC)), dispatch_get_main_queue(), work);
        };
    }
    return self;
}
- (BOOL)faulted { return _faulted; }
- (BOOL)playing { return _playing; }
- (void)setPlaying:(BOOL)playing {
    if (playing && _faulted && _hasPlayingState && !_playing) _stopRequested = NO;
    _hasPlayingState = YES; _playing = playing;
    if (playing) {
        ++_serial; _scheduled = NO;
        if (_faulted) [self requestStop];
    }
    else { _stopPending = NO; [self scheduleAttempt:0]; }
}
- (void)requestStop {
    if (_faulted && !_stopRequested) {
        _stopRequested = _stopPending = YES;
        if (_stop) _stop();
    }
}
- (void)didFail:(NSString *)message {
    if (_closed) return;
    _faulted = YES;
    if (_status) _status(message);
    [self requestStop];
    [self scheduleAttempt:0];
}
- (void)requestRestart {
    if (_closed) return;
    if (!_faulted) { if (_restart) _restart(); return; }
    _restartRequested = YES;
    [self requestStop];
    [self scheduleAttempt:0];
}
- (void)scheduleAttempt:(NSTimeInterval)delay {
    if (_closed || !_faulted || !_hasPlayingState || _stopPending || _playing || _scheduled || (!_automatic && !_restartRequested)) return;
    if (_automatic) delay = MAX(delay, 1); // Also bounds rebuild-success / cached-upload-failure cycles.
    _scheduled = YES;
    const NSUInteger serial = ++_serial;
    __weak VRGraphicsRecovery *weak = self;
    _schedule(delay, ^{
        VRGraphicsRecovery *recovery = weak;
        if (!recovery || recovery->_closed || recovery->_serial != serial) return;
        recovery->_scheduled = NO;
        if (recovery->_playing || recovery->_stopPending || !recovery->_faulted) return;
        NSString *error = nil;
        if (recovery->_recover && recovery->_recover(&error)) {
            recovery->_faulted = NO;
            recovery->_stopRequested = recovery->_stopPending = NO;
            BOOL restart = recovery->_restartRequested;
            recovery->_restartRequested = NO;
            if (recovery->_ready) recovery->_ready();
            if (restart && recovery->_restart) recovery->_restart();
        } else {
            recovery->_restartRequested = NO;
            if (recovery->_status) recovery->_status(error ?: @"그래픽 장치를 복구하지 못했습니다. 다시 시도하세요.");
            // Editors retry one bounded attempt per timer turn. Players never
            // restart later on their own after an unsuccessful explicit attempt.
            if (recovery->_automatic) [recovery scheduleAttempt:1];
        }
    });
}
- (void)close {
    _closed = YES; ++_serial; _scheduled = _restartRequested = NO;
    _recover = nil; _ready = _restart = _stop = nil; _status = nil; _schedule = nil;
}
@end
