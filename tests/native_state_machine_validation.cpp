#include "../native/desktop/windows/behavior_value_core.inc"
#include <iostream>

using namespace behaviorui::values;

static unsigned checks = 0;
static void check(bool ok, const char *message) {
    ++checks;
    if (!ok) throw std::runtime_error(message);
}

static Json fixture() {
    Json logic = {
        {"version", 9},
        {"variables", Json::array({Json{{"id", "state"}, {"name", "문 상태"}, {"scope", "level"},
            {"type", "string"}, {"initial", "closed"}, {"options", Json::array({"closed", "open"})}}})},
        {"signals", Json::array()}, {"functions", Json::array()},
        {"rules", Json::array({Json{{"id", "rule"}, {"name", "일반 규칙"}, {"event", Json{{"type", "start"}}},
            {"conditions", Json::array()}, {"actions", Json::array({Json{{"type", "message"}, {"text", "시작"}}})}}})},
        {"stateMachines", Json::array({Json{
            {"id", "door"}, {"name", "문 상태"}, {"variable", "level:state"}, {"initial", "closed"},
            {"states", Json::array({
                Json{{"id", "root"}, {"name", "문"}, {"parentId", ""}, {"onEnter", Json::array()}, {"onExit", Json::array()}},
                Json{{"id", "closed"}, {"name", "닫힘"}, {"parentId", "root"}, {"onEnter", Json::array({Json{{"type", "set"}, {"variable", "level:state"}, {"value", Json{{"kind", "literal"}, {"value", "closed"}}}}})}, {"onExit", Json::array()}},
                Json{{"id", "open"}, {"name", "열림"}, {"parentId", "root"}, {"onEnter", Json::array()}, {"onExit", Json::array()}}
            })},
            {"transitions", Json::array({Json{{"id", "open"}, {"name", "열기"}, {"from", "root"}, {"to", "open"},
                {"priority", 20}, {"event", Json{{"type", "start"}}}, {"conditions", Json::array()}, {"actions", Json::array()}}})}
        }})}
    };
    return logic;
}

int main() {
    try {
        Context base;
        auto logic = fixture();
        base.catalog = {
            {"events", Json::array({Json{{"id", "start"}, {"label", "시작"}}})},
            {"expressions", {{"maxDepth", 8}, {"maxNodes", 64}, {"operators", Json::array()},
                              {"properties", Json::array()}, {"safeProperties", Json::array()},
                              {"eventFields", Json::array()}}},
            {"actions", Json::array()}
        };
        check(validateLogic(logic, base).empty(), "valid hierarchical graph rejected");

        auto broken = logic;
        broken["variables"][0]["options"] = Json::array({"closed", "root"});
        check(!validateLogic(broken, base).empty(), "composite state accepted as a variable option");

        broken = logic;
        broken["stateMachines"][0]["initial"] = "root";
        broken["variables"][0]["initial"] = "root";
        broken["variables"][0]["options"] = Json::array({"closed", "open"});
        check(!validateLogic(broken, base).empty(), "composite state accepted as initial leaf");

        broken = logic;
        broken["stateMachines"][0]["states"][0]["parentId"] = "closed";
        check(!validateLogic(broken, base).empty(), "cyclic state hierarchy accepted");

        broken = logic;
        broken["stateMachines"][0]["transitions"][0]["to"] = "root";
        check(!validateLogic(broken, base).empty(), "transition to composite state accepted");

        broken = logic;
        broken["stateMachines"][0]["transitions"][0]["priority"] = -1;
        check(!validateLogic(broken, base).empty(), "negative transition priority accepted");

        broken = logic;
        broken["stateMachines"][0]["transitions"][0]["priority"] = 0.5;
        check(!validateLogic(broken, base).empty(), "fractional transition priority accepted");

        broken = logic;
        broken["stateMachines"][0]["transitions"][0]["event"]["type"] = "missing";
        check(!validateLogic(broken, base).empty(), "undeclared transition event accepted");

        broken = logic;
        broken["stateMachines"][0]["states"][1]["onEnter"][0]["variable"] = "level:missing";
        check(!validateLogic(broken, base).empty(), "invalid entry action accepted");

        broken = logic;
        broken["stateMachines"][0]["transitions"] = Json::array();
        for (int i = 0; i < 63; ++i) broken["stateMachines"][0]["transitions"].push_back(Json{
            {"id", "t" + std::to_string(i)}, {"name", "전이" + std::to_string(i)}, {"from", "root"}, {"to", "open"},
            {"priority", 0}, {"event", Json{{"type", "start"}}}, {"conditions", Json::array()}, {"actions", Json::array()}});
        check(validateLogic(broken, base).empty(), "128 expanded rules were rejected");
        broken["stateMachines"][0]["transitions"].push_back(Json{
            {"id", "overflow"}, {"name", "전이 초과"}, {"from", "root"}, {"to", "open"}, {"priority", 0},
            {"event", Json{{"type", "start"}}}, {"conditions", Json::array()}, {"actions", Json::array()}});
        check(!validateLogic(broken, base).empty(), "state-machine expansion beyond combined 128-rule limit accepted");

        std::cout << "PASS_CPU_STATE_MACHINE_VALIDATOR checks=" << checks << '\n';
        return 0;
    } catch (const std::exception &error) {
        std::cerr << "FAIL check " << checks << ": " << error.what() << '\n';
        return 1;
    }
}
