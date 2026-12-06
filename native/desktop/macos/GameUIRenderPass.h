#import <Foundation/Foundation.h>
#import <Metal/Metal.h>
#import <OpenGL/OpenGL.h>
#ifdef __cplusplus
#include "../shared/game_ui_paint.hpp"
#include "../shared/game_ui_budget.hpp"
#include "../shared/game_ui_scheduler.hpp"
#include <memory>

// Construct on the admitted CPU worker. Keeps that admission until upload
// consumes/discards every pixel; this is not a second preparation scheduler.
class VRGameUIRenderResources {
    // Declared first so its destructor runs AFTER both retained buffers.
    gameuibudget::CPUAdmission admission_;
    gameuischeduler::Lease scheduled_;
public:
    const std::shared_ptr<const gameuipaint::Plan> plan;
    const std::vector<gameuipaint::PixelBuffer> pixels;
    VRGameUIRenderResources(gameuipaint::Plan,
        std::vector<gameuipaint::PixelBuffer> &&,gameuibudget::CPUAdmission &&);
    VRGameUIRenderResources(gameuipaint::Plan,
        std::vector<gameuipaint::PixelBuffer> &&,gameuischeduler::Lease &&);
    bool admitted() const noexcept { return bool(admission_)||bool(scheduled_); }
    gameuibudget::Owner owner() const noexcept { return scheduled_?scheduled_.ticket().owner:admission_.owner(); }
};

// Borrowed terminal pass, serialized by its caller. No view, queue, drawable,
// encoder ending, framebuffer clear, command commit, swap or presentation.
// Metal attachment formats MUST match the caller's existing render pass.
// GL upload/draw requires the borrowed context already current and restores
// all changed GL state. The caller owns its framebuffer and viewport lifetime.
@interface VRGameUIRenderPass : NSObject
- (instancetype)initWithMetalDevice:(id<MTLDevice>)device
    colorFormat:(MTLPixelFormat)color depthFormat:(MTLPixelFormat)depth
    sampleCount:(NSUInteger)samples owner:(gameuibudget::Owner)owner error:(NSString **)error;
- (instancetype)initWithGLContext:(CGLContextObj)context
    owner:(gameuibudget::Owner)owner error:(NSString **)error;
// Single bundle per pass. Failed partial uploads remain owned and charged.
// GL's nonzero serial must be covered by a caller fence even on upload failure.
// Metal upload is CPU-synchronous; its serial must be zero.
- (BOOL)upload:(std::unique_ptr<VRGameUIRenderResources>)resources
    generation:(uint64_t)generation uploadSerial:(uint64_t)serial error:(NSString **)error;
- (BOOL)encodeMetal:(id<MTLRenderCommandEncoder>)encoder
    generation:(uint64_t)generation serial:(uint64_t)serial error:(NSString **)error;
- (BOOL)drawGLGeneration:(uint64_t)generation serial:(uint64_t)serial error:(NSString **)error;
// A completion covers all earlier work in this same device/context queue.
// Call ONLY from the combined world+UI command/fence completion, not upload
// acceptance/present request. Unknown completion permanently quarantines GPU
// admission. Wrong generations or serials are rejected without releasing it.
- (BOOL)completedThrough:(uint64_t)serial generation:(uint64_t)generation
    known:(BOOL)known error:(NSString **)error;
// Disables draws. Releases only after all registered work completed. Dropping
// the pass without confirmed completion quarantines its remaining lease.
- (void)retire;
@property(nonatomic,readonly) BOOL retired;
@property(nonatomic,readonly) uint64_t residentBytes;
@property(nonatomic,readonly) uint64_t lastSubmittedSerial;
@end
#endif
