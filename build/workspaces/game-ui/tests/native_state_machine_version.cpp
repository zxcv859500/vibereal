#include "../native/desktop/windows/behavior_core.hpp"
#include <iostream>

using namespace behaviorui::values;

int main() {
    Context context;
    Json logic = {{"version", 3}, {"variables", Json::array()}, {"rules", Json::array()}};
    if (minimumVersion(logic, context) != 3) return 1;
    logic["stateMachines"] = Json::array();
    if (minimumVersion(logic, context) != 9) return 2;
    logic["stateMachines"].push_back(Json{{"id", "door"}});
    if (minimumVersion(logic, context) != 9) return 3;
    logic["variables"] = Json::array({Json{{"type", "actor"}}});
    if (minimumVersion(logic, context) != 9) return 4;
    logic["variables"] = Json::array({Json{{"type", "record"}}});
    if (minimumVersion(logic, context) != 9) return 5;
    logic.erase("stateMachines");
    logic["version"] = 9;
    if (minimumVersion(logic, context) != 9) return 6;
    Json overlap = {{"kind", "operation"}, {"op", "overlaps"}, {"args", Json::array({Json{{"kind", "actor"}, {"actor", "a"}}, Json{{"kind", "actor"}, {"actor", "b"}}})}};
    Json action = {{"type", "set"}, {"variable", "level:touching"}, {"value", overlap}};
    logic["rules"] = Json::array({Json{{"event", Json{{"type", "start"}}}, {"conditions", Json::array()}, {"actions", Json::array({action})}}});
    if (minimumVersion(logic, context) != 10) return 7;
    logic["version"] = 9;
    logic["stateMachines"] = Json::array({Json{{"states", Json::array({Json{{"onEnter", Json::array({action})}, {"onExit", Json::array()}}})}, {"transitions", Json::array()}}});
    logic["rules"] = Json::array();
    if (minimumVersion(logic, context) != 10) return 8;
    Json transition = {{"event", Json{{"type", "start"}}}, {"conditions", Json::array({Json{{"variable", "level:touching"}, {"op", "eq"}, {"value", overlap}}})}, {"actions", Json::array()}};
    logic["stateMachines"] = Json::array({Json{{"states", Json::array()}, {"transitions", Json::array({transition})}}});
    if (minimumVersion(logic, context) != 10) return 9;
    std::cout << "PASS: Windows native promotion preserves format-9 graphs and promotes rule/state-machine overlaps to format 10\n";
    return 0;
}
