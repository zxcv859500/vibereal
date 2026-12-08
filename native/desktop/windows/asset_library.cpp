#include "asset_library.hpp"
#include "chrome.hpp"
#include <algorithm>
#include <cmath>
#include <cwctype>
#include <limits>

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
} // namespace
const Json *AssetLibrary::find(const Json &scene, const std::string &id) {
    if (!id.empty() && scene.contains("assets"))
        for (const auto &asset : scene.at("assets"))
            if (asset.at("id") == id)
                return &asset;
    return nullptr;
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
    SetWindowTextW(empty, previousIDs.empty() ? L"OBJ, glTF 또는 GLB 파일을 가져와 프로젝트에 추가하세요."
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
        if (previewModel)
            requestPreview(nullptr);
        SetWindowTextW(title, L"");
        SetWindowTextW(summary, L"");
        return;
    }
    SetWindowTextW(title, wide(asset->at("name").get<std::string>()).c_str());
    const auto &model = asset->at("model");
    size_t count = usage.value(selectedID,size_t(0));
    auto stats = L"삼각형 " + std::to_wstring(model.at("indices").size() / 3) + L"   ·   게임 내 배치 " +
                 std::to_wstring(count);
    SetWindowTextW(summary, stats.c_str());
    if (!previewModel || *previewModel != model)
        requestPreview(std::make_shared<const Json>(model));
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
    for (;;) {
        std::unique_lock lock(mutex);
        changed.wait(lock, [&] { return stopping || pending; });
        if (stopping)
            return;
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
void AssetLibrary::bakePreview(const Json &model, Image &output, uint64_t generation) const {
    // Rasterize only when the selected mesh changes. Existing actors and library copies
    // share these normalized source coordinates, including vertical and flat shapes.
    using P = std::array<double, 3>;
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
    output.fill(0x1b2026);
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
