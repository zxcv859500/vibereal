#import <Foundation/Foundation.h>

// Takes the raw glClientWaitSync result. A failed query cannot prove retirement.
FOUNDATION_EXPORT BOOL VRGraphicsFenceAllowsRecreation(unsigned int status);

// Recovery policy is independent of AppKit and the graphics API. The host's
// playing flag is authoritative; a player restart always requires user intent.
@interface VRGraphicsRecovery : NSObject
@property(nonatomic, readonly) BOOL faulted;
@property(nonatomic) BOOL playing;
- (instancetype)initAutomatic:(BOOL)automatic
                      recover:(BOOL (^)(NSString **error))recover
                        ready:(void (^)(void))ready
                      restart:(void (^)(void))restart
                         stop:(void (^)(void))stop
                       status:(void (^)(NSString *message))status
                     schedule:(void (^)(NSTimeInterval delay, void (^work)(void)))schedule;
- (void)didFail:(NSString *)message;
- (void)requestRestart;
- (void)close;
@end
