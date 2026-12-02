#pragma once
#include "../shared/game_ui_runtime.hpp"
namespace gameui {
// Called only after same-queue completion and presentation are confirmed.
// A normal incoming frame never advances native chrome status.
class DisplayStatus {
    std::string epoch;
    uint64_t resource=0,viewport=0,frame=0;
public:
    void clear(){epoch.clear();resource=viewport=frame=0;}
    bool accept(const gameuiruntime::Controller &controller,const gameuiruntime::FramePtr &value){
        if(!value||!controller.enabled()||controller.displayed()!=value)return false;
        const auto &id=value->identity;
        if(id.viewport!=controller.viewport().revision||!controller.viewport().width||!controller.viewport().height)return false;
        if(id.epoch==epoch&&id.resource==resource&&id.viewport==viewport&&id.frame<=frame)return false;
        epoch=id.epoch;resource=id.resource;viewport=id.viewport;frame=id.frame;return true;
    }
};
}
