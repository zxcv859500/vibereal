#include "../native/desktop/windows/game_ui_canvas_interaction.hpp"
#include "../native/desktop/windows/game_ui_canvas_state.hpp"
#include "../native/desktop/windows/game_ui_authoring_model.hpp"
#include "../native/desktop/windows/game_ui_canvas_history.hpp"
#include <iostream>
#include <stdexcept>
using gameui::model::Json;
static unsigned checks=0;
static void check(bool ok,const char *message){++checks;if(!ok)throw std::runtime_error(message);}
static Json screen(){
    auto s=gameui::model::screen("screen",{400,300});auto n=gameui::model::node("text","text","root");
    n["rect"]["position"]={40,50};n["text"]=std::string("front\0tail",10);s["nodes"].push_back(n);return s;
}
static Json projection(){return {{"screenId","screen"},{"width",400},{"height",300},{"scale",1},{"nodes",Json::array({
    {{"id","root"},{"parent",""},{"type","container"},{"visible",true},{"rect",{0,0,400,300}},{"clip",{0,0,400,300}}},
    {{"id","text"},{"parent","root"},{"type","text"},{"visible",true},{"rect",{40,50,240,64}},{"clip",{0,0,400,300}}}
})}};}
static Json state(const Json &s,const std::string &revision="r1"){
    return {{"type","state"},{"projectRevision",revision},{"playing",false},{"gameUI",{{"version",1},{"referenceSize",{400,300}},{"screens",Json::array({s})},{"images",Json::array()}}}};
}
int main(){try{
    auto original=screen();const auto p=projection();gameui::CanvasInteraction session;
    check(!session.begin(true,true,1,80,80),"empty session accepts pointer");
    session.install(original,p,{800,600,2},"root",7);
    check(!session.begin(false,true,7,160,160),"Preparing/Error admits pointer");
    check(!session.begin(true,false,7,160,160),"stale/modal/saving state admits pointer");
    check(!session.begin(true,true,6,160,160),"previous displayed ticket admits pointer");
    check(!session.begin(true,true,7,700,500)&&session.core().selected()=="root","root drag admitted");
    check(session.begin(true,true,7,160,160)&&session.core().selected()=="text","current frame selection fails");
    session.select("text");check(session.core().active(),"selection refresh cancels same-node gesture");
    session.move(true,true,7,166,160);check(!session.core().moved(),"exact three DIP is not a click");
    check(!session.finish(true,true,7,166,160),"click changed draft");
    check(session.begin(true,true,7,160,160),"second gesture rejected");
    session.move(true,true,7,180,180);
    check(session.core().snapshot()==original&&session.core().moved(),"guide motion changed source snapshot");
    for(const auto &draw:session.core().overlayDraws())check(draw.texture.empty(),"overlay tries to allocate texture");
    auto edit=session.finish(true,true,7,200,180);
    check(edit&&edit->before==original,"release lacks exact starting screen");
    check(edit->after["nodes"][1]["rect"]["position"]==Json::array({60,60}),"release used incremental or double DPI delta");
    check(edit->after["nodes"][1]["text"]==original["nodes"][1]["text"],"geometry normalized embedded NUL text");
    check(!session.finish(true,true,7,200,180),"duplicate release applies twice");
    check(session.begin(true,true,7,160,160),"restart after release");
    session.move(true,false,7,180,180);check(!session.core().active(),"lost eligibility retains gesture");
    check(!session.finish(true,true,7,200,180),"cancelled eligibility later applies");
    session.begin(true,true,7,160,160);check(!session.finish(true,true,8,200,180),"stale frame release applies");
    session.begin(true,true,7,160,160);session.cancel();check(!session.finish(true,true,7,200,180),"capture/Escape cancellation applies");
    session.begin(true,true,7,160,160);session.select("root");check(!session.core().active(),"tree selection retains active gesture");
    session.begin(true,true,7,160,160);session.clear();check(!session.finish(true,true,7,200,180),"close/resize clear applies");
    session.install(original,p,{800,600,2},"text",9);session.begin(true,true,9,160,160);
    check(!session.finish(true,true,9,-40000,160)&&!session.core().error().empty(),"captured negative coordinate clamps instead of rejecting range");
    check(original==screen(),"session mutated source input");

    gameui::model::Draft draft;draft.load(state(original),"screen");draft.selectedNode="text";
    auto after=edit->after;auto wrong=original;wrong["name"]="external form";
    check(!draft.applyCanvas(wrong,after)&&draft.value==original,"snapshot mismatch replaces draft");
    auto other=after;other["id"]="other";check(!draft.applyCanvas(original,other),"different screen candidate accepted");
    check(!draft.applyCanvas(original,original),"no-op reported as a change");
    draft.stale=true;check(!draft.applyCanvas(original,after)&&draft.value==original,"stale applies geometry");draft.stale=false;
    draft.disconnected=true;check(!draft.applyCanvas(original,after),"disconnect applies geometry");draft.disconnected=false;
    draft.state["playing"]=true;check(!draft.applyCanvas(original,after),"playing applies geometry");draft.state["playing"]=false;
    check(draft.applyCanvas(original,after)&&draft.dirty()&&!draft.pending(),"canvas release does not remain local dirty draft");
    gameuiedit::History history;check(history.push(original,draft.value),"local history recording fails");
    auto request=draft.begin({{"type","gameUIScreenSet"},{"mode","replace"},{"screen",draft.value}},"save1");
    check(!draft.applyCanvas(after,original)&&draft.value==after,"pending host save allows geometry");
    auto ack=state(after,"r2");ack["gameUIReceipt"]={{"requestId","save1"},{"type","gameUIScreenSet"},{"projectRevision","r2"},{"screenId","screen"}};
    check(draft.receive(ack)&&draft.selectedNode=="text"&&!draft.dirty(),"own save ACK loses selected node");
    check(history.canUndo(draft.value),"identical saved screen loses matching history");
    gameui::CanvasState gpu;gpu.begin(123);check(gpu.phase()==gameui::CanvasState::Phase::Preparing,"fixture is not preparing");
    check(draft.applyCanvas(after,history.undo(draft.value)),"local undo blocked while GPU preparing");history.acceptUndo(draft.value);
    check(draft.dirty()&&draft.original==after&&draft.selectedNode=="text","undo overwrote saved original or selected ID");
    gpu.fail(123);check(draft.applyCanvas(original,history.redo(draft.value)),"redo blocked by GPU error");history.acceptRedo(draft.value);
    check(!draft.dirty()&&history.canUndo(draft.value),"redo does not return to saved screen");
    // All native history entry routes use this production callback boundary.
    // Native HWND dispatch/capture is reviewed separately, never simulated here.
    auto shown=p;shown["nodes"][1]["rect"]={60,60,240,64};
    session.install(after,shown,{800,600,2},"text",10);session.begin(true,true,10,200,160);
    auto cancel=[&]{const bool active=session.core().active();session.cancel();return active;};
    const auto count=history.count(),bytes=history.bytes();
    check(gameui::applyCanvasHistory(draft,history,false,false,cancel)==gameui::CanvasHistoryResult::GestureCancelled,"explicit undo during gesture also applies history");
    check(draft.value==after&&history.canUndo(after)&&!history.canRedo(after)&&history.count()==count&&history.bytes()==bytes,"gesture-only undo changes draft or history cursor");
    check(gameui::applyCanvasHistory(draft,history,false,false,cancel)==gameui::CanvasHistoryResult::Applied&&draft.value==original,"second undo request does not apply history");
    session.install(original,p,{800,600,2},"text",11);session.begin(true,true,11,160,160);
    check(gameui::applyCanvasHistory(draft,history,true,false,cancel)==gameui::CanvasHistoryResult::GestureCancelled,"explicit redo during gesture also applies history");
    check(draft.value==original&&history.canRedo(original)&&!history.canUndo(original),"gesture-only redo advances cursor");
    check(gameui::applyCanvasHistory(draft,history,true,false,cancel)==gameui::CanvasHistoryResult::Applied&&draft.value==after,"second redo request does not apply history");
    check(gameui::applyCanvasHistory(draft,history,true,false,cancel)==gameui::CanvasHistoryResult::Empty&&draft.value==after,"empty local redo does not remain local no-op");
    check(gameui::applyCanvasHistory(draft,history,false,true,cancel)==gameui::CanvasHistoryResult::Blocked&&draft.value==after&&history.canUndo(after),"modal gate consumes history cursor");
    auto value=draft.value;draft.receive({{"type","closed"}});check(!draft.applyCanvas(value,original)&&draft.value==value,"late geometry after disconnect applies");
    std::cout<<"{\"result\":\"PASS\",\"checks\":"<<checks<<",\"scope\":\"production frame interaction adapter, shared geometry/history and Windows draft commit/receipt; no HWND, capture or GPU execution\"}\n";
    return 0;
}catch(const std::exception &e){std::cerr<<e.what()<<'\n';return 1;}}
