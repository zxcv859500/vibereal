#import <Cocoa/Cocoa.h>

@interface VRGameUIDesigner : NSWindowController <NSWindowDelegate,NSTableViewDataSource,NSTableViewDelegate,NSOutlineViewDataSource,NSOutlineViewDelegate,NSTextFieldDelegate>
@property(nonatomic,copy) NSString *(^sendCommand)(NSDictionary *command);
@property(nonatomic,copy) void (^closed)(void);
- (instancetype)initWithState:(NSDictionary *)state;
- (void)receive:(NSDictionary *)packet;
- (void)setBackend:(NSString *)backend;
- (BOOL)closeIfPermitted;
- (BOOL)hasCanvasFocus;
// YES consumes the app menu command even if the local history is empty.
- (BOOL)handleCanvasUndo:(BOOL)redo;
@end
