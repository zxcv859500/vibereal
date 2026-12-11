#include "../native/desktop/shared/interaction_key.hpp"

#include <algorithm>
#include <iostream>

int main() {
    auto choices = interactionkey::choices();
    if (choices.empty() || std::find(choices.begin(), choices.end(), "KeyE") == choices.end() ||
        std::find(choices.begin(), choices.end(), "Digit9") == choices.end())
        return 1;
    for (const auto &code : {"KeyW", "KeyA", "KeyS", "KeyD", "KeyR", "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight", "Space"}) {
        if (interactionkey::valid(code) || std::find(choices.begin(), choices.end(), code) != choices.end()) return 2;
    }
    if (!interactionkey::valid("KeyQ") || !interactionkey::valid("Digit4") ||
        interactionkey::fromAscii("q") != "KeyQ" || interactionkey::fromAscii("4") != "Digit4" ||
        interactionkey::fromAscii("!") != "" || interactionkey::fromVirtualKey('Q') != "KeyQ" ||
        interactionkey::fromVirtualKey('4') != "Digit4" || interactionkey::fromVirtualKey(0x64) != "Digit4" ||
        interactionkey::fromMacKeyCode(12) != "KeyQ" || interactionkey::fromMacKeyCode(0) != "KeyA" ||
        interactionkey::fromMacKeyCode(21) != "Digit4" || interactionkey::fromMacKeyCode(86) != "Digit4" ||
        interactionkey::fromMacKeyCode(82) != "Digit0" || interactionkey::fromMacKeyCode(92) != "Digit9" ||
        interactionkey::fromMacKeyCode(49) != "" ||
        interactionkey::label("Digit4") != "4")
        return 3;
    std::cout << "PASS native interaction key model: " << choices.size() << " available bindings\n";
    return 0;
}
