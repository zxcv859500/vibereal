#include "../native/desktop/shared/player_window_settings.hpp"
#include "../native/desktop/shared/player_graphics_quality.hpp"

#include <cstdlib>
#include <iostream>

static void require(bool condition, const char *message) {
    if (!condition) {
        std::cerr << message << '\n';
        std::exit(1);
    }
}

int main() {
    VRPlayerWindowPreferences sizeOnly{};
    vrPlayerWindowSetPreset(&sizeOnly, VRPlayerWindowHD);
    require(sizeOnly.hasPreset && sizeOnly.preset == VRPlayerWindowHD && !sizeOnly.hasMode,
            "a size-only change must not create a saved user mode");
    VRPlayerWindowPreferences modeOnly{};
    vrPlayerWindowSetMode(&modeOnly, VRPlayerWindowModeFullscreen);
    require(!modeOnly.hasPreset && modeOnly.hasMode && modeOnly.mode == VRPlayerWindowModeFullscreen,
            "a mode-only change must not create a saved user size");
    vrPlayerWindowSetMode(&sizeOnly, VRPlayerWindowModeFullscreen);
    require(sizeOnly.hasPreset && sizeOnly.preset == VRPlayerWindowHD && sizeOnly.hasMode &&
            sizeOnly.mode == VRPlayerWindowModeFullscreen,
            "changing mode must preserve an existing size preference");
    vrPlayerWindowSetPreset(&modeOnly, VRPlayerWindowCompact);
    require(modeOnly.hasPreset && modeOnly.preset == VRPlayerWindowCompact && modeOnly.hasMode &&
            modeOnly.mode == VRPlayerWindowModeFullscreen,
            "changing size must preserve an existing mode preference");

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
    require(vrPlayerWindowValidMode(VRPlayerWindowModeWindowed) && vrPlayerWindowValidMode(VRPlayerWindowModeFullscreen) && !vrPlayerWindowValidMode(2),
            "only windowed and full-screen modes may be stored");
    require(vrPlayerWindowNormalizedMode(UINT32_MAX) == VRPlayerWindowModeWindowed,
            "corrupt window mode must normalize to windowed");
    require(vrPlayerWindowInitialMode(VRPlayerWindowModeFullscreen, 0, VRPlayerWindowModeWindowed) == VRPlayerWindowModeFullscreen,
            "creator mode applies without a saved user mode");
    require(vrPlayerWindowInitialMode(VRPlayerWindowModeFullscreen, 1, VRPlayerWindowModeWindowed) == VRPlayerWindowModeWindowed,
            "an explicit saved windowed choice overrides full-screen creator default");
    require(vrPlayerWindowInitialMode(VRPlayerWindowModeWindowed, 1, VRPlayerWindowModeFullscreen) == VRPlayerWindowModeFullscreen,
            "an explicit saved full-screen choice overrides the creator default");
    require(vrPlayerWindowInitialMode(VRPlayerWindowModeFullscreen, 1, UINT32_MAX) == VRPlayerWindowModeFullscreen,
            "a corrupt user mode falls back to the creator default");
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

    require(vrPlayerGraphicsQualityValid(VRPlayerGraphicsQualityStandard) &&
            vrPlayerGraphicsQualityValid(VRPlayerGraphicsQualitySmooth) && !vrPlayerGraphicsQualityValid(2),
            "only standard and smooth graphics defaults may be stored");
    require(vrPlayerGraphicsQualityNormalized(UINT32_MAX) == VRPlayerGraphicsQualityStandard,
            "corrupt graphics quality must normalize to standard");
    require(vrPlayerGraphicsQualityRequestedSamples(VRPlayerGraphicsQualityStandard) == 1 &&
            vrPlayerGraphicsQualityRequestedSamples(VRPlayerGraphicsQualitySmooth) == 4,
            "creator graphics defaults map to 1x and a maximum 4x sample request");
    require(vrPlayerGraphicsQualityChooseSamples(4, true, true) == 4 &&
            vrPlayerGraphicsQualityChooseSamples(4, true, false) == 2 &&
            vrPlayerGraphicsQualityChooseSamples(4, false, false) == 1 &&
            vrPlayerGraphicsQualityChooseSamples(1, true, true) == 1,
            "unsupported multisampling must fall back to the highest supported sample count");

    std::cout << "PASS: per-game player window defaults, graphics quality, and corrupt-value fallback\n";
}
