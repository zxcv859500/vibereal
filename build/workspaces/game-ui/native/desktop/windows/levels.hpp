#pragma once
#include "vendor/json.hpp"
#include <windows.h>
#include <string>

namespace levelui {
enum Command {
    Switcher = 300, Manager, List, Create, Duplicate, Rename, Delete, SetStart, PlayGame, PortalTarget
};
const nlohmann::json &items(const nlohmann::json &project);
const nlohmann::json *find(const nlohmann::json &project, const std::string &levelID);
std::wstring title(const nlohmann::json &project, const std::string &levelID);
std::wstring portalLabel(const nlohmann::json &project, const nlohmann::json &gate);

// Owns the level drawer. The selection follows the level displayed by the host.
class Browser {
public:
    void create(HWND owner, HFONT font, int dpi);
    void update(const nlohmann::json &project, bool editing);
    void layout(bool open, int left, int top, int width, int height);
    std::string choice(const nlohmann::json &project) const;
    std::string menu(HWND anchor, const nlohmann::json &project, int &command) const;
    HWND list = nullptr;
private:
    HWND heading = nullptr, add = nullptr, play = nullptr, rename = nullptr,
         duplicate = nullptr, start = nullptr, remove = nullptr;
    int dpi = 96;
};
} // namespace levelui
