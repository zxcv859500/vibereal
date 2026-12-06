#pragma once
#include <cstdint>

namespace gameui {
// Used by the window and CPU tests. A resource result is not a displayed
// preview until both retirement and a complete upload have succeeded.
class CanvasState {
public:
    enum class Phase { Empty, Preparing, Rendering, Ready, Error };
private:
    uint64_t ticket_=0;Phase phase_=Phase::Empty;
public:
    uint64_t ticket()const{return ticket_;}
    Phase phase()const{return phase_;}
    void begin(uint64_t ticket){ticket_=ticket;phase_=Phase::Preparing;}
    void invalidate(){ticket_=0;phase_=Phase::Empty;}
    bool accepts(uint64_t ticket)const{return ticket!=0&&ticket==ticket_&&phase_==Phase::Preparing;}
    bool uploaded(uint64_t ticket,bool retired,bool complete){if(!accepts(ticket)||!retired||!complete)return false;phase_=Phase::Rendering;return true;}
    bool publish(uint64_t ticket,bool retired,bool frameComplete){if(ticket==0||ticket!=ticket_||phase_!=Phase::Rendering||!retired||!frameComplete)return false;phase_=Phase::Ready;return true;}
    bool fail(uint64_t ticket){if(ticket==0||ticket!=ticket_)return false;phase_=Phase::Error;return true;}
};
}
