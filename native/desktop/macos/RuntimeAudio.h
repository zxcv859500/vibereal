#import <Foundation/Foundation.h>

@interface VRRuntimeAudioPlayback : NSObject
- (instancetype)initWithWAVData:(NSData *)data looping:(BOOL)loop volume:(float)volume;
- (BOOL)start;
- (BOOL)isPlaying;
- (void)setVolume:(float)volume;
- (void)pause;
- (void)resume;
- (void)refreshOutputRoute;
- (void)stop;
@end

#ifdef __cplusplus
extern "C" {
#endif
FOUNDATION_EXPORT float VRRuntimeAudioDistanceGain(float listenerX, float listenerY, float listenerZ,
                                                   float sourceX, float sourceY, float sourceZ);
#ifdef __cplusplus
}
#endif
