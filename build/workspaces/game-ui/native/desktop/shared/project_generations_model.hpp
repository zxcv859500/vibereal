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
constexpr std::size_t MaxCheckpoints = 10;
constexpr std::int64_t MaxCheckpointTotalBytes = 256LL << 20;
constexpr std::size_t MaxRecoveryPoints = MaxGenerations + MaxCheckpoints;

struct Generation {
    std::string id, kind, name, label, createdAt;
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
    std::string responseRequestID_;
public:
    const std::vector<Generation> &generations() const { return generations_; }
    const std::string &message() const { return message_; }
    bool currentProjectUnavailable() const { return unavailable_; }
    bool canCreateCheckpoint() const { return !unavailable_; }
    bool hasCandidates() const { return !generations_.empty(); }
    const std::string &responseRequestID() const { return responseRequestID_; }
    const Generation *generation(const std::string &id, const std::string &kind) const {
        for (const auto &item : generations_) if (item.id == id && item.kind == kind) return &item;
        return nullptr;
    }

    bool receive(const Json &packet) {
        generations_.clear();
        unavailable_ = false;
        responseRequestID_.clear();
        try {
            if (!allowedKeys(packet, {"type", "generations", "currentProjectUnavailable", "projectGenerationRequestId"}) ||
                packet.value("type", std::string()) != "projectGenerations" ||
                !packet.contains("generations") || !packet["generations"].is_array() ||
                packet["generations"].size() > MaxRecoveryPoints ||
                !packet.contains("currentProjectUnavailable") || !packet["currentProjectUnavailable"].is_boolean()) {
                message_ = "프로젝트 복구 지점 목록 형식이 잘못되었습니다.";
                return false;
            }
            if (packet.contains("projectGenerationRequestId")) {
                if (!packet["projectGenerationRequestId"].is_string()) {
                    message_ = "복구 지점 요청 응답 번호를 확인할 수 없습니다.";
                    return false;
                }
                responseRequestID_ = packet["projectGenerationRequestId"].get<std::string>();
                if (!validRequestID(responseRequestID_)) {
                    message_ = "복구 지점 요청 응답 번호가 잘못되었습니다.";
                    return false;
                }
            }
            std::vector<Generation> parsed;
            std::set<std::string> ids;
            std::size_t automaticCount = 0, checkpointCount = 0;
            std::int64_t automaticTotal = 0, checkpointTotal = 0;
            for (const auto &value : packet["generations"]) {
                if (!allowedKeys(value, {"id", "kind", "name", "label", "createdAt", "sizeBytes"}) ||
                    !value.contains("id") || !value["id"].is_string() ||
                    !value.contains("kind") || !value["kind"].is_string() ||
                    !value.contains("createdAt") || !value["createdAt"].is_string() || value["createdAt"].get<std::string>().empty() ||
                    !value.contains("sizeBytes") || !value["sizeBytes"].is_number_integer()) {
                    message_ = "프로젝트 복구 지점 항목을 확인할 수 없습니다.";
                    return false;
                }
                Generation item;
                item.id = value["id"].get<std::string>();
                item.kind = value["kind"].get<std::string>();
                item.createdAt = value["createdAt"].get<std::string>();
                item.sizeBytes = value["sizeBytes"].get<std::int64_t>();
                if (item.kind != "automatic" && item.kind != "checkpoint") {
                    message_ = "복구 지점 종류를 확인할 수 없습니다.";
                    return false;
                }
                if (value.contains("name")) {
                    if (!value["name"].is_string() || value["name"].get<std::string>().size() > 512) {
                        message_ = "프로젝트 이름을 확인할 수 없습니다.";
                        return false;
                    }
                    item.name = value["name"].get<std::string>();
                }
                if (value.contains("label")) {
                    if (!value["label"].is_string() || value["label"].get<std::string>().size() > 320 || item.kind != "checkpoint") {
                        message_ = "복구 지점 이름을 확인할 수 없습니다.";
                        return false;
                    }
                    item.label = value["label"].get<std::string>();
                }
                const std::string key = item.kind + ":" + item.id;
                if (!validID(item.id) || !ids.insert(key).second || item.sizeBytes < 1 || item.sizeBytes > MaxGenerationBytes) {
                    message_ = "프로젝트 복구 지점 한도 또는 식별자를 확인하세요.";
                    return false;
                }
                if (item.kind == "automatic") {
                    if (++automaticCount > MaxGenerations || automaticTotal > MaxTotalBytes - item.sizeBytes) {
                        message_ = "자동 저장 세대 보관 한도를 확인하세요.";
                        return false;
                    }
                    automaticTotal += item.sizeBytes;
                } else {
                    if (++checkpointCount > MaxCheckpoints || checkpointTotal > MaxCheckpointTotalBytes - item.sizeBytes) {
                        message_ = "이름 있는 복구 지점 한도를 확인하세요.";
                        return false;
                    }
                    checkpointTotal += item.sizeBytes;
                }
                parsed.push_back(std::move(item));
            }
            generations_ = std::move(parsed);
            unavailable_ = packet["currentProjectUnavailable"].get<bool>();
            message_ = generations_.empty() ? "복구할 저장 지점이 없습니다." : "복구할 지점을 선택하세요.";
            return true;
        } catch (...) {
            message_ = "프로젝트 복구 지점 응답을 확인할 수 없습니다.";
            return false;
        }
    }

    Json listRequest() const { return {{"type", "projectGenerationsList"}}; }
    Json restoreRequest(const std::string &id, const std::string &kind, const std::string &requestID) const {
        if (!generation(id, kind)) throw std::runtime_error("검증된 복구 지점을 선택하세요.");
        if (!validRequestID(requestID)) throw std::runtime_error("복구 요청 번호를 확인하세요.");
        return {{"type", "projectGenerationRestore"}, {"generationId", id}, {"generationKind", kind}, {"generationRequestId", requestID}};
    }
    Json createRequest(const std::string &name, const std::string &requestID) const {
        if (unavailable_) throw std::runtime_error("현재 프로젝트를 열 수 없어 복구 지점을 만들 수 없습니다.");
        if (name.empty() || name.size() > 320) throw std::runtime_error("복구 지점 이름을 확인하세요.");
        if (!validRequestID(requestID)) throw std::runtime_error("복구 지점 요청 번호를 확인하세요.");
        return {{"type", "projectGenerationCreate"}, {"generationName", name}, {"generationRequestId", requestID}};
    }
    Json deleteRequest(const std::string &id, const std::string &kind, const std::string &requestID) const {
        if (kind != "checkpoint" || !generation(id, kind)) throw std::runtime_error("이름 있는 복구 지점을 선택하세요.");
        if (!validRequestID(requestID)) throw std::runtime_error("복구 지점 요청 번호를 확인하세요.");
        return {{"type", "projectGenerationDelete"}, {"generationId", id}, {"generationKind", kind}, {"generationRequestId", requestID}};
    }
};
} // namespace projectgenerations
