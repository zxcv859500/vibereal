#import <Foundation/Foundation.h>

@interface HostBridge : NSObject
- (instancetype)initWithRole:(NSString *)role;
- (void)start:(void (^)(NSDictionary *packet))receive closed:(void (^)(void))closed;
- (void)send:(NSDictionary *)packet;
// Asynchronously send quit and receive through host EOF before NSApplication exits. Completion runs once on main.
- (void)finish:(void (^)(void))completion;
@end
