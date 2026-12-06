#import <Foundation/Foundation.h>

@interface HostBridge : NSObject
- (instancetype)initWithRole:(NSString *)role;
- (void)start:(void (^)(NSDictionary *packet))receive closed:(void (^)(void))closed;
- (void)send:(NSDictionary *)packet;
// Route native semantic validation failures through the same terminal transport path.
- (void)rejectMessage:(NSString *)message;
- (void)runtimePreparedFor:(NSDictionary *)token ok:(BOOL)ok message:(NSString *)message;
- (void)runtimePreparedFor:(NSDictionary *)token ok:(BOOL)ok message:(NSString *)message uiViewport:(NSDictionary *)viewport;
// Asynchronously send quit and receive through host EOF before NSApplication exits. Completion runs once on main.
- (void)finish:(void (^)(void))completion;
@end
