#include "../native/desktop/shared/state_machine_model.hpp"
#include <iostream>

using namespace behaviorui::statemachine;

static unsigned checks=0;
static void check(bool value,const char *message){++checks;if(!value)throw std::runtime_error(message);}

static Json machine(){return Json{{"id","door"},{"name","문"},{"variable","level:door_state"},{"initial","closed"},
    {"states",Json::array({
        Json{{"id","root"},{"name","문"},{"parentId",""}},
        Json{{"id","closed"},{"name","닫힘"},{"parentId","root"}},
        Json{{"id","open"},{"name","열림"},{"parentId","root"}}})}};}

int main(){
    try{
        Json logic={{"variables",Json::array({Json{{"id","door_state"},{"name","문 상태"},{"scope","level"},{"type","string"},{"initial","closed"},{"options",Json::array({"closed","open"})}}})}};
        auto chart=machine();
        auto leaves=leafIDs(chart);
        check(leaves==std::vector<std::string>({"closed","open"}),"leaf states must retain authoring order");
        synchronizeVariable(logic,chart);
        check(chart.at("initial")=="closed"&&logic.at("variables")[0].at("initial")=="closed","initial state must match variable initial");
        check(logic.at("variables")[0].at("options")==Json::array({"closed","open"}),"variable options must contain exactly leaf states");

        chart["states"][1]["parentId"]="";
        chart["states"][2]["parentId"]="closed";
        synchronizeVariable(logic,chart);
        check(chart.at("initial")=="root","a demoted initial must move to the first remaining leaf");
        check(logic.at("variables")[0].at("options")==Json::array({"root","open"}),"parent changes must remove non-leaf options");

        chart["states"][1]["parentId"]="root";
        chart["states"][2]["parentId"]="root";
        synchronizeVariable(logic,chart);
        check(chart.at("initial")=="closed"&&logic.at("variables")[0].at("options")==Json::array({"closed","open"}),"restored leaf must become selectable again");

        auto invalid=chart;invalid["states"][0]["parentId"]="closed";
        bool rejected=false;try{(void)leafIDs(invalid);}catch(...){rejected=true;}
        check(rejected,"cyclic parent graph must be rejected");
        invalid=chart;invalid["states"][1]["id"]="identifier-is-too-long";
        rejected=false;try{(void)leafIDs(invalid);}catch(...){rejected=true;}
        check(rejected,"state ID length must match the runtime contract");
        std::cout<<"PASS_CPU_STATE_MACHINE_MODEL checks="<<checks<<'\n';
        return 0;
    }catch(const std::exception &error){std::cerr<<"FAIL check "<<checks<<": "<<error.what()<<'\n';return 1;}
}
