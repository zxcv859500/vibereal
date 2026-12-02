#import <Cocoa/Cocoa.h>

@interface VRGameUIImageLibrary : NSView <NSTableViewDataSource,NSTableViewDelegate,NSTextFieldDelegate>
@property(nonatomic,copy) BOOL (^submit)(NSDictionary *command);
@property(nonatomic,copy) void (^message)(NSString *message);
@property(nonatomic,copy) void (^changed)(void);
@property(nonatomic,readonly) BOOL dirty;
- (void)reloadImages:(NSArray *)images completedType:(NSString *)type;
- (void)setBlocked:(BOOL)blocked;
- (void)discardNameDraft;
@end
