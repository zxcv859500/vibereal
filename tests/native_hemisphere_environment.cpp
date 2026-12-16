#include "../native/desktop/shared/viewport_guides.hpp"
#include <cassert>
#include <cmath>

static bool close(float a, float b) { return std::abs(a - b) < 1e-5f; }

int main() {
    using namespace editorview;
    assert(close(linearSRGB(0x000000)[0], 0.f));
    assert(close(linearSRGB(0x808080)[0], .2158605f));
    assert(close(linearSRGB(0xffffff)[2], 1.f));
    const auto grove = hemisphereEnvironment("grove");
    const auto dusk = hemisphereEnvironment("dusk");
    const auto frost = hemisphereEnvironment("frost");

    // The helper converts the same browser palette hex colors into linear RGB.
    assert(close(grove.sky[0], linearSRGB(0xdcebe2)[0]));
    assert(close(grove.ground[1], linearSRGB(0xd2dfcf)[1]));
    assert(close(dusk.sky[0], linearSRGB(0xf5d8d4)[0]));
    assert(close(frost.ground[2], linearSRGB(0xd3e3e8)[2]));

    const auto upward = hemisphereColor(grove, 1.f);
    const auto downward = hemisphereColor(grove, -1.f);
    const auto horizon = hemisphereColor(grove, 0.f);
    for (int channel = 0; channel < 3; ++channel) {
        assert(close(upward[channel], grove.sky[channel]));
        assert(close(downward[channel], grove.ground[channel]));
        assert(close(horizon[channel], (grove.sky[channel] + grove.ground[channel]) * .5f));
    }
    assert(!close(hemisphereColor(dusk, 1.f)[0], hemisphereColor(frost, 1.f)[0]));
    assert(close(hemisphereColor(grove, 4.f)[1], grove.sky[1]));
    assert(close(hemisphereColor(grove, -4.f)[1], grove.ground[1]));

    const auto sharpReflection = hemisphereReflectionColor(grove, 1.f, 0.f);
    const auto blurredReflection = hemisphereReflectionColor(grove, 1.f, 1.f);
    const Vec f0 = {.5f, .25f, .1f};
    const auto normalView = hemisphereSpecular(grove, 1.f, 0.f, f0, 1.f);
    const auto grazingView = hemisphereSpecular(grove, 1.f, 0.f, f0, 0.f);
    const auto averagedEnvironment = hemisphereColor(grove, 0.f);
    for (int channel = 0; channel < 3; ++channel) {
        assert(close(sharpReflection[channel], grove.sky[channel]));
        assert(close(blurredReflection[channel], averagedEnvironment[channel]));
        assert(close(normalView[channel], sharpReflection[channel] * f0[channel] * .28f));
        assert(grazingView[channel] > normalView[channel]);
    }
}
