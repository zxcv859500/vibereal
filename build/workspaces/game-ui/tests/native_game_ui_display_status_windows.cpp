#include "../native/desktop/windows/game_ui_display_status.hpp"
#include <iostream>
using namespace gameuiruntime;
unsigned checks=0;void check(bool ok){++checks;if(!ok)throw std::runtime_error("check "+std::to_string(checks));}
Json frame(unsigned number,unsigned viewport=1){return {{"visitEpoch","visit"},{"resourceRevision",1},{"poses",Json::array()},{"status",{{"message",std::to_string(number)}}},{"ui",{{"version",1},{"visitEpoch","visit"},{"resourceRevision",1},{"frame",number},{"viewportRevision",viewport},{"phase","playing"},{"processedSeq",0},{"transition",nullptr},{"failure",nullptr},{"blocksGameplay",false},{"projections",Json::array()}}}};}
int main(){try{Controller control;gameui::DisplayStatus status;control.prepare("visit",1,parseCatalog({{"version",1},{"images",Json::array()},{"referenceSize",{100,100}}}),100,100);
    auto a=control.offer(frame(1));check(!status.accept(control,a));control.display(a);check(status.accept(control,a));check(!status.accept(control,a));
    auto b=control.offer(frame(2));check(!status.accept(control,b));check(control.displayed()->world.at("status").at("message")=="1");control.display(b);check(status.accept(control,b));check(!status.accept(control,a));
    control.resize(200,200);auto c=control.offer(frame(3,2));check(!status.accept(control,c));control.display(c);check(status.accept(control,c));check(!status.accept(control,b));control.stop();check(!status.accept(control,c));status.clear();check(!status.accept(control,c));
    std::cout<<"PASS "<<checks<<" checks\n";return 0;}catch(const std::exception &e){std::cerr<<"FAIL "<<e.what()<<"\n";return 1;}}
