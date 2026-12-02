#pragma once
#include "../shared/game_ui_interaction.hpp"
#include <optional>

namespace gameui {
// The Win32 adapter and CPU tests use the same displayed-frame admission and
// one-shot finish boundary. No HWND or mutable document pointer is retained.
struct CanvasEdit { gameuiedit::Json before, after; };
class CanvasInteraction {
    uint64_t frame_=0;
    gameuiedit::Interaction interaction_;
public:
    void install(const gameuiedit::Json &screen,const gameuiedit::Json &projection,
                 gameuiedit::View view,const std::string &selected,uint64_t frame) {
        clear();if(!frame)return;interaction_.install(screen,projection,view,selected);frame_=frame;
    }
    void clear(){interaction_.clear();frame_=0;}
    bool usable(bool ready,bool editable,uint64_t frame)const{return ready&&editable&&frame&&frame_==frame&&interaction_.installed();}
    bool begin(bool ready,bool editable,uint64_t frame,double x,double y){
        if(!usable(ready,editable,frame)){interaction_.cancel();return false;}
        return interaction_.begin(x,y);
    }
    void move(bool ready,bool editable,uint64_t frame,double x,double y){
        if(!usable(ready,editable,frame)){interaction_.cancel();return;}
        interaction_.move(x,y);
    }
    std::optional<CanvasEdit> finish(bool ready,bool editable,uint64_t frame,double x,double y){
        if(!usable(ready,editable,frame)){interaction_.cancel();return {};}
        if(!interaction_.active())return {};
        auto before=interaction_.snapshot();auto after=interaction_.finish(x,y);
        if(!after.is_object())return {};
        return CanvasEdit{std::move(before),std::move(after)};
    }
    void cancel(){interaction_.cancel();}
    void select(const std::string &id){if(id!=interaction_.selected())interaction_.select(id);}
    const gameuiedit::Interaction &core()const{return interaction_;}
};
}
