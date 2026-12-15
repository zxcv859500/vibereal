#include "../native/desktop/shared/viewport_alpha.hpp"
#include <cassert>
#include <cmath>
#include <limits>
#include <vector>

int main() {
    using viewportalpha::Mode;
    Mode mode = Mode::Blend;
    assert(viewportalpha::parse("OPAQUE", mode) && mode == Mode::Opaque);
    assert(viewportalpha::parse("MASK", mode) && mode == Mode::Mask);
    assert(viewportalpha::parse("BLEND", mode) && mode == Mode::Blend);
    assert(!viewportalpha::parse("", mode));
    assert(!viewportalpha::parse("ADD", mode));
    assert(viewportalpha::cutoff(.37f) == .37f);
    assert(viewportalpha::cutoff(-.01f) == .5f);
    assert(viewportalpha::cutoff(std::numeric_limits<float>::quiet_NaN()) == .5f);
    const float linearBlend = viewportalpha::compositeSrgb(1.f, .5f, .5f);
    assert(std::abs(linearBlend - .80188f) < .0001f);
    assert(std::abs(linearBlend - .75f) > .05f); // Gamma-space blending would produce .75.
    const float filteredBlackWhite = viewportalpha::filteredSrgbSample(0.f, 1.f, .5f);
    assert(std::abs(filteredBlackWhite - .735357f) < .0001f);
    assert(std::abs(filteredBlackWhite - .5f) > .2f); // Decode each texel before interpolation.

    std::vector<viewportalpha::SortEntry> draws{
        {0, Mode::Blend, 2}, {1, Mode::Opaque, 0}, {2, Mode::Blend, 9},
        {3, Mode::Mask, 0}, {4, Mode::Blend, 9}, {5, Mode::Opaque, 0},
    };
    viewportalpha::sortDraws(draws);
    const std::vector<size_t> expected{1, 3, 5, 2, 4, 0};
    for (size_t i = 0; i < expected.size(); ++i) assert(draws[i].index == expected[i]);
    std::vector<viewportalpha::SortEntry> opaqueOnly{{5,Mode::Opaque,99},{3,Mode::Mask,90},{1,Mode::Opaque,80}};
    viewportalpha::sortDraws(opaqueOnly);
    assert(opaqueOnly[0].index==5&&opaqueOnly[1].index==3&&opaqueOnly[2].index==1);
}
