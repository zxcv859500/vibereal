#include "../native/desktop/shared/player_window_settings.hpp"

#include <assert.h>
#include <stdint.h>

int main(void) {
    const VRPlayerWindowSize platformDefault = {1120, 740};
    const VRPlayerWindowSize compact = vrPlayerWindowResolve(VRPlayerWindowCompact, platformDefault);
    const VRPlayerWindowSize invalid = vrPlayerWindowResolve(UINT32_MAX, platformDefault);
    assert(compact.width == 960 && compact.height == 600);
    assert(invalid.width == 1120 && invalid.height == 740);
    assert(!vrPlayerWindowValidPreset(UINT32_MAX));
    assert(vrPlayerWindowInitialMode(VRPlayerWindowModeFullscreen, 0, VRPlayerWindowModeWindowed) == VRPlayerWindowModeFullscreen);
    assert(vrPlayerWindowInitialMode(VRPlayerWindowModeFullscreen, 1, VRPlayerWindowModeWindowed) == VRPlayerWindowModeWindowed);
    assert(vrPlayerWindowInitialMode(VRPlayerWindowModeWindowed, 1, UINT32_MAX) == VRPlayerWindowModeWindowed);
    return 0;
}
