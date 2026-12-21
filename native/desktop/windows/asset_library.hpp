#pragma once
#include "vendor/json.hpp"
#include <array>
#include <atomic>
#include <condition_variable>
#include <cstdint>
#include <memory>
#include <mutex>
#include <string>
#include <thread>
#include <vector>
#include <windows.h>

// The list and preview share a stable project asset ID. Actor selection is independent.
struct AssetLibrary {
    HWND search{}, list{}, preview{}, title{}, summary{}, rename{}, tags{}, replace{}, source{}, usageDetails{}, deduplicate{}, replaceReferences{}, folder{}, audioPlay{}, remove{}, empty{};
    nlohmann::json usage = nlohmann::json::object();
    nlohmann::json dedup = nlohmann::json::object();
    std::string selectedID;
    std::vector<std::string> visibleIDs;
    size_t duplicateCount{};
    size_t replacementCount{};
    bool placeable{};
    bool baseColorEligible{};
    bool revealImport = false;
    bool audioPlaying = false;
    std::string audioAssetID, audioWAV;
    std::string audioInfoEncoded;
    std::wstring audioInfoText;
    UINT audioDurationMS{};
    std::vector<uint8_t> audioBytes;
    void refresh(const nlohmann::json &scene);
    void selectRow(const nlohmann::json &scene);
    void details(const nlohmann::json &scene);
    void drawPreview(const DRAWITEMSTRUCT &item);
    void stopPreview();
    void playAudioPreview(const nlohmann::json &scene);
    void stopAudioPreview();
    static std::string normalizedKind(const nlohmann::json &asset);
    static const nlohmann::json *find(const nlohmann::json &scene, const std::string &id);

  private:
    std::vector<std::string> previousIDs;
    std::shared_ptr<const nlohmann::json> previewModel, pending;
    static constexpr int side = 96;
    using Image = std::array<uint32_t, side * side>;
    Image pixels{};
    std::thread worker;
    std::mutex mutex;
    std::condition_variable changed;
    std::atomic<uint64_t> revision{0};
    bool stopping = false;
    void requestPreview(std::shared_ptr<const nlohmann::json> model);
    void previewLoop();
    void bakePreview(const nlohmann::json &model, Image &output, uint64_t generation) const;
};
