#import <Cocoa/Cocoa.h>
@interface VRProjectGenerationsEditor : NSWindowController <NSWindowDelegate>
@property(nonatomic,copy) NSString *(^sendCommand)(NSDictionary *command);
@property(nonatomic,copy) void (^closed)(void);
- (instancetype)initWithPacket:(NSDictionary *)packet;
- (void)start;
- (void)receive:(NSDictionary *)packet;
@end
