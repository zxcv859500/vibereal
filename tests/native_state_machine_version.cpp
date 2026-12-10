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
    logic["version"] = 10;
    logic["stateMachines"] = Json::array();
    Json impulse = {{"type", "impulse"}, {"target", Json{{"kind", "actor"}, {"actor", "ball"}}}, {"value", Json::array({1, 0, 0})}};
    logic["rules"] = Json::array({Json{{"event", Json{{"type", "start"}}}, {"conditions", Json::array()}, {"actions", Json::array({impulse})}}});
    if (minimumVersion(logic, context) != 11) return 10;
    Json velocity = {{"type", "setVelocity"}, {"target", Json{{"kind", "actor"}, {"actor", "ball"}}}, {"value", Json::array({3, 0, 0})}};
    logic["version"] = 11;
    logic["rules"] = Json::array({Json{{"event", Json{{"type", "start"}}}, {"conditions", Json::array()}, {"actions", Json::array({velocity})}}});
    if (minimumVersion(logic, context) != 12) return 11;
    Json angular = {{"type", "setAngularVelocity"}, {"target", Json{{"kind", "actor"}, {"actor", "ball"}}}, {"value", Json::array({0, 90, 0})}};
    logic["version"] = 12;
    logic["rules"] = Json::array({Json{{"event", Json{{"type", "start"}}}, {"conditions", Json::array()}, {"actions", Json::array({angular})}}});
    if (minimumVersion(logic, context) != 13) return 12;
    Json force = {{"type", "applyForce"}, {"target", Json{{"kind", "actor"}, {"actor", "ball"}}}, {"value", Json::array({4, 0, 0})}};
    logic["version"] = 13;
    logic["rules"] = Json::array({Json{{"event", Json{{"type", "start"}}}, {"conditions", Json::array()}, {"actions", Json::array({force})}}});
    if (minimumVersion(logic, context) != 14) return 13;
    logic["rules"] = Json::array({Json{{"event", Json{{"type", "update"}}}, {"conditions", Json::array()}, {"actions", Json::array({force})}}});
    if (minimumVersion(logic, context) != 14) return 14;
    logic["rules"] = Json::array();
    logic["stateMachines"] = Json::array({Json{{"states", Json::array()}, {"transitions", Json::array({Json{{"event", Json{{"type", "update"}}}, {"conditions", Json::array()}, {"actions", Json::array()}}})}}});
    if (minimumVersion(logic, context) != 14) return 15;
    Json respawn = {{"type", "respawn"}, {"target", Json{{"kind", "actor"}, {"actor", "ball"}}}};
    logic["version"] = 14;
    logic["rules"] = Json::array({Json{{"event", Json{{"type", "start"}}}, {"conditions", Json::array()}, {"actions", Json::array({respawn})}}});
    if (minimumVersion(logic, context) != 15) return 16;
    Json setpoint = {{"type", "setRespawnPoint"}, {"target", Json{{"kind", "actor"}, {"actor", "ball"}}}};
    logic["version"] = 15;
    logic["rules"] = Json::array({Json{{"event", Json{{"type", "start"}}}, {"conditions", Json::array()}, {"actions", Json::array({setpoint})}}});
    if (minimumVersion(logic, context) != 16) return 17;
    std::cout << "PASS: Windows native promotion preserves format-9 graphs and promotes overlaps to 10, impulse to 11, setVelocity to 12, setAngularVelocity to 13, applyForce/update to 14, respawn to 15, and setRespawnPoint to 16\n";
    return 0;
}
