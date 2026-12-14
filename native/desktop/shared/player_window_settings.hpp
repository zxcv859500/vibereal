#pragma once

#include <stdint.h>

#ifdef __cplusplus
#define VR_PLAYER_WINDOW_SIZE(width, height) VRPlayerWindowSize{width, height}
#else
#define VR_PLAYER_WINDOW_SIZE(width, height) ((VRPlayerWindowSize){width, height})
#endif

typedef enum VRPlayerWindowPreset {
    VRPlayerWindowPlatformDefault = 0,
    VRPlayerWindowCompact = 1,
    VRPlayerWindowHD = 2,
    VRPlayerWindowLarge = 3,
} VRPlayerWindowPreset;

typedef enum VRPlayerWindowMode {
    VRPlayerWindowModeWindowed = 0,
    VRPlayerWindowModeFullscreen = 1,
} VRPlayerWindowMode;

typedef struct VRPlayerWindowSize {
    int width;
    int height;
} VRPlayerWindowSize;

typedef struct VRPlayerWindowPreferences {
    int hasPreset;
    uint32_t preset;
    int hasMode;
    uint32_t mode;
} VRPlayerWindowPreferences;

enum { VRPlayerWindowPresetCount = 4, VRPlayerWindowModeCount = 2 };

static inline int vrPlayerWindowValidPreset(uint32_t value) { return value < VRPlayerWindowPresetCount; }

static inline uint32_t vrPlayerWindowNormalizedPreset(uint32_t value) {
    return vrPlayerWindowValidPreset(value) ? value : (uint32_t)VRPlayerWindowPlatformDefault;
}

static inline int vrPlayerWindowValidMode(uint32_t value) { return value < VRPlayerWindowModeCount; }

static inline uint32_t vrPlayerWindowNormalizedMode(uint32_t value) {
    return vrPlayerWindowValidMode(value) ? value : (uint32_t)VRPlayerWindowModeWindowed;
}

static inline void vrPlayerWindowSetPreset(VRPlayerWindowPreferences *preferences, uint32_t value) {
    if (!preferences) return;
    preferences->preset = vrPlayerWindowNormalizedPreset(value);
    preferences->hasPreset = 1;
}

static inline void vrPlayerWindowSetMode(VRPlayerWindowPreferences *preferences, uint32_t value) {
    if (!preferences) return;
    preferences->mode = vrPlayerWindowNormalizedMode(value);
    preferences->hasMode = 1;
}

static inline uint32_t vrPlayerWindowInitialMode(uint32_t creatorMode, int hasSavedMode, uint32_t savedMode) {
    return hasSavedMode && vrPlayerWindowValidMode(savedMode)
        ? savedMode
        : vrPlayerWindowNormalizedMode(creatorMode);
}

static inline uint32_t vrPlayerWindowInitialPreset(uint32_t creatorPreset, int hasValidUserPreset, uint32_t userPreset) {
    return hasValidUserPreset && vrPlayerWindowValidPreset(userPreset)
        ? userPreset
        : vrPlayerWindowNormalizedPreset(creatorPreset);
}

static inline VRPlayerWindowSize vrPlayerWindowResolve(uint32_t preset, VRPlayerWindowSize platformDefault) {
    switch (vrPlayerWindowNormalizedPreset(preset)) {
        case VRPlayerWindowCompact: return VR_PLAYER_WINDOW_SIZE(960, 600);
        case VRPlayerWindowHD: return VR_PLAYER_WINDOW_SIZE(1280, 720);
        case VRPlayerWindowLarge: return VR_PLAYER_WINDOW_SIZE(1600, 900);
        case VRPlayerWindowPlatformDefault: return platformDefault;
    }
    return platformDefault;
}

#undef VR_PLAYER_WINDOW_SIZE
