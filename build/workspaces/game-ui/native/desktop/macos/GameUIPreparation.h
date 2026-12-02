#import <Foundation/Foundation.h>
#ifdef __cplusplus
#include "../shared/game_ui_scheduler.hpp"
#include "../shared/game_ui_paint.hpp"
#include <memory>
#import "GameUIRenderPass.h"
// Declaration order releases pixels/plan before the process admission.
struct VRGameUIPrepared {
    gameuischeduler::Lease admission;
    std::shared_ptr<gameuipaint::Plan> plan;
    std::vector<gameuipaint::PixelBuffer> pixels;
    std::unique_ptr<VRGameUIRenderResources> renderResources;
};
// Main-thread admission; false means retry without starting another worker.
// All immutable JSON conversion, layout, PNG and CoreText work runs off-main.
BOOL VRPrepareGameUI(gameuischeduler::Ticket ticket, NSArray *projections, NSArray *images,
    uint32_t width,uint32_t height,BOOL borrowed,
    void (^completion)(std::shared_ptr<VRGameUIPrepared>,NSString *));
#endif
