#pragma once

#include <string>
#include <vector>

namespace interactionkey {

inline bool reserved(const std::string &code) {
    return code == "KeyW" || code == "KeyA" || code == "KeyS" || code == "KeyD" || code == "KeyR" ||
           code == "ArrowUp" || code == "ArrowDown" || code == "ArrowLeft" || code == "ArrowRight" ||
           code == "Space";
}

inline bool valid(const std::string &code) {
    if (reserved(code)) return false;
    if (code.size() == 4 && code.compare(0, 3, "Key") == 0)
        return code[3] >= 'A' && code[3] <= 'Z';
    if (code.size() == 6 && code.compare(0, 5, "Digit") == 0)
        return code[5] >= '0' && code[5] <= '9';
    return false;
}

inline std::string fromAscii(const std::string &value) {
    if (value.size() != 1) return {};
    char c = value[0];
    if (c >= 'a' && c <= 'z') c = char(c - 'a' + 'A');
    if (c >= 'A' && c <= 'Z') return std::string("Key") + c;
    if (c >= '0' && c <= '9') return std::string("Digit") + c;
    return {};
}

inline std::string fromVirtualKey(unsigned int key) {
    if (key >= 0x60 && key <= 0x69) return std::string("Digit") + char('0' + key - 0x60); // VK_NUMPAD0..9
    if ((key >= 'A' && key <= 'Z') || (key >= '0' && key <= '9'))
        return fromAscii(std::string(1, char(key)));
    return {};
}

inline std::vector<std::string> choices() {
    std::vector<std::string> result;
    for (char c = 'A'; c <= 'Z'; ++c) {
        std::string code = std::string("Key") + c;
        if (valid(code)) result.push_back(code);
    }
    for (char c = '0'; c <= '9'; ++c) result.push_back(std::string("Digit") + c);
    return result;
}

inline std::string label(const std::string &code) {
    return valid(code) ? std::string(1, code.back()) : std::string("E");
}

} // namespace interactionkey
