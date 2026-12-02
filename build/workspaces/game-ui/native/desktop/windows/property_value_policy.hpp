#pragma once
#include "vendor/json.hpp"
#include <cerrno>
#include <cmath>
#include <cwchar>
#include <cwctype>
#include <limits>
#include <stdexcept>
#include <string>

namespace behaviorui::propertyvalue {
inline bool preserve(const nlohmann::json &field, bool touched, bool present) {
    return present && !touched && field.value("preserveUnchanged", false);
}
// Win32 EDIT text terminates at NUL. The opt-in UI form shows the complete
// string using a small reversible escape notation instead of hiding its tail.
inline std::string showNul(const std::string &s) {
    std::string out;
    for (char c : s) { if (c == '\0') out += "\\0"; else if (c == '\\') out += "\\\\"; else out += c; }
    return out;
}
inline std::string readNul(const std::string &s) {
    std::string out;
    for (size_t i = 0; i < s.size(); ++i) {
        if (s[i] != '\\') { out += s[i]; continue; }
        if (++i == s.size() || (s[i] != '0' && s[i] != '\\')) throw std::runtime_error("제어문자 표시 필드에서는 NUL을 \\0, 역슬래시를 \\\\로 입력하세요.");
        out += s[i] == '0' ? '\0' : '\\';
    }
    return out;
}
inline double finiteNumber(const std::wstring &text) {
    errno = 0; wchar_t *end = nullptr; const double value = std::wcstod(text.c_str(), &end);
    if (end == text.c_str() || !std::isfinite(value) || (errno == ERANGE && value == 0))
        throw std::runtime_error("유한 숫자로 표현할 수 있는 값을 입력하세요.");
    while (*end && std::iswspace(*end)) ++end;
    if (*end || size_t(end - text.c_str()) != text.size()) throw std::runtime_error("숫자 형식을 확인하세요.");
    // A nonzero subnormal is representable even when libc sets ERANGE.
    return value;
}
} // namespace behaviorui::propertyvalue
