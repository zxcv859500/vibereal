#pragma once
#include "behavior_core.hpp"
#include "transport.hpp"

namespace behaviorui::values {
std::wstring summary(const Json &value);
std::wstring summary(const Json &value, const Context &context);
bool edit(HWND owner, HINSTANCE instance, HFONT font, int dpi, const Context &context,
          const Json &field, Json &value);
}
