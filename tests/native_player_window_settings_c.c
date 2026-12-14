#include "../native/desktop/shared/player_window_settings.hpp"
#include "../native/desktop/shared/player_graphics_quality.hpp"

#include <assert.h>
#include <stdint.h>

int main(void) {
    VRPlayerWindowPreferences sizeOnly = {0};
    vrPlayerWindowSetPreset(&sizeOnly, VRPlayerWindowHD);
    assert(sizeOnly.hasPreset && sizeOnly.preset == VRPlayerWindowHD && !sizeOnly.hasMode);
    vrPlayerWindowSetMode(&sizeOnly, VRPlayerWindowModeFullscreen);
    assert(sizeOnly.hasPreset && sizeOnly.preset == VRPlayerWindowHD &&
           sizeOnly.hasMode && sizeOnly.mode == VRPlayerWindowModeFullscreen);

    const VRPlayerWindowSize platformDefault = {1120, 740};
    const VRPlayerWindowSize compact = vrPlayerWindowResolve(VRPlayerWindowCompact, platformDefault);
    const VRPlayerWindowSize invalid = vrPlayerWindowResolve(UINT32_MAX, platformDefault);
    assert(compact.width == 960 && compact.height == 600);
    assert(invalid.width == 1120 && invalid.height == 740);
    assert(!vrPlayerWindowValidPreset(UINT32_MAX));
    assert(vrPlayerWindowInitialMode(VRPlayerWindowModeFullscreen, 0, VRPlayerWindowModeWindowed) == VRPlayerWindowModeFullscreen);
    assert(vrPlayerWindowInitialMode(VRPlayerWindowModeFullscreen, 1, VRPlayerWindowModeWindowed) == VRPlayerWindowModeWindowed);
    assert(vrPlayerWindowInitialMode(VRPlayerWindowModeWindowed, 1, UINT32_MAX) == VRPlayerWindowModeWindowed);
    assert(vrPlayerGraphicsQualityValid(VRPlayerGraphicsQualityStandard));
    assert(vrPlayerGraphicsQualityValid(VRPlayerGraphicsQualitySmooth));
    assert(!vrPlayerGraphicsQualityValid(UINT32_MAX));
    assert(vrPlayerGraphicsQualityRequestedSamples(VRPlayerGraphicsQualitySmooth) == 4);
    assert(vrPlayerGraphicsQualityChooseSamples(4, 1, 0) == 2);
    assert(vrPlayerGraphicsQualityChooseSamples(4, 0, 0) == 1);
    return 0;
}
