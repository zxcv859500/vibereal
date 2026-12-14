#include "../native/desktop/shared/player_window_settings.hpp"

#include <cstdlib>
#include <iostream>

static void require(bool condition, const char *message) {
    if (!condition) {
        std::cerr << message << '\n';
        std::exit(1);
    }
}

int main() {
    constexpr VRPlayerWindowSize macDefault{1120, 740};
    constexpr VRPlayerWindowSize windowsDefault{1100, 740};
    require(vrPlayerWindowValidPreset(0) && vrPlayerWindowValidPreset(3) && !vrPlayerWindowValidPreset(4),
            "only the four documented window presets may be stored");
    require(vrPlayerWindowNormalizedPreset(UINT32_MAX) == VRPlayerWindowPlatformDefault,
            "corrupt preference values must fall back to the platform default");
    require(vrPlayerWindowInitialPreset(VRPlayerWindowHD, 0, VRPlayerWindowLarge) == VRPlayerWindowHD,
            "creator default applies when the player has no saved preference");
    require(vrPlayerWindowInitialPreset(VRPlayerWindowHD, 1, VRPlayerWindowCompact) == VRPlayerWindowCompact,
            "an explicit player preference overrides the creator default");
    require(vrPlayerWindowInitialPreset(VRPlayerWindowHD, 1, VRPlayerWindowPlatformDefault) == VRPlayerWindowPlatformDefault,
            "an explicit platform default overrides the creator default");
    require(vrPlayerWindowInitialPreset(VRPlayerWindowHD, 1, UINT32_MAX) == VRPlayerWindowHD,
            "a corrupt player preference falls back to the creator default");
    require(vrPlayerWindowResolve(VRPlayerWindowPlatformDefault, macDefault).width == 1120 &&
            vrPlayerWindowResolve(VRPlayerWindowPlatformDefault, macDefault).height == 740,
            "macOS keeps its existing default content size");
    require(vrPlayerWindowResolve(0, windowsDefault).width == 1100 && vrPlayerWindowResolve(0, windowsDefault).height == 740,
            "Windows keeps its existing default client size");
    require(vrPlayerWindowResolve(VRPlayerWindowCompact, macDefault).width == 960 && vrPlayerWindowResolve(VRPlayerWindowCompact, macDefault).height == 600,
            "compact preset uses its documented content size");
    require(vrPlayerWindowResolve(VRPlayerWindowHD, windowsDefault).width == 1280 && vrPlayerWindowResolve(VRPlayerWindowHD, windowsDefault).height == 720,
            "HD preset uses its documented client size");
    require(vrPlayerWindowResolve(VRPlayerWindowLarge, windowsDefault).width == 1600 && vrPlayerWindowResolve(VRPlayerWindowLarge, windowsDefault).height == 900,
            "large preset uses its documented client size");

    std::cout << "PASS: per-game player window size presets and corrupt-value fallback\n";
}
