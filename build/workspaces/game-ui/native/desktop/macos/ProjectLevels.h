#import <Cocoa/Cocoa.h>

@interface VRProjectLevels : NSView <NSTableViewDataSource, NSTableViewDelegate>
@property(nonatomic, copy) void (^action)(NSString *command, NSString *levelID);
- (void)display:(NSArray *)levels active:(NSString *)active start:(NSString *)start editing:(BOOL)editing;
@end
