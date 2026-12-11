#import <Foundation/Foundation.h>

@interface VRRuntimeAudioPlayback : NSObject
- (instancetype)initWithWAVData:(NSData *)data looping:(BOOL)loop;
- (BOOL)start;
- (BOOL)isPlaying;
- (void)pause;
- (void)resume;
- (void)stop;
@end
