#include "../native/desktop/shared/game_ui_runtime.hpp"
#include "../native/desktop/shared/game_ui_scheduler.hpp"
#include "../native/desktop/windows/game_ui_presentation.hpp"
#include <iostream>
#include <stdexcept>
using namespace gameuiruntime;
static unsigned checks=0;
void check(bool value){++checks;if(!value)throw std::runtime_error("check "+std::to_string(checks));}
template<class F>void rejects(F action){bool rejected=false;try{action();}catch(const std::exception&){rejected=true;}check(rejected);}
Json projection(){return {{"screenId","hud"},{"modal",false},{"width",100},{"height",100},{"scale",1},{"nodes",Json::array({
    {{"id","root"},{"name","root"},{"type","container"},{"parent",""},{"rect",{0,0,100,100}},{"clip",{0,0,100,100}},{"visible",true},{"enabled",true},{"hitTest","none"},{"layout","canvas"},{"gap",0},{"padding",{0,0,0,0}},{"background","#00000000"}},
    {{"id","button"},{"name","button"},{"type","button"},{"parent","root"},{"rect",{0,0,50,30}},{"clip",{0,0,100,100}},{"visible",true},{"enabled",true},{"hitTest","auto"},{"text","ok"},{"resolvedText","ok"},{"fontSize",16},{"color","#ffffffff"},{"align","left"},{"wrap",false},{"background","#00000000"}}
})}};}
Json frame(unsigned sequence=1,std::string phase="playing",unsigned viewport=1){return {{"visitEpoch","visit"},{"resourceRevision",1},{"poses",Json::array()},{"ui",{
    {"version",1},{"visitEpoch","visit"},{"resourceRevision",1},{"frame",sequence},{"viewportRevision",viewport},{"phase",phase},{"processedSeq",0},{"transition",nullptr},{"failure",nullptr},{"blocksGameplay",phase!="playing"},{"projections",Json::array({projection()})}
}}};}
Catalog catalog(){return parseCatalog({{"version",1},{"images",Json::array()},{"referenceSize",{100,100}}});}
Json ack(unsigned seq,std::string phase="playing"){return {{"type","runtimeUIAck"},{"visitEpoch","visit"},{"resourceRevision",1},{"ack",{{"seq",seq},{"visitEpoch","visit"},{"status","applied"},{"phase",phase}}}};}
int main(){try{
    const auto shown=gameui::d3dPresentation(0),occluded=gameui::d3dPresentation(0x087A0001),otherSuccess=gameui::d3dPresentation(1),failure=gameui::d3dPresentation(int32_t(0x887A0005u));
    check(shown.succeeded&&shown.displayed);check(occluded.succeeded&&!occluded.displayed);check(otherSuccess.succeeded&&!otherSuccess.displayed);check(!failure.succeeded&&!failure.displayed);

    auto journalProjection=projection();journalProjection["nodes"][1]["bindings"]={{"text",{{"variable","game:questLog"},{"type","stringList"},{"fallback",Json::array({"Find the key","Return to the keeper"})}}}};
    journalProjection["nodes"][1]["resolvedText"]="Find the key\nReturn to the keeper";
    auto journalFrame=frame();journalFrame["ui"]["projections"]=Json::array({journalProjection});
    Controller journal;journal.prepare("visit",1,catalog(),100,100);check(bool(journal.offer(journalFrame)));
    auto badJournalFrame=journalFrame;badJournalFrame["ui"]["projections"][0]["nodes"][1]["bindings"]["text"]["fallback"]=Json::array({"1","2","3","4","5","6","7","8","9"});
    Controller badJournal;badJournal.prepare("visit",1,catalog(),100,100);rejects([&]{badJournal.offer(badJournalFrame);});

    Controller c;c.prepare("visit",1,catalog(),100,100);check(c.enabled()&&c.blocked());check(c.viewportACK().at("revision")==1);check(!c.pointerDown(5,5));check(!c.intent("pause"));
    auto first=c.offer(frame());check(first&&first->world.count("ui")==0);check(c.blocked());gameuipaint::prepareScreens(first->projections,c.catalog().images,100,100);c.display(first);check(c.ready()&&!c.blocked());
    check(c.pointerDown(5,5));auto second=c.offer(frame(2));c.display(second);auto command=c.pointerUp(5,5);check(command&&command->at("command").at("frame")==1&&command->at("command").at("seq")==1);check(!c.pointerUp(5,5));
    check(c.ack(ack(1)));check(!c.ack(ack(1)));auto altered=ack(1);altered["ack"]["phase"]="paused";rejects([&]{c.ack(altered);});rejects([&]{c.ack(ack(3));});
    auto pause=c.intent("pause");check(pause&&pause->at("command").at("seq")==2);check(c.pointerDown(5,5));check(c.ack(ack(2,"paused")));check(!c.pointerUp(5,5));
    auto pauseFrame=frame(3,"paused");pauseFrame["ui"]["processedSeq"]=2;auto paused=c.offer(pauseFrame);c.display(paused);check(c.blocked()&&c.ready());check(c.pointerDown(5,5));auto resize=c.resize(200,100);check(resize&&resize->at("viewportRevision")==2);check(c.initialViewportACK()==Json({{"width",100},{"height",100},{"revision",1}}));check(!c.pointerUp(5,5)&&!c.ready());check(!c.offer(frame(4)));
    auto resized=frame(5,"playing",2);resized["ui"]["projections"][0]["width"]=200;resized["ui"]["processedSeq"]=2;auto current=c.offer(resized);c.display(current);check(c.ready());rejects([&]{c.display(first);});rejects([&]{c.offer(resized);});
    c.resize(0,0);check(c.initialViewportACK().at("revision")==1&&c.initialViewportACK().at("width")==100);check(!c.ready()&&!c.intent("pause"));check(c.resize(200,100)->at("viewportRevision")==3);
    auto bad=frame(6,"playing",3);bad["ui"]["projections"][0]["width"]=200;bad["ui"]["extra"]=true;rejects([&]{c.offer(bad);});bad["ui"].erase("extra");bad["ui"]["processedSeq"]=100;rejects([&]{c.offer(bad);});bad["ui"]["processedSeq"]=2;bad["ui"]["blocksGameplay"]=true;rejects([&]{c.offer(bad);});
    rejects([&]{parseCatalog({{"version",1},{"referenceSize",{100,100}},{"images",Json::array({{{"id","bad"},{"name","bad"},{"png","AAAA"}}})}});});
    c.stop();rejects([&]{c.initialViewportACK();});check(!c.enabled()&&!c.ack(ack(2)));check(!c.pointerDown(5,5));
    // A completed old drawable cannot roll an acknowledged pause phase back.
    Controller frontier;frontier.prepare("visit",1,catalog(),100,100);auto frontierShown=frontier.offer(frame());frontier.display(frontierShown);check(bool(frontier.intent("pause")));auto oldInFlight=frontier.offer(frame(2));check(frontier.ack(ack(1,"paused")));frontier.display(oldInFlight);check(frontier.phase()=="paused"&&!frontier.ready());check(!frontier.pointerDown(5,5));auto caught=frame(3,"paused");caught["ui"]["processedSeq"]=1;frontier.display(frontier.offer(caught));check(frontier.ready()&&frontier.phase()=="paused");
    Controller otherController;otherController.prepare("visit",1,catalog(),100,100);rejects([&]{otherController.display(frontierShown);});frontier.stop();frontier.prepare("visit",1,catalog(),100,100);rejects([&]{frontier.display(frontierShown);});
    auto subtype=frame();subtype["ui"]["projections"][0]["nodes"][0]["fontSize"]=24;rejects([&]{frontier.offer(subtype);});
    Controller queue;queue.prepare("visit",1,catalog(),100,100);queue.display(queue.offer(frame()));
    for(unsigned i=1;i<=64;++i){auto next=queue.intent("pause");check(next&&next->at("command").at("seq")==i);}rejects([&]{queue.intent("pause");});check(queue.ack(ack(1)));check(queue.intent("pause")->at("command").at("seq")==65);
    auto modal=frame();modal["ui"]["projections"][0]["modal"]=true;modal["ui"]["blocksGameplay"]=true;Controller hud;hud.prepare("visit",1,catalog(),100,100);hud.display(hud.offer(modal));check(hud.ready()&&hud.blocked()&&hud.phase()=="playing");
    rejects([&]{parseCatalog({{"version",1},{"referenceSize",{4097,100}},{"images",Json::array()}});});
    // Owner-local newest pending and an admitted active/result are independent.
    gameuischeduler::Scheduler scheduler;auto owner=gameuischeduler::Owner{gameuischeduler::nextOwner(),1},other=gameuischeduler::Owner{gameuischeduler::nextOwner(),1};
    auto a=scheduler.request(owner);auto lease=scheduler.begin(a);check(bool(lease)&&!lease.cancelled());auto b=scheduler.request(other);auto a2=scheduler.request(owner);auto a3=scheduler.request(owner);
    check(!scheduler.pending(a2)&&scheduler.pending(a3)&&scheduler.valid(a)&&!lease.cancelled());check(!scheduler.begin(b));check(gameuibudget::processLedger().snapshot().cpuBusy);
    auto held=std::move(lease);check(!lease&&held);check(!scheduler.begin(b));held.release();check(!gameuibudget::processLedger().snapshot().cpuBusy);auto next=scheduler.begin(b);check(bool(next)&&!scheduler.begin(a3));next.release();auto last=scheduler.begin(a3);check(bool(last));
    scheduler.cancel(owner);check(last.cancelled());rejects([&]{scheduler.request(owner);});check(last.cancelled());check(gameuibudget::processLedger().snapshot().cpuBusy);last.release();check(!gameuibudget::processLedger().snapshot().cpuBusy);scheduler.cancel(other);
    std::cout<<"PASS "<<checks<<" checks\n";return 0;
}catch(const std::exception &e){std::cerr<<"FAIL "<<e.what()<<"\n";return 1;}}
