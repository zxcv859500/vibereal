#pragma once
#include "vendor/json.hpp"
#include <string>

namespace gameuisupport {
inline bool explicitlyFalse(const nlohmann::json &state, const char *field) {
    const auto found = state.find(field);
    return found != state.end() && found->is_boolean() && !found->get<bool>();
}

// Missing additive metadata preserves compatibility with an older host.
inline std::string actionIssue(const nlohmann::json &state, const std::string &action) {
    std::string fallback;
    if (action == "play" || action == "playGame") {
        if (!explicitlyFalse(state, "playSupported")) return {};
        fallback = "현재 프로젝트는 플레이를 지원하지 않습니다.";
    } else if (action == "exportNative") {
        if (!explicitlyFalse(state, "nativeExportSupported")) return {};
        fallback = "현재 프로젝트는 네이티브 게임 내보내기를 지원하지 않습니다.";
    } else if (action == "export") {
        if (!explicitlyFalse(state, "htmlExportSupported")) return {};
        if (!explicitlyFalse(state, "nativeExportSupported"))
            return "현재 프로젝트의 HTML 내보내기는 지원하지 않습니다. 프로젝트 메뉴의 네이티브 게임 내보내기를 사용하세요.";
        fallback = "현재 프로젝트는 HTML 및 네이티브 게임 내보내기를 지원하지 않습니다.";
    } else return {};
    const auto support = state.find("gameUISupport");
    if (support != state.end() && support->is_object()) {
        const auto message = support->find("message");
        if (message != support->end() && message->is_string() && !message->get_ref<const std::string &>().empty())
            return message->get<std::string>();
    }
    return fallback;
}
} // namespace gameuisupport
