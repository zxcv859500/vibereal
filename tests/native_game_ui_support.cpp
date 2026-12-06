#include "../native/desktop/windows/game_ui_support.hpp"
#include <fstream>
#include <iostream>
#include <stdexcept>

int main(int argc, char **argv) {
    try {
        if (argc != 2) throw std::runtime_error("shared fixture path required");
        std::ifstream input(argv[1]);
        const auto cases = nlohmann::json::parse(input);
        unsigned passed = 0;
        for (const auto &scenario : cases) {
            const auto issue = gameuisupport::actionIssue(scenario.at("state"), scenario.at("action"));
            const auto expected = scenario.at("expected").is_null() ? std::string{} : scenario.at("expected").get<std::string>();
            if (issue != expected) throw std::runtime_error(scenario.at("name").get<std::string>());
            ++passed;
        }
        std::cout << "{\"passed\":" << passed << ",\"failed\":0}" << std::endl;
        return 0;
    } catch (const std::exception &error) {
        std::cerr << "FAIL " << error.what() << std::endl;
        return 1;
    }
}
