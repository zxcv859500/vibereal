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
Json item(std::string identifier, std::string name, std::int64_t size = 4096,
          std::string kind = "automatic", std::string label = "") {
    Json value{{"id", std::move(identifier)}, {"kind", std::move(kind)}, {"name", std::move(name)},
               {"createdAt", "2026-12-06T00:00:00Z"}, {"sizeBytes", size}};
    if (!label.empty()) value["label"] = std::move(label);
    return value;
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
        const auto request = model.restoreRequest(id('a'), "automatic", "recover_1");
        check(request == Json({{"type", "projectGenerationRestore"}, {"generationId", id('a')},
                               {"generationKind", "automatic"},
                               {"generationRequestId", "recover_1"}}),
              "restore command shape changed");
        check(model.listRequest() == Json({{"type", "projectGenerationsList"}}), "list command shape changed");
        model.receive(packet(Json::array({item(id('c'), "복구", 4096)}), true));
        check(model.currentProjectUnavailable() && model.hasCandidates(),
              "corrupt startup candidate state was lost");
        rejects([&] { model.restoreRequest("../project.json", "automatic", "recover_2"); }, "unknown generation path accepted");
        rejects([&] { model.restoreRequest(id('a'), "automatic", "../project.json"); }, "invalid request correlation ID accepted");

        model.receive(packet(Json::array({item(id('b'), "현재 프로젝트")})));
        check(model.canCreateCheckpoint(), "loaded project did not allow named checkpoint creation");
        const auto create = model.createRequest("첫 배포 전", "checkpoint_save_1");
        check(create == Json({{"type", "projectGenerationCreate"}, {"generationName", "첫 배포 전"},
                              {"generationRequestId", "checkpoint_save_1"}}), "checkpoint create command shape changed");
        model.receive(packet(Json::array({item(id('c'), "프로젝트", 4096, "checkpoint", "첫 배포 전")}), false));
        check(model.generations().size() == 1 && model.generations()[0].label == "첫 배포 전", "named checkpoint label was lost");
        const auto erase = model.deleteRequest(id('c'), "checkpoint", "checkpoint_delete_1");
        check(erase == Json({{"type", "projectGenerationDelete"}, {"generationId", id('c')},
                             {"generationKind", "checkpoint"}, {"generationRequestId", "checkpoint_delete_1"}}),
              "checkpoint delete command shape changed");
        rejects([&] { model.deleteRequest(id('c'), "automatic", "checkpoint_delete_2"); }, "automatic generation deletion accepted");
        model.receive(packet(Json::array(), true));
        check(!model.canCreateCheckpoint(), "corrupt startup allowed checkpoint creation");
        rejects([&] { model.createRequest("복구 전", "checkpoint_save_2"); }, "unavailable project accepted checkpoint creation");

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
        check(!model.receive(packet(Json::array({item(id('a'), "라벨", 4096, "checkpoint", std::string(321, 'x'))}))),
              "oversized checkpoint label accepted");
        check(!model.receive(packet(Json::array({item(id('a'), "종류 오류", 4096, "unknown")}))),
              "unknown recovery point kind accepted");
        Json tooManyCheckpoints = Json::array();
        for (int i = 0; i < int(MaxCheckpoints + 1); ++i) tooManyCheckpoints.push_back(item(id(char('a' + i)), "checkpoint", 4096, "checkpoint", "named"));
        check(!model.receive(packet(tooManyCheckpoints)), "checkpoint count limit was not enforced");
        Json tooManyGenerations = Json::array();
        for (int i = 0; i < int(MaxGenerations + 1); ++i) tooManyGenerations.push_back(item(id(char('a' + i)), "automatic"));
        check(!model.receive(packet(tooManyGenerations)), "automatic generation count limit was not enforced");
        Json wrongResponse = packet(Json::array()); wrongResponse["projectGenerationRequestId"] = "../bad";
        check(!model.receive(wrongResponse), "invalid checkpoint response correlation ID accepted");
        Json extra = packet(Json::array({item(id('a'), "세대")})); extra["credential"] = "secret";
        check(!model.receive(extra), "unknown credential-bearing field accepted");
        std::cout << "PASS " << checks << " native project generation model checks\n";
        return 0;
    } catch (const std::exception &error) {
        std::cerr << "FAIL after " << checks << ": " << error.what() << '\n';
        return 1;
    }
}
