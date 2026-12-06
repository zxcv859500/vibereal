#pragma once
// Portable native view model for editor project recovery generations. The Go
// host owns files and revalidates the selected content before restoring it.
#include "../windows/vendor/json.hpp"
#include <array>
#include <cstdint>
#include <set>
#include <stdexcept>
#include <string>
#include <utility>
#include <vector>

namespace projectgenerations {
using Json = nlohmann::json;
constexpr std::int64_t MaxGenerationBytes = 32LL << 20;
constexpr std::int64_t MaxTotalBytes = 128LL << 20;
constexpr std::size_t MaxGenerations = 5;

struct Generation {
    std::string id, name, createdAt;
    std::int64_t sizeBytes = 0;
};

inline bool validID(const std::string &id) {
    if (id.size() != 64) return false;
    for (char c : id) if (!((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f'))) return false;
    return true;
}

inline bool validRequestID(const std::string &id) {
    if (id.empty() || id.size() > 64) return false;
    for (char c : id) if (!((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
                            (c >= '0' && c <= '9') || c == '_' || c == '-')) return false;
    return true;
}

inline bool allowedKeys(const Json &value, const std::set<std::string> &allowed) {
    if (!value.is_object()) return false;
    for (auto it = value.begin(); it != value.end(); ++it) if (!allowed.count(it.key())) return false;
    return true;
}

class Model {
    std::vector<Generation> generations_;
    bool unavailable_ = false;
    std::string message_;
public:
    const std::vector<Generation> &generations() const { return generations_; }
    const std::string &message() const { return message_; }
    bool currentProjectUnavailable() const { return unavailable_; }
    bool hasCandidates() const { return !generations_.empty(); }
    const Generation *generation(const std::string &id) const {
        for (const auto &item : generations_) if (item.id == id) return &item;
        return nullptr;
    }

    bool receive(const Json &packet) {
        generations_.clear();
        unavailable_ = false;
        try {
            if (!allowedKeys(packet, {"type", "generations", "currentProjectUnavailable"}) ||
                packet.value("type", std::string()) != "projectGenerations" ||
                !packet.contains("generations") || !packet["generations"].is_array() ||
                packet["generations"].size() > MaxGenerations ||
                !packet.contains("currentProjectUnavailable") || !packet["currentProjectUnavailable"].is_boolean()) {
                message_ = "자동 저장 세대 목록 형식이 잘못되었습니다.";
                return false;
            }
            std::vector<Generation> parsed;
            std::set<std::string> ids;
            std::int64_t total = 0;
            for (const auto &value : packet["generations"]) {
                if (!allowedKeys(value, {"id", "name", "createdAt", "sizeBytes"}) ||
                    !value.contains("id") || !value["id"].is_string() ||
                    !value.contains("createdAt") || !value["createdAt"].is_string() || value["createdAt"].get<std::string>().empty() ||
                    !value.contains("sizeBytes") || !value["sizeBytes"].is_number_integer()) {
                    message_ = "자동 저장 세대 항목을 확인할 수 없습니다.";
                    return false;
                }
                Generation item;
                item.id = value["id"].get<std::string>();
                item.createdAt = value["createdAt"].get<std::string>();
                item.sizeBytes = value["sizeBytes"].get<std::int64_t>();
                if (value.contains("name")) {
                    if (!value["name"].is_string() || value["name"].get<std::string>().size() > 512) {
                        message_ = "자동 저장 세대 이름을 확인할 수 없습니다.";
                        return false;
                    }
                    item.name = value["name"].get<std::string>();
                }
                if (!validID(item.id) || !ids.insert(item.id).second || item.sizeBytes < 1 ||
                    item.sizeBytes > MaxGenerationBytes || total > MaxTotalBytes - item.sizeBytes) {
                    message_ = "자동 저장 세대 한도 또는 식별자를 확인하세요.";
                    return false;
                }
                total += item.sizeBytes;
                parsed.push_back(std::move(item));
            }
            generations_ = std::move(parsed);
            unavailable_ = packet["currentProjectUnavailable"].get<bool>();
            message_ = generations_.empty() ? "복구할 수 있는 자동 저장 세대가 없습니다." : "복구할 자동 저장 세대를 선택하세요.";
            return true;
        } catch (...) {
            message_ = "자동 저장 세대 응답을 확인할 수 없습니다.";
            return false;
        }
    }

    Json listRequest() const { return {{"type", "projectGenerationsList"}}; }
    Json restoreRequest(const std::string &id, const std::string &requestID) const {
        if (!generation(id)) throw std::runtime_error("검증된 자동 저장 세대를 선택하세요.");
        if (!validRequestID(requestID)) throw std::runtime_error("복구 요청 번호를 확인하세요.");
        return {{"type", "projectGenerationRestore"}, {"generationId", id}, {"generationRequestId", requestID}};
    }
};
} // namespace projectgenerations
