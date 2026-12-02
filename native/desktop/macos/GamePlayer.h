#import <Cocoa/Cocoa.h>

@interface GamePlayer : NSObject <NSApplicationDelegate, NSWindowDelegate>
- (instancetype)initWithBackend:(NSString *)backend;
@end
