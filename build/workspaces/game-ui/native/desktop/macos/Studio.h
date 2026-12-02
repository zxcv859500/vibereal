#import <Cocoa/Cocoa.h>
@interface Studio
    : NSObject <NSApplicationDelegate, NSWindowDelegate, NSTableViewDataSource, NSTableViewDelegate>
- (instancetype)initWithBackend:(NSString *)backend smoke:(BOOL)smoke;
@end
