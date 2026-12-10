#pragma once
#include "behavior_core.hpp"
#include <vector>
namespace gameui::actions {
using Json = nlohmann::json;
struct Contexts {
    behaviorui::values::Context choices;
    std::vector<behaviorui::values::Context> levels;
    std::vector<std::string> names;
    std::vector<Json> screenTargets;
};
// Pure model: host metadata and draft levels are read-only. No fabricated
// chooser declarations are written into a screen, action, or project.
Contexts contexts(const Json &state,const Json &screen);
std::string validate(const Json &click,const Contexts &);
std::string validateScreen(const Json &screen,const Json &state);
const std::vector<std::pair<std::string,std::string>> &intents();
}
