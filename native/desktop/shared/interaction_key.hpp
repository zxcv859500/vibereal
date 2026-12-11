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

inline std::string fromMacKeyCode(unsigned int key) {
    switch (key) {
    case 0: return "KeyA";
    case 1: return "KeyS";
    case 2: return "KeyD";
    case 3: return "KeyF";
    case 4: return "KeyH";
    case 5: return "KeyG";
    case 6: return "KeyZ";
    case 7: return "KeyX";
    case 8: return "KeyC";
    case 9: return "KeyV";
    case 11: return "KeyB";
    case 12: return "KeyQ";
    case 13: return "KeyW";
    case 14: return "KeyE";
    case 15: return "KeyR";
    case 16: return "KeyY";
    case 17: return "KeyT";
    case 18: return "Digit1";
    case 19: return "Digit2";
    case 20: return "Digit3";
    case 21: return "Digit4";
    case 22: return "Digit6";
    case 23: return "Digit5";
    case 25: return "Digit9";
    case 26: return "Digit7";
    case 28: return "Digit8";
    case 29: return "Digit0";
    case 82: return "Digit0"; // keypad 0
    case 83: return "Digit1"; // keypad 1
    case 84: return "Digit2"; // keypad 2
    case 85: return "Digit3"; // keypad 3
    case 86: return "Digit4"; // keypad 4
    case 87: return "Digit5"; // keypad 5
    case 88: return "Digit6"; // keypad 6
    case 89: return "Digit7"; // keypad 7
    case 91: return "Digit8"; // keypad 8
    case 92: return "Digit9"; // keypad 9
    case 31: return "KeyO";
    case 32: return "KeyU";
    case 34: return "KeyI";
    case 35: return "KeyP";
    case 37: return "KeyL";
    case 38: return "KeyJ";
    case 40: return "KeyK";
    case 45: return "KeyN";
    case 46: return "KeyM";
    default: return {};
    }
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
