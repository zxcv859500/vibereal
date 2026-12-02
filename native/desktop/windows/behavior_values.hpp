#pragma once
#include "transport.hpp"

namespace behaviorui::values {
struct Context {
    Json catalog, variables, signals, event;
    Json objects = Json::array(), functions = Json::array(), parameters = Json::array();
    bool function = false;
    std::string returnType = "void";
    Json projectFunctions = Json::array();
    bool projectFunction = false;
    // Authoring-only input declarations, never serialized into behavior logic.
    Json prefabInputs = Json::object();
};
Context withPrefabInputs(Context context, const Json &inputs);
std::wstring summary(const Json &value);
std::wstring summary(const Json &value, const Context &context);
std::string typeOf(const Json &value, const Context &context);
std::string validate(const Json &value, const std::string &expected, const Context &context,
                     const Json &options = Json::array());
std::string validateRule(const Json &rule, const Json &variables, const Json &signals, const Json &catalog);
std::string validateRule(const Json &rule, const Context &context);
bool requiresV2(const Json &logic);
Context functionContext(Context context, const Json &definition, bool project = false);
const Json *resolveFunction(const Context &, const Json &call);
Json duplicateFunction(const Json &, const std::string &newID, bool project);
std::string validateActor(const Json &value, const Context &context, bool collision = false,
                          const Json &requirements = Json::array());
std::string validateParameter(const Json &parameter);
std::string validateField(const Json &value, const Json &field, const Context &context);
std::string validateActions(const Json &actions, const Context &context, bool requireReturn = false);
std::string validateLogic(const Json &logic, const Context &context);
int minimumVersion(const Json &logic);
bool edit(HWND owner, HINSTANCE instance, HFONT font, int dpi, const Context &context,
          const Json &field, Json &value);
}
