#import <Cocoa/Cocoa.h>
@interface Studio
    : NSObject <NSApplicationDelegate, NSWindowDelegate, NSTableViewDataSource, NSTableViewDelegate, NSTextFieldDelegate>
- (instancetype)initWithBackend:(NSString *)backend smoke:(BOOL)smoke;
@end
