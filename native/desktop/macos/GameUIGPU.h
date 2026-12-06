#import <Cocoa/Cocoa.h>
#ifdef __cplusplus
#include "../shared/game_ui_paint.hpp"
#include <memory>
@interface VRGameUIGPU : NSObject
+ (BOOL)availableForUpload:(NSString **)error;
@property(nonatomic,readonly) NSView *view;
@property(nonatomic,copy) void (^failed)(NSString *message);
@property(nonatomic,copy) void (^presented)(void);
- (instancetype)initWithBackend:(NSString *)backend error:(NSString **)error;
- (BOOL)install:(std::shared_ptr<gameuipaint::Plan>)plan pixels:(const std::vector<gameuipaint::PixelBuffer> &)pixels error:(NSString **)error;
// Blank immediately; completion waits for the previous GPU use without blocking.
- (void)clear:(void (^)(BOOL,NSString *))completion;
- (void)redraw;
- (BOOL)needsRecreation;
- (void)close;
@end
#endif
