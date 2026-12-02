#include "../native/desktop/windows/game_ui_canvas_state.hpp"
#include <iostream>
#include <stdexcept>
using gameui::CanvasState;
static unsigned checks=0;
static void check(bool ok,const char *message){++checks;if(!ok)throw std::runtime_error(message);}
int main(){try{
    CanvasState state;
    check(state.phase()==CanvasState::Phase::Empty&&!state.accepts(1),"empty canvas rejects a completion");
    state.begin(10);check(state.accepts(10),"current result admitted");
    check(!state.uploaded(10,false,true),"GPU retirement blocks upload admission");
    check(!state.uploaded(10,true,false),"partial upload blocks publication");
    check(!state.publish(10,true,true),"frame cannot publish before whole upload");
    check(state.phase()==CanvasState::Phase::Preparing,"blocked publication stays blank preparing");
    state.begin(11);check(!state.accepts(10),"resize supersedes prepared resources");
    check(!state.fail(10)&&state.phase()==CanvasState::Phase::Preparing,"old decode error cannot fault new preview");
    check(!state.publish(10,true,true),"late successful upload cannot publish old preview");
    check(state.uploaded(11,true,true)&&state.phase()==CanvasState::Phase::Rendering,"whole upload still waits for first GPU frame");
    check(!state.publish(11,true,false)&&state.phase()==CanvasState::Phase::Rendering,"pending frame fence keeps cover visible");
    check(!state.publish(10,true,true),"old frame fence cannot reveal new generation");
    check(state.publish(11,true,true)&&state.phase()==CanvasState::Phase::Ready,"current frame completion publishes after retirement");
    check(!state.accepts(11)&&!state.publish(11,true,true),"duplicate result never republishes");
    check(state.fail(11)&&state.phase()==CanvasState::Phase::Error,"draw/device failure invalidates ready preview");
    check(!state.publish(11,true,true),"faulted texture set never becomes ready again");
    state.begin(12);check(state.phase()==CanvasState::Phase::Preparing,"retry needs a new preparation");
    state.invalidate();check(state.ticket()==0&&state.phase()==CanvasState::Phase::Empty,"close/disconnect clears generation");
    check(!state.publish(12,true,true)&&!state.fail(12),"closed generation cannot update later window");
    check(!state.accepts(0)&&!state.publish(0,true,true),"zero token is never publishable");
    state.begin(13);check(!state.accepts(12)&&state.accepts(13),"reopened instance accepts only fresh worker ticket");
    check(state.fail(13)&&!state.accepts(13),"decode or budget failure releases the pending generation");
    std::cout<<"{\"result\":\"PASS\",\"checks\":"<<checks<<",\"scope\":\"production canvas publication state; no Win32, font, PNG or GPU execution\"}\n";return 0;
}catch(const std::exception &e){std::cerr<<e.what()<<'\n';return 1;}}
