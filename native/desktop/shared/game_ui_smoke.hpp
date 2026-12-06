#pragma once
#include "game_ui_runtime.hpp"
#include <algorithm>
#include <cmath>
#include <optional>

// Diagnostic only. A sample proves an authored opaque solid was drawn in the
// same world/UI surface, not that text, images or the whole screen look right.
// No synthetic overlay, world-colour heuristic or CPU pixel substitutes a GPU
// readback. An unsuitable plan has no sample and must never report success.
namespace gameuismoke {
struct Sample {
    uint32_t x=0,y=0; // top-left drawable pixels
    std::array<uint8_t,4> rgba{};
};
inline bool same(const gameuiruntime::Identity &a,const gameuiruntime::Identity &b) {
    return a.epoch==b.epoch&&a.resource==b.resource&&a.frame==b.frame&&a.viewport==b.viewport;
}
inline bool matches(const Sample &sample,const std::array<uint8_t,4> &actual) {
    for(size_t i=0;i<4;++i)if(std::abs(int(sample.rgba[i])-int(actual[i]))>2)return false;
    return true;
}
inline std::optional<Sample> select(const gameuipaint::Plan &plan) {
    if(!plan.pixelWidth||!plan.pixelHeight||plan.pixelWidth>16384||plan.pixelHeight>16384||plan.draws.size()>8192)return {};
    struct Bounds {double l,t,r,b;};
    std::vector<Bounds> bounds;bounds.reserve(plan.draws.size());
    for(const auto &draw:plan.draws){
        const auto &v=draw.vertices;
        for(const auto &p:v)if(!std::isfinite(p.x)||!std::isfinite(p.y)||p.x< -1||p.x>1||p.y< -1||p.y>1)return {};
        // Only the shared painter's axis-aligned two-triangle quad is eligible.
        if(v[0].x!=v[3].x||v[0].y!=v[3].y||v[2].x!=v[4].x||v[2].y!=v[4].y||
           v[0].y!=v[1].y||v[1].x!=v[2].x||v[2].y!=v[5].y||v[5].x!=v[0].x)return {};
        bounds.push_back({(v[0].x+1.)*plan.pixelWidth/2,(1.-v[0].y)*plan.pixelHeight/2,
                          (v[2].x+1.)*plan.pixelWidth/2,(1.-v[2].y)*plan.pixelHeight/2});
    }
    // Bound diagnostic search work. Later draw bounds conservatively obscure
    // a point even if their texture is transparent. False negatives are safe.
    unsigned solids=0;
    for(size_t n=plan.draws.size();n>0&&solids<64;--n){
        const size_t i=n-1;const auto &draw=plan.draws[i];if(!draw.texture.empty())continue;
        ++solids;const auto &c=draw.vertices[0];
        if(c.a!=1||!std::isfinite(c.r)||!std::isfinite(c.g)||!std::isfinite(c.b)||
           c.r<0||c.r>1||c.g<0||c.g>1||c.b<0||c.b>1)continue;
        bool uniform=true;for(const auto &v:draw.vertices)uniform=uniform&&v.r==c.r&&v.g==c.g&&v.b==c.b&&v.a==c.a;
        if(!uniform)continue;
        const auto &r=bounds[i];if(r.r-r.l<4||r.b-r.t<4)continue;
        for(double fy:{.5,.125,.875})for(double fx:{.5,.125,.875}){
            const auto x=uint32_t(std::floor(r.l+(r.r-r.l)*fx)),y=uint32_t(std::floor(r.t+(r.b-r.t)*fy));
            const double px=x+.5,py=y+.5;
            if(x>=plan.pixelWidth||y>=plan.pixelHeight||px<r.l+1||px>r.r-1||py<r.t+1||py>r.b-1)continue;
            bool hidden=false;for(size_t j=i+1;j<bounds.size();++j){const auto &b=bounds[j];if(px>=b.l-1&&px<=b.r+1&&py>=b.t-1&&py<=b.b+1){hidden=true;break;}}
            if(!hidden)return Sample{x,y,{uint8_t(std::lround(c.r*255)),uint8_t(std::lround(c.g*255)),uint8_t(std::lround(c.b*255)),255}};
        }
    }
    return {};
}

enum class Result { Pending, Passed, Failed };
class Evidence {
    gameuiruntime::Identity identity_;
    bool read_=false,match_=false,shown_=false,failed_=false;
public:
    explicit Evidence(gameuiruntime::Identity identity):identity_(std::move(identity)){}
    void readback(const gameuiruntime::Identity &identity,bool matched) {
        if(!same(identity_,identity))return;
        read_=true;match_=matched;failed_=failed_||!matched;
    }
    void presented(const gameuiruntime::Identity &identity) {if(same(identity_,identity))shown_=true;}
    void cancel() noexcept {failed_=true;}
    Result result()const noexcept {return failed_?Result::Failed:read_&&match_&&shown_?Result::Passed:Result::Pending;}
};
}
