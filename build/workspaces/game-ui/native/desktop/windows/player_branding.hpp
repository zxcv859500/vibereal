#pragma once
#include <windows.h>
#include <string>

// The game window lives in a helper, so its own resource1 is the engine icon.
// Read the exported game's resources as data only, without executing its code.
// Non-shared LoadImage handles remain owned until the player window is destroyed.
class PlayerIcons {
    HMODULE source_ = nullptr;
    HICON large_ = nullptr, small_ = nullptr;
public:
    PlayerIcons() = default;
    PlayerIcons(const PlayerIcons &) = delete;
    PlayerIcons &operator=(const PlayerIcons &) = delete;
    ~PlayerIcons() {
        if (small_) DestroyIcon(small_);
        if (large_) DestroyIcon(large_);
        if (source_) FreeLibrary(source_);
    }
    bool load(const std::wstring &path, int largeSize, int smallSize) {
        if (path.empty()) return true; // Standalone helper diagnostics use its default icon.
        if (source_ || large_ || small_) return false;
        source_ = LoadLibraryExW(path.c_str(), nullptr,
                                LOAD_LIBRARY_AS_DATAFILE | LOAD_LIBRARY_AS_IMAGE_RESOURCE);
        if (!source_) return false;
        large_ = reinterpret_cast<HICON>(LoadImageW(source_, MAKEINTRESOURCEW(1), IMAGE_ICON,
                                                   largeSize, largeSize, 0));
        small_ = reinterpret_cast<HICON>(LoadImageW(source_, MAKEINTRESOURCEW(1), IMAGE_ICON,
                                                   smallSize, smallSize, 0));
        return large_ && small_;
    }
    void apply(HWND window) const {
        if (large_) SendMessageW(window, WM_SETICON, ICON_BIG, reinterpret_cast<LPARAM>(large_));
        if (small_) SendMessageW(window, WM_SETICON, ICON_SMALL, reinterpret_cast<LPARAM>(small_));
    }
};
