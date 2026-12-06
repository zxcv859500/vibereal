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
    std::cout << "PASS: Windows native promotion preserves explicit format-9 state-machine declarations\n";
    return 0;
}
