#pragma once
#include <stdint.h>

typedef enum VRPlayerGraphicsQuality {
    VRPlayerGraphicsQualityStandard = 0,
    VRPlayerGraphicsQualitySmooth = 1
} VRPlayerGraphicsQuality;

enum { VRPlayerGraphicsQualityCount = 2 };

static inline int vrPlayerGraphicsQualityValid(uint32_t value) {
    return value < VRPlayerGraphicsQualityCount;
}

static inline uint32_t vrPlayerGraphicsQualityNormalized(uint32_t value) {
    return vrPlayerGraphicsQualityValid(value) ? value : (uint32_t)VRPlayerGraphicsQualityStandard;
}

static inline uint32_t vrPlayerGraphicsQualityRequestedSamples(uint32_t value) {
    return vrPlayerGraphicsQualityNormalized(value) == VRPlayerGraphicsQualitySmooth ? 4u : 1u;
}

static inline uint32_t vrPlayerGraphicsQualityChooseSamples(uint32_t requested, int supports2x, int supports4x) {
    if (requested >= 4 && supports4x) return 4;
    if (requested >= 2 && supports2x) return 2;
    return 1;
}
