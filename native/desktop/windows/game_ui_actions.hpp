#pragma once
#include "behavior_forms.hpp"
namespace gameui {
// Applies only to the caller's local candidate; cancel never promotes UI1.
bool editButtonActions(behaviorui::forms::Environment &,HWND,const Json &screen,const std::string &nodeID,Json &click,int &uiVersion,std::function<std::string()> current);
}
