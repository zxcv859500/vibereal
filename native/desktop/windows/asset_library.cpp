#include "asset_library.hpp"
#include "chrome.hpp"
#include <algorithm>
#include <cmath>
#include <cstring>
#include <cwctype>
#include <limits>
#include <objidl.h>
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
std::wstring fold(std::wstring text) {
    std::transform(text.begin(), text.end(), text.begin(), std::towlower);
    return text;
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
            if (!query.empty() && fold(name).find(query) == std::wstring::npos)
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
        SetWindowTextW(folder, L"프로젝트 폴더 이동…");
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
    const auto folderName = asset->value("bundleFolder", std::string{});
    SetWindowTextW(folder, folderName.empty() ? L"프로젝트 폴더 이동…" : L"저장 폴더 변경…");
    placeable = !image;
    SetWindowTextW(replace, image ? L"이미지 다시 연결…" : L"모델 다시 연결…");
    if (image) {
        baseColorEligible = false;
        const auto location = folderName.empty() ? L" · 기본 저장 위치" : L" · 폴더 " + wide(folderName);
        SetWindowTextW(summary, (L"PNG 이미지 · 라이브러리 미리보기" + hashSuffix + location).c_str());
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
    stats += !baseColorEligible ? L"   ·   UV 없음" : baseColor ? L"   ·   기본색 " + wide(baseColor->at("name").get<std::string>()) + L" · 브라우저 WebGL 미리보기만" : L"   ·   기본색 PNG 없음";
    stats += hashSuffix;
    stats += folderName.empty() ? L" · 기본 저장 위치" : L" · 폴더 " + wide(folderName);
    if (duplicateCount) stats += L" · 같은 내용 " + std::to_wstring(duplicateCount) + L"개";
    SetWindowTextW(summary, stats.c_str());
    if (!previewModel || *previewModel != *asset)
        requestPreview(std::make_shared<const Json>(*asset));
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
    // Rasterize only when the selected mesh changes. Existing actors and library copies
    // share these normalized source coordinates, including vertical and flat shapes.
    using P = std::array<double, 3>;
    const auto &model = asset.at("model");
    const auto &v = model.at("vertices"), &indices = model.at("indices");
    std::vector<P> points;
    P low{1e9, 1e9, 1e9}, high{-1e9, -1e9, -1e9};
    for (size_t i = 0; i + 2 < v.size(); i += 3) {
        const double x = v[i], y = v[i + 1], z = v[i + 2];
        const P p{.83205 * x - .55470 * z, -.23107 * x + .90972 * y - .34661 * z,
                  .50463 * x + .41523 * y + .75695 * z};
        for (int k = 0; k < 3; k++) {
            low[k] = std::min(low[k], p[k]);
            high[k] = std::max(high[k], p[k]);
        }
        points.push_back(p);
    }
    const double scale = (side - 16) / std::max({high[0] - low[0], high[1] - low[1], .00001});
    for (auto &p : points) {
        p[0] = side * .5 + (p[0] - (high[0] + low[0]) * .5) * scale;
        p[1] = side * .5 - (p[1] - (high[1] + low[1]) * .5) * scale;
        p[2] *= scale;
    }
    std::array<double, side * side> depths;
    depths.fill(-std::numeric_limits<double>::infinity());
    for (size_t i = 0; i + 2 < indices.size(); i += 3) {
        if (generation != revision.load(std::memory_order_relaxed))
            return;
        const P &a = points.at(indices[i].get<size_t>()), &b = points.at(indices[i + 1].get<size_t>()),
                &c = points.at(indices[i + 2].get<size_t>());
        double ux = b[0] - a[0], uy = b[1] - a[1], uz = b[2] - a[2], vx = c[0] - a[0], vy = c[1] - a[1],
               vz = c[2] - a[2];
        double nx = uy * vz - uz * vy, ny = uz * vx - ux * vz, nz = ux * vy - uy * vx;
        if (std::abs(nz) < 1e-8)
            continue;
        const double norm = std::sqrt(nx * nx + ny * ny + nz * nz);
        double light =
            .47 + .49 * std::max(0., (-.32 * nx - .72 * ny + .61 * nz) * (nz < 0 ? -1. : 1.) / norm);
        uint32_t ink = (uint32_t(145 * light) << 16) | (uint32_t(201 * light) << 8) | uint32_t(231 * light);
        int x0 = std::max(0, (int)std::floor(std::min({a[0], b[0], c[0]}))),
            x1 = std::min(side - 1, (int)std::ceil(std::max({a[0], b[0], c[0]})));
        int y0 = std::max(0, (int)std::floor(std::min({a[1], b[1], c[1]}))),
            y1 = std::min(side - 1, (int)std::ceil(std::max({a[1], b[1], c[1]})));
        for (int y = y0; y <= y1; ++y)
            for (int x = x0; x <= x1; ++x) {
                double dx = x + .5 - a[0], dy = y + .5 - a[1], u = (dx * vy - dy * vx) / nz,
                       w = (ux * dy - uy * dx) / nz;
                if (u < 0 || w < 0 || u + w > 1.)
                    continue;
                double depth = a[2] + u * uz + w * vz;
                size_t pixel = size_t(y) * side + x;
                if (depth > depths[pixel]) {
                    depths[pixel] = depth;
                    output[pixel] = ink;
                }
            }
    }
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
