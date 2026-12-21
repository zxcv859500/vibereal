#include "asset_library.hpp"
#include "chrome.hpp"
#include "../shared/mesh_thumbnail.hpp"
#include "unicode_casefold_table.hpp"
#include <algorithm>
#include <cmath>
#include <cstring>
#include <iomanip>
#include <mmsystem.h>
#include <objidl.h>
#include <sstream>
#include <utility>
#include <vector>
#include <wincodec.h>
#include <wrl/client.h>

using Microsoft::WRL::ComPtr;
using Json = nlohmann::json;
namespace {
std::wstring wide(const std::string &v) {
    int n = MultiByteToWideChar(CP_UTF8, 0, v.c_str(), -1, nullptr, 0);
    std::wstring result(n, L'\0');
    if (n) {
        MultiByteToWideChar(CP_UTF8, 0, v.c_str(), -1, result.data(), n);
        result.pop_back();
    }
    return result;
}
void appendCodepoint(std::wstring &text, uint32_t codepoint) {
    if (codepoint <= 0xffff) {
        text.push_back(static_cast<wchar_t>(codepoint));
        return;
    }
    codepoint -= 0x10000;
    text.push_back(static_cast<wchar_t>(0xd800 + (codepoint >> 10)));
    text.push_back(static_cast<wchar_t>(0xdc00 + (codepoint & 0x3ff)));
}
std::wstring fold(const std::wstring &text) {
    std::wstring folded;
    folded.reserve(text.size());
    for (size_t i = 0; i < text.size(); ++i) {
        uint32_t codepoint = static_cast<uint16_t>(text[i]);
        if (codepoint >= 0xd800 && codepoint <= 0xdbff && i + 1 < text.size()) {
            const uint32_t low = static_cast<uint16_t>(text[i + 1]);
            if (low >= 0xdc00 && low <= 0xdfff) {
                codepoint = 0x10000 + ((codepoint - 0xd800) << 10) + (low - 0xdc00);
                ++i;
            }
        }
        if (const auto *mapping = unicode_casefold::find(codepoint)) {
            for (uint8_t part = 0; part < mapping->length; ++part)
                appendCodepoint(folded, mapping->folded[part]);
        } else {
            appendCodepoint(folded, codepoint);
        }
    }
    return folded;
}
bool decodeBase64(const std::string &encoded, std::vector<uint8_t> &decoded) {
    if (encoded.empty() || encoded.size() % 4 != 0)
        return false;
    auto value = [](unsigned char c) -> int {
        if (c >= 'A' && c <= 'Z') return c - 'A';
        if (c >= 'a' && c <= 'z') return c - 'a' + 26;
        if (c >= '0' && c <= '9') return c - '0' + 52;
        if (c == '+') return 62;
        if (c == '/') return 63;
        return -1;
    };
    decoded.clear();
    decoded.reserve(encoded.size() / 4 * 3);
    for (size_t i = 0; i < encoded.size(); i += 4) {
        const bool last = i + 4 == encoded.size();
        int a = value((unsigned char)encoded[i]), b = value((unsigned char)encoded[i + 1]);
        int c = encoded[i + 2] == '=' ? -2 : value((unsigned char)encoded[i + 2]);
        int d = encoded[i + 3] == '=' ? -2 : value((unsigned char)encoded[i + 3]);
        if (a < 0 || b < 0 || c == -1 || d == -1 || (!last && (c < 0 || d < 0)) ||
            (c == -2 && d != -2) || (c == -2 && (b & 15)) || (d == -2 && c >= 0 && (c & 3)))
            return false;
        decoded.push_back((uint8_t)((a << 2) | (b >> 4)));
        if (c >= 0) decoded.push_back((uint8_t)((b << 4) | (c >> 2)));
        if (d >= 0) decoded.push_back((uint8_t)((c << 6) | d));
    }
    return true;
}
uint16_t little16(const std::vector<uint8_t> &bytes, size_t offset) {
    return uint16_t(bytes[offset]) | uint16_t(bytes[offset + 1]) << 8;
}
uint32_t little32(const std::vector<uint8_t> &bytes, size_t offset) {
    return uint32_t(bytes[offset]) | uint32_t(bytes[offset + 1]) << 8 |
           uint32_t(bytes[offset + 2]) << 16 | uint32_t(bytes[offset + 3]) << 24;
}
std::pair<std::wstring, uint32_t> wavSummary(const Json &asset) {
    std::vector<uint8_t> bytes;
    if (!decodeBase64(asset.value("audioWav", std::string{}), bytes) || bytes.size() < 44 ||
        bytes.size() > (8u << 20) || std::memcmp(bytes.data(), "RIFF", 4) ||
        std::memcmp(bytes.data() + 8, "WAVE", 4) || uint64_t(little32(bytes, 4)) + 8 != bytes.size())
        return {L"PCM WAV 오디오", 0};
    bool hasFormat = false, hasData = false;
    uint16_t channels = 0, bits = 0, alignment = 0;
    uint32_t rate = 0, byteRate = 0, dataSize = 0;
    for (size_t offset = 12; offset + 8 <= bytes.size();) {
        uint64_t start = offset + 8, size = little32(bytes, offset + 4), end = start + size;
        if (end > bytes.size() || end + (size & 1) > bytes.size()) return {L"PCM WAV 오디오", 0};
        if (!std::memcmp(bytes.data() + offset, "fmt ", 4)) {
            if (hasFormat || size < 16 || little16(bytes, start) != 1) return {L"PCM WAV 오디오", 0};
            hasFormat = true; channels = little16(bytes, start + 2); rate = little32(bytes, start + 4);
            byteRate = little32(bytes, start + 8); alignment = little16(bytes, start + 12);
            bits = little16(bytes, start + 14);
        } else if (!std::memcmp(bytes.data() + offset, "data", 4)) {
            if (hasData) return {L"PCM WAV 오디오", 0};
            hasData = true; dataSize = uint32_t(size);
        }
        offset = size_t(end + (size & 1));
    }
    uint32_t frame = uint32_t(channels) * (bits / 8);
    if (!hasFormat || !hasData || !dataSize || channels < 1 || channels > 2 || rate < 8000 || rate > 48000 ||
        (bits != 8 && bits != 16) || !frame || alignment != frame || byteRate != rate * frame || dataSize % frame)
        return {L"PCM WAV 오디오", 0};
    const double seconds = double(dataSize / frame) / rate;
    if (!(seconds > 0 && seconds <= 120)) return {L"PCM WAV 오디오", 0};
    const auto durationMS = uint32_t(uint64_t(dataSize / frame) * 1000 / rate);
    std::wostringstream text;
    text << L"PCM WAV · " << rate << L" Hz · " << (channels == 1 ? L"모노" : L"스테레오")
         << L" · " << bits << L" bit · " << std::fixed << std::setprecision(2) << seconds << L"초";
    return {text.str(), durationMS};
}
} // namespace
const Json *AssetLibrary::find(const Json &scene, const std::string &id) {
    if (!id.empty() && scene.contains("assets"))
        for (const auto &asset : scene.at("assets"))
            if (asset.at("id") == id)
                return &asset;
    return nullptr;
}
std::string AssetLibrary::normalizedKind(const Json &asset) {
    const auto kind = asset.value("kind", std::string{});
    return kind.empty() ? "mesh" : kind;
}
void AssetLibrary::refresh(const Json &scene) {
    std::vector<std::string> nextIDs;
    if (scene.contains("assets"))
        for (const auto &asset : scene.at("assets"))
            nextIDs.push_back(asset.at("id").get<std::string>());
    if (revealImport) {
        auto newID = std::find_if(nextIDs.begin(), nextIDs.end(), [&](const auto &id) {
            return std::find(previousIDs.begin(), previousIDs.end(), id) == previousIDs.end();
        });
        if (newID != nextIDs.end()) {
            revealImport = false;
            selectedID = *newID;
            // EN_CHANGE synchronously calls refresh. Commit previousIDs before changing the field.
            previousIDs = nextIDs;
            if (GetWindowTextLengthW(search))
                SetWindowTextW(search, L"");
        }
    }
    previousIDs = std::move(nextIDs);
    std::wstring query(GetWindowTextLengthW(search) + 1, L'\0');
    GetWindowTextW(search, query.data(), int(query.size()));
    query.resize(wcslen(query.c_str()));
    query = fold(query);
    auto top = SendMessageW(list, LB_GETTOPINDEX, 0, 0);
    SendMessageW(list, WM_SETREDRAW, FALSE, 0);
    SendMessageW(list, LB_RESETCONTENT, 0, 0);
    visibleIDs.clear();
    if (scene.contains("assets"))
        for (const auto &asset : scene.at("assets")) {
            auto name = wide(asset.at("name").get<std::string>());
            std::wstring searchable = name + L" " + wide(asset.value("bundleFolder", std::string{})) + L" " + wide(normalizedKind(asset)) +
                L" " + wide(asset.value("license", std::string{})) + L" " + wide(asset.value("sourceUrl", std::string{})) +
                L" " + wide(asset.value("creator", std::string{})) + L" " + wide(asset.value("creationTool", std::string{}));
            if (asset.contains("tags") && asset.at("tags").is_array())
                for (const auto &tag : asset.at("tags"))
                    if (tag.is_string()) searchable += L" " + wide(tag.get<std::string>());
            if (!query.empty() && fold(searchable).find(query) == std::wstring::npos)
                continue;
            visibleIDs.push_back(asset.at("id").get<std::string>());
            SendMessageW(list, LB_ADDSTRING, 0, (LPARAM)name.c_str());
        }
    auto match = std::find(visibleIDs.begin(), visibleIDs.end(), selectedID);
    if (match == visibleIDs.end() && !visibleIDs.empty())
        match = visibleIDs.begin();
    int row = match == visibleIDs.end() ? -1 : int(match - visibleIDs.begin());
    selectedID = row == -1 ? "" : visibleIDs[row];
    SendMessageW(list, LB_SETTOPINDEX, std::max<LRESULT>(0, top), 0);
    SendMessageW(list, LB_SETCURSEL, row, 0);
    SendMessageW(list, WM_SETREDRAW, TRUE, 0);
    InvalidateRect(list, nullptr, TRUE);
    SetWindowTextW(empty, previousIDs.empty() ? L"PNG 이미지나 OBJ, glTF, GLB 모델을 가져와 프로젝트에 추가하세요."
                                              : L"검색 결과가 없습니다.");
    details(scene);
}
void AssetLibrary::selectRow(const Json &scene) {
    auto row = SendMessageW(list, LB_GETCURSEL, 0, 0);
    selectedID = row >= 0 && size_t(row) < visibleIDs.size() ? visibleIDs[row] : "";
    details(scene);
}
void AssetLibrary::details(const Json &scene) {
    const auto *asset = find(scene, selectedID);
    if (!asset) {
        stopAudioPreview();
        placeable = false;
        baseColorEligible = false;
        duplicateCount = 0;
        replacementCount = 0;
        if (previewModel)
            requestPreview(nullptr);
        SetWindowTextW(title, L"");
        SetWindowTextW(summary, L"");
        SetWindowTextW(deduplicate, L"중복 통합");
        SetWindowTextW(replaceReferences, L"참조 대체 후 삭제");
        SetWindowTextW(folder, L"폴더 이동…");
        return;
    }
    SetWindowTextW(title, wide(asset->at("name").get<std::string>()).c_str());
    const auto dedupInfo = dedup.value(selectedID, Json::object());
    duplicateCount = dedupInfo.value("duplicateCount", size_t{});
    const auto digest = dedupInfo.value("sha256", std::string{});
    const auto hashSuffix = digest.empty() ? std::wstring{} : L" · SHA " + wide(digest.substr(0, 12));
    replacementCount = 0;
    const auto selectedKind = normalizedKind(*asset);
    if (scene.contains("assets")) for (const auto &candidate : scene.at("assets"))
        if (candidate.value("id", std::string{}) != selectedID &&
            normalizedKind(candidate) == selectedKind)
            ++replacementCount;
    SetWindowTextW(replaceReferences, replacementCount
        ? (L"참조 대체 후 삭제 · " + std::to_wstring(replacementCount)).c_str()
        : L"참조 대체 후 삭제");
    SetWindowTextW(deduplicate, duplicateCount
        ? (L"통합 " + std::to_wstring(duplicateCount) + L"개").c_str()
        : L"중복 통합");
    const bool image = asset->value("kind", std::string{}) == "image";
    const bool audio = asset->value("kind", std::string{}) == "audio";
    const auto encodedAudio = asset->value("audioWav", std::string{});
    if (audioPlaying && (audioAssetID != selectedID || audioWAV != encodedAudio))
        stopAudioPreview();
    placeable = selectedKind == "mesh";
    const auto folderName = asset->value("bundleFolder", std::string{});
    SetWindowTextW(folder, folderName.empty() ? L"폴더 이동…" : L"폴더 변경…");
    SetWindowTextW(replace, image ? L"이미지 다시 연결…" : audio ? L"오디오 다시 연결…" : L"모델 다시 연결…");
    if (image) {
        baseColorEligible = false;
        const auto location = folderName.empty() ? L" · 기본 저장 위치" : L" · 폴더 " + wide(folderName);
        SetWindowTextW(summary, (L"PNG 이미지 · 라이브러리 미리보기" + hashSuffix + location).c_str());
        if (!previewModel || *previewModel != *asset)
            requestPreview(std::make_shared<const Json>(*asset));
        return;
    }
    if (audio) {
        baseColorEligible = false;
        const auto location = folderName.empty() ? L" · 기본 저장 위치" : L" · 폴더 " + wide(folderName);
        if (audioInfoEncoded != encodedAudio) {
            audioInfoEncoded = encodedAudio;
            auto [summary, durationMS] = wavSummary(*asset);
            audioInfoText = std::move(summary);
            audioDurationMS = durationMS;
        }
        SetWindowTextW(summary, (audioInfoText + location).c_str());
        if (!previewModel || *previewModel != *asset)
            requestPreview(std::make_shared<const Json>(*asset));
        return;
    }
    const auto &model = asset->at("model");
    baseColorEligible = model.contains("texcoords") && model.at("texcoords").is_array() && !model.at("texcoords").empty();
    size_t count = usage.value(selectedID,size_t(0));
    auto stats = L"삼각형 " + std::to_wstring(model.at("indices").size() / 3) + L"   ·   게임 내 배치 " + std::to_wstring(count);
    const auto imageID = asset->value("baseColorImageId", std::string{});
    const auto *baseColor = find(scene,imageID);
    const bool hasBaseColor = baseColor && baseColor->value("kind", std::string{}) == "image";
    if (!baseColorEligible)
        stats += L"   ·   UV 없음";
    else if (hasBaseColor)
        stats += L"   ·   기본색 " + wide(baseColor->at("name").get<std::string>()) + L" · PBR 라이브러리 미리보기";
    else
        stats += L"   ·   기본색 PNG 없음";
    const auto roughness = asset->value("roughness", 0.96);
    const auto metalness = asset->value("metalness", 0.0);
    stats += L"   ·   거칠기 " + std::to_wstring(roughness).substr(0, 4) + L"   금속성 " + std::to_wstring(metalness).substr(0, 4);
    stats += hashSuffix;
    stats += folderName.empty() ? L" · 기본 저장 위치" : L" · 폴더 " + wide(folderName);
    if (duplicateCount) stats += L" · 같은 내용 " + std::to_wstring(duplicateCount) + L"개";
    SetWindowTextW(summary, stats.c_str());
    Json preview = *asset;
    preview["_assetLibraryTexturePNG"] = hasBaseColor ? baseColor->value("png", std::string{}) : std::string{};
    auto linkedImagePNG = [&](const char *field) {
        const auto imageID = asset->value(field, std::string{});
        const auto *image = find(scene, imageID);
        return image && image->value("kind", std::string{}) == "image"
            ? image->value("png", std::string{}) : std::string{};
    };
    preview["_assetLibraryNormalPNG"] = linkedImagePNG("normalImageId");
    preview["_assetLibraryMetalRoughnessPNG"] = linkedImagePNG("metalRoughnessImageId");
    preview["_assetLibraryUVOrigin"] = asset->value("uvOrigin", std::string{});
    if (!previewModel || *previewModel != preview)
        requestPreview(std::make_shared<const Json>(std::move(preview)));
}
void AssetLibrary::requestPreview(std::shared_ptr<const Json> model) {
    previewModel = model;
    {
        std::lock_guard guard(mutex);
        ++revision;
        pending = std::move(model);
        pixels.fill(0x1b2026);
    }
    if (previewModel && !worker.joinable())
        worker = std::thread(&AssetLibrary::previewLoop, this);
    changed.notify_one();
    InvalidateRect(preview, nullptr, FALSE);
}
void AssetLibrary::previewLoop() {
    const HRESULT comStatus = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
    const bool uninitialize = SUCCEEDED(comStatus);
    for (;;) {
        std::unique_lock lock(mutex);
        changed.wait(lock, [&] { return stopping || pending; });
        if (stopping) {
            lock.unlock();
            if (uninitialize) CoUninitialize();
            return;
        }
        auto model = std::move(pending);
        auto generation = revision.load();
        lock.unlock();
        Image result{};
        try {
            bakePreview(*model, result, generation);
        } catch (const Json::exception &) {
            result.fill(0x1b2026);
        } catch (const std::out_of_range &) {
            result.fill(0x1b2026);
        }
        lock.lock();
        if (generation != revision)
            continue;
        pixels = result;
        lock.unlock();
        InvalidateRect(preview, nullptr, FALSE);
    }
}
void AssetLibrary::stopPreview() {
    stopAudioPreview();
    {
        std::lock_guard guard(mutex);
        stopping = true;
        ++revision;
        pending.reset();
    }
    changed.notify_one();
    if (worker.joinable())
        worker.join();
}
void AssetLibrary::bakePreview(const Json &asset, Image &output, uint64_t generation) const {
    output.fill(0x1b2026);
    if (asset.value("kind", std::string{}) == "image") {
        std::vector<uint8_t> png;
        if (!decodeBase64(asset.at("png").get<std::string>(), png) || png.empty())
            return;
        HGLOBAL memory = GlobalAlloc(GMEM_MOVEABLE, png.size());
        if (!memory)
            return;
        void *target = GlobalLock(memory);
        if (!target) {
            GlobalFree(memory);
            return;
        }
        std::memcpy(target, png.data(), png.size());
        GlobalUnlock(memory);
        ComPtr<IStream> stream;
        if (FAILED(CreateStreamOnHGlobal(memory, TRUE, stream.GetAddressOf()))) {
            GlobalFree(memory);
            return;
        }
        ComPtr<IWICImagingFactory> factory;
        if (FAILED(CoCreateInstance(CLSID_WICImagingFactory, nullptr, CLSCTX_INPROC_SERVER,
                                    IID_PPV_ARGS(factory.GetAddressOf()))))
            return;
        ComPtr<IWICBitmapDecoder> decoder;
        if (FAILED(factory->CreateDecoderFromStream(stream.Get(), nullptr, WICDecodeMetadataCacheOnLoad,
                                                   decoder.GetAddressOf())))
            return;
        ComPtr<IWICBitmapFrameDecode> frame;
        if (FAILED(decoder->GetFrame(0, frame.GetAddressOf())))
            return;
        UINT width = 0, height = 0;
        if (FAILED(frame->GetSize(&width, &height)) || width == 0 || height == 0)
            return;
        const double factor = std::min(double(side - 8) / width, double(side - 8) / height);
        const UINT scaledWidth = std::max<UINT>(1, UINT(std::round(width * factor)));
        const UINT scaledHeight = std::max<UINT>(1, UINT(std::round(height * factor)));
        ComPtr<IWICBitmapScaler> scaler;
        if (FAILED(factory->CreateBitmapScaler(scaler.GetAddressOf())) ||
            FAILED(scaler->Initialize(frame.Get(), scaledWidth, scaledHeight, WICBitmapInterpolationModeFant)))
            return;
        ComPtr<IWICFormatConverter> converter;
        if (FAILED(factory->CreateFormatConverter(converter.GetAddressOf())) ||
            FAILED(converter->Initialize(scaler.Get(), GUID_WICPixelFormat32bppPBGRA, WICBitmapDitherTypeNone,
                                         nullptr, 0, WICBitmapPaletteTypeCustom)))
            return;
        std::vector<uint8_t> pixels(size_t(scaledWidth) * scaledHeight * 4);
        if (FAILED(converter->CopyPixels(nullptr, scaledWidth * 4, UINT(pixels.size()), pixels.data())))
            return;
        const UINT left = (side - scaledWidth) / 2, top = (side - scaledHeight) / 2;
        for (UINT y = 0; y < scaledHeight; ++y) {
            if (generation != revision.load(std::memory_order_relaxed))
                return;
            for (UINT x = 0; x < scaledWidth; ++x) {
                const size_t src = (size_t(y) * scaledWidth + x) * 4;
                const unsigned alpha = pixels[src + 3], inverse = 255 - alpha;
                const unsigned b = pixels[src] + 38 * inverse / 255;
                const unsigned g = pixels[src + 1] + 32 * inverse / 255;
                const unsigned r = pixels[src + 2] + 27 * inverse / 255;
                output[size_t(top + y) * side + left + x] = (r << 16) | (g << 8) | b;
            }
        }
        return;
    }
    if (asset.value("kind", std::string{}) == "audio") {
        static constexpr int heights[] = {9, 16, 24, 13, 30, 19, 10, 27, 35, 18, 11, 29, 21, 14, 31, 17};
        for (int bar = 0; bar < 16; ++bar) {
            const int x = 9 + bar * 5;
            const int half = heights[bar];
            for (int y = side / 2 - half; y <= side / 2 + half; ++y)
                output[size_t(y) * side + x] = 0x91c9e7;
        }
        return;
    }
    const auto &model = asset.at("model");
    std::vector<uint8_t> rgba;
    try {
        meshthumbnail::Material material;
        material.baseColorPNG = asset.value("_assetLibraryTexturePNG", std::string{});
        material.normalPNG = asset.value("_assetLibraryNormalPNG", std::string{});
        material.metalRoughnessPNG = asset.value("_assetLibraryMetalRoughnessPNG", std::string{});
        material.uvOrigin = asset.value("_assetLibraryUVOrigin", std::string("bottom-left"));
        material.roughness = asset.value("roughness", .96);
        material.metalness = asset.value("metalness", 0.0);
        material.alphaMode = asset.value("alphaMode", std::string("OPAQUE"));
        material.alphaCutoff = asset.value("alphaCutoff", .5);
        rgba = meshthumbnail::render(model, material, side, side,
                                     [&] { return generation != revision.load(std::memory_order_relaxed); });
    } catch (...) {
        return;
    }
    if (rgba.size() != size_t(side) * side * 4)
        return;
    for (size_t i = 0; i < output.size(); ++i)
        output[i] = (uint32_t(rgba[i * 4]) << 16) | (uint32_t(rgba[i * 4 + 1]) << 8) | rgba[i * 4 + 2];
}
void AssetLibrary::playAudioPreview(const Json &scene) {
    const auto *asset = find(scene, selectedID);
    if (!asset || asset->value("kind", std::string{}) != "audio")
        return;
    if (audioPlaying && audioAssetID == selectedID) {
        stopAudioPreview();
        return;
    }
    stopAudioPreview();
    const auto encoded = asset->value("audioWav", std::string{});
    if (!decodeBase64(encoded, audioBytes) || audioBytes.size() < 44 ||
        std::memcmp(audioBytes.data(), "RIFF", 4) || std::memcmp(audioBytes.data() + 8, "WAVE", 4)) {
        audioBytes.clear();
        return;
    }
    if (!PlaySoundA(reinterpret_cast<LPCSTR>(audioBytes.data()), nullptr,
                    SND_MEMORY | SND_ASYNC | SND_NODEFAULT)) {
        audioBytes.clear();
        return;
    }
    audioPlaying = true;
    audioAssetID = selectedID;
    audioWAV = encoded;
}
void AssetLibrary::stopAudioPreview() {
    if (audioPlaying)
        PlaySoundA(nullptr, nullptr, 0);
    audioPlaying = false;
    audioAssetID.clear();
    audioWAV.clear();
    audioBytes.clear();
}
void AssetLibrary::drawPreview(const DRAWITEMSTRUCT &item) {
    RECT r{};
    GetClientRect(item.hwndItem, &r);
    int w = r.right - r.left, h = r.bottom - r.top, edge = std::min(w, h);
    chrome::fill(item.hDC, r, RGB(27, 32, 38));
    if (!previewModel || edge <= 0)
        return;

    // Scale in ordinary memory, then upload a 1:1 DIB. GDI drivers differ when
    // stretching a clipped owner-drawn static during a window resize.
    Image original;
    {
        std::lock_guard guard(mutex);
        original = pixels;
    }
    std::vector<uint32_t> scaled(size_t(edge) * edge);
    for (int y = 0; y < edge; ++y) {
        auto row = (y * side / edge) * side;
        for (int x = 0; x < edge; ++x)
            scaled[size_t(y) * edge + x] = original[row + x * side / edge];
    }
    BITMAPINFO info{};
    info.bmiHeader.biSize = sizeof(BITMAPINFOHEADER);
    info.bmiHeader.biWidth = edge;
    info.bmiHeader.biHeight = -edge;
    info.bmiHeader.biPlanes = 1;
    info.bmiHeader.biBitCount = 32;
    info.bmiHeader.biCompression = BI_RGB;
    SetDIBitsToDevice(item.hDC, r.left + (w-edge)/2, r.top + (h-edge)/2, edge, edge, 0, 0, 0, edge,
                      scaled.data(), &info, DIB_RGB_COLORS);
}
