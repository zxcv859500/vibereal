#pragma once
#include "behavior_forms.hpp"
namespace behaviorui {
bool editFunction(forms::Environment &,HWND,const Json &logic,Json &definition,const Json &projectFunctions = Json::array(),bool project = false);
}
