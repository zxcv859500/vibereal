#import <Foundation/Foundation.h>
#ifdef __cplusplus
#include "../shared/game_ui_runtime.hpp"
#import "GameUIPreparation.h"
id VRGameUINativeJSON(const gameuipaint::Json &);
@interface VRGameUIRuntime : NSObject
@property(nonatomic,copy) void (^send)(NSDictionary *);
@property(nonatomic,copy) void (^failed)(NSString *);
@property(nonatomic,copy) void (^prepared)(gameuiruntime::FramePtr,std::shared_ptr<VRGameUIPrepared>);
@property(nonatomic,readonly) BOOL enabled;
@property(nonatomic,readonly) BOOL ready;
@property(nonatomic,readonly) BOOL blocksGameplay;
@property(nonatomic,readonly) NSString *phase;
@property(nonatomic,readonly) NSDictionary *viewportACK;
@property(nonatomic,readonly) NSDictionary *initialViewportACK;
- (gameuibudget::Owner)owner;
- (BOOL)inputPausedForFocus:(BOOL)paused;
- (BOOL)prepare:(NSDictionary *)packet width:(uint32_t)width height:(uint32_t)height error:(NSString **)error;
- (NSInteger)offer:(NSDictionary *)frame error:(NSString **)error;
- (void)resizeWidth:(uint32_t)width height:(uint32_t)height;
- (BOOL)current:(gameuiruntime::FramePtr)frame owner:(gameuibudget::Owner)owner;
- (BOOL)display:(gameuiruntime::FramePtr)frame;
- (void)blockUntilFrame:(uint64_t)frame;
- (void)block;
- (void)cancelPointer;
- (BOOL)pointerDownX:(double)x y:(double)y;
- (void)pointerUpX:(double)x y:(double)y;
- (void)intent:(NSString *)intent;
- (BOOL)ack:(NSDictionary *)packet error:(NSString **)error;
- (void)stop;
@end
#endif
