#import <Foundation/Foundation.h>
#ifdef __cplusplus
#include "../shared/game_ui_paint.hpp"
#include <functional>

// CPU only. No application, view, graphics device or font registration.
NSData *VRGameUIFontData(void);
gameuipaint::Json VRGameUIJSON(id value);
std::vector<gameuipaint::PixelBuffer> VRGameUIRasterize(
    const gameuipaint::Plan &plan, NSData *fontData,
    const std::function<bool()> &cancelled);
#endif
