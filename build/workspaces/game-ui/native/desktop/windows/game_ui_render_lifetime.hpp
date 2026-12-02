#pragma once
#include <cstdint>
#include <algorithm>
#include <deque>
#include <stdexcept>

// CPU-only bookkeeping used by the borrowed GPU pass. The caller supplies a
// completion only after the actual world+UI queue fence/query has completed.
namespace gameui {
struct RenderFrameToken { uint64_t generation=0, serial=0; };
class RenderLifetime {
public:
    struct Use { bool submitted=false,touched=false,retired=false;uint64_t lastUse=0; };
    explicit RenderLifetime(uint64_t generation):generation_(generation) {
        if(!generation)throw std::runtime_error("UI device generation is missing");
    }
    void touch(Use &use) const {
        if(lost_||use.retired)throw std::runtime_error("UI texture set is unavailable");
        use.submitted=use.touched=true;
    }
    void retire(Use &use) const noexcept {use.retired=true;}
    void checkSeal(RenderFrameToken token) const {
        if(lost_||token.generation!=generation_||!token.serial||token.serial<=sealed_)
            throw std::runtime_error("UI completion token is stale or belongs to another device");
        if(issued_.size()>=64)throw std::runtime_error("UI completion queue is full");
    }
    void sealUse(Use &use,RenderFrameToken token) const noexcept {
        if(use.touched){use.lastUse=token.serial;use.touched=false;}
    }
    // Record before stamping resources: allocation failure leaves uses intact.
    void sealed(RenderFrameToken token) {checkSeal(token);issued_.push_back(token.serial);sealed_=token.serial;}
    void complete(RenderFrameToken token) {
        if(lost_||token.generation!=generation_||!token.serial||
           (token.serial!=completed_&&std::find(issued_.begin(),issued_.end(),token.serial)==issued_.end()))
            throw std::runtime_error("UI completion was not submitted on this device");
        if(token.serial>completed_)completed_=token.serial;
        while(!issued_.empty()&&issued_.front()<=completed_)issued_.pop_front();
    }
    bool releasable(const Use &use) const noexcept {
        return !lost_&&use.retired&&(!use.submitted||(!use.touched&&use.lastUse&&use.lastUse<=completed_));
    }
    void lose() noexcept {lost_=true;}
    bool lost() const noexcept{return lost_;}
private:
    uint64_t generation_,sealed_=0,completed_=0;bool lost_=false;std::deque<uint64_t> issued_;
};
}
