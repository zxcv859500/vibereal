#import <Cocoa/Cocoa.h>
@interface VRSavegameSlotsEditor : NSWindowController <NSWindowDelegate>
@property(nonatomic,copy) NSString *(^sendCommand)(NSDictionary *command);
@property(nonatomic,copy) void (^closed)(void);
- (instancetype)initWithState:(NSDictionary *)state;
- (void)start;
- (void)receive:(NSDictionary *)packet;
@end
