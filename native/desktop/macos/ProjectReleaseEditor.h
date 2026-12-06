#import <Cocoa/Cocoa.h>
@interface VRProjectReleaseEditor : NSWindowController <NSWindowDelegate,NSTextFieldDelegate>
@property(nonatomic,copy) NSString *(^sendCommand)(NSDictionary *command);
@property(nonatomic,copy) void (^closed)(void);
- (instancetype)initWithState:(NSDictionary *)state;
- (void)receive:(NSDictionary *)packet;
- (BOOL)closeIfPermitted;
@end
