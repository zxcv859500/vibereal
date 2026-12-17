#pragma once
#include "vendor/json.hpp"
#include <string>
using Json = nlohmann::json;

namespace behaviorui::values {
struct Context {
    Json catalog, variables, signals, event;
    Json objects = Json::array(), functions = Json::array(), parameters = Json::array();
    Json audioAssets = Json::array();
    Json audioAssetOptions = Json::array();
    bool function = false;
    std::string returnType = "void";
    Json returnSchema;
    Json projectFunctions = Json::array();
    bool projectFunction = false;
    // Authoring-only input declarations, never serialized into behavior logic.
    Json prefabInputs = Json::object();
    Json prefabs = Json::array(), levels = Json::array();
    std::string levelId;
    // Opt-in for authored UI actions; ordinary rules/functions keep their policy.
    bool uiAction = false, uiExplicitLevels = false;
    Json uiSourceLevels = Json::array();
};
Context withPrefabInputs(Context context, const Json &inputs);
std::string typeOf(const Json &value, const Context &context);
bool collectionDescriptorMatches(const Json &value, const Json &destination, const Context &context);
std::string validate(const Json &value, const std::string &expected, const Context &context,
                     const Json &options = Json::array());
std::string validateRule(const Json &rule, const Json &variables, const Json &signals, const Json &catalog);
std::string validateRule(const Json &rule, const Context &context);
bool requiresV2(const Json &logic);
Context functionContext(Context context, const Json &definition, bool project = false);
const Json *resolveFunction(const Context &, const Json &call);
Json duplicateFunction(const Json &, const std::string &newID, bool project);
std::string validateActor(const Json &value, const Context &context, bool collision = false,
                          const Json &requirements = Json::array(), bool nullable = false);
std::string validateParameter(const Json &parameter);
std::string validateField(const Json &value, const Json &field, const Context &context);
std::string validateActions(const Json &actions, const Context &context, bool requireReturn = false);
std::string validateLogic(const Json &logic, const Context &context);
int minimumVersion(const Json &logic, const Context &context = Context{});
Json properties(const Context &context);
const Json *property(const Context &context, const std::string &id);
std::string validateSpawn(const Json &action, const Context &context);
}
