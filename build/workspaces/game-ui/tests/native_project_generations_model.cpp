#include "../native/desktop/shared/project_generations_model.hpp"
#include <functional>
#include <iostream>

using namespace projectgenerations;
static unsigned checks = 0;
void check(bool value, const char *why) { ++checks; if (!value) throw std::runtime_error(why); }
void rejects(const std::function<void()> &run, const char *why) {
    bool caught = false; try { run(); } catch (const std::exception &) { caught = true; }
    check(caught, why);
}
std::string id(char digit) { return std::string(64, digit); }
Json item(std::string identifier, std::string name, std::int64_t size = 4096) {
    return {{"id", std::move(identifier)}, {"name", std::move(name)},
            {"createdAt", "2026-12-06T00:00:00Z"}, {"sizeBytes", size}};
}
Json packet(Json generations, bool unavailable = false) {
    return {{"type", "projectGenerations"}, {"generations", std::move(generations)},
            {"currentProjectUnavailable", unavailable}};
}
int main() {
    try {
        Model model;
        check(model.receive(packet(Json::array({item(id('a'), "첫 세대"), item(id('b'), "둘째 세대")}))),
              "valid candidate list rejected");
        check(model.hasCandidates() && !model.currentProjectUnavailable() && model.generations().size() == 2,
              "valid candidate list was not stored");
        const auto request = model.restoreRequest(id('a'), "recover_1");
        check(request == Json({{"type", "projectGenerationRestore"}, {"generationId", id('a')},
                               {"generationRequestId", "recover_1"}}),
              "restore command shape changed");
        check(model.listRequest() == Json({{"type", "projectGenerationsList"}}), "list command shape changed");
        model.receive(packet(Json::array({item(id('c'), "복구", 4096)}), true));
        check(model.currentProjectUnavailable() && model.hasCandidates(),
              "corrupt startup candidate state was lost");
        rejects([&] { model.restoreRequest("../project.json", "recover_2"); }, "unknown generation path accepted");
        rejects([&] { model.restoreRequest(id('a'), "../project.json"); }, "invalid request correlation ID accepted");

        check(!model.receive(packet(Json::array({item(std::string(64, 'A'), "대문자 ID")}))) && !model.hasCandidates(),
              "uppercase generation ID accepted or stale candidates retained");
        check(!model.receive(packet(Json::array({item(id('a'), "첫 세대"), item(id('a'), "중복")}))),
              "duplicate generation ID accepted");
        check(!model.receive(packet(Json::array({item(id('a'), "큰 파일", MaxGenerationBytes + 1)}))),
              "oversized generation accepted");
        Json overBudget = Json::array();
        for (char digit = 'a'; digit < 'f'; ++digit) overBudget.push_back(item(id(digit), "budget", 30LL << 20));
        check(!model.receive(packet(overBudget)), "generation list exceeded aggregate byte limit");
        check(!model.receive(packet(Json::array({item(id('a'), std::string(513, 'x'))}))),
              "oversized generation name accepted");
        Json extra = packet(Json::array({item(id('a'), "세대")})); extra["credential"] = "secret";
        check(!model.receive(extra), "unknown credential-bearing field accepted");
        std::cout << "PASS " << checks << " native project generation model checks\n";
        return 0;
    } catch (const std::exception &error) {
        std::cerr << "FAIL after " << checks << ": " << error.what() << '\n';
        return 1;
    }
}
