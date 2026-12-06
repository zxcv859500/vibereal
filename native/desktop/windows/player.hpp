#pragma once
#include <windows.h>
#include <string>

int runGameWindow(HINSTANCE instance, int show, const std::string &backend, bool smoke,
                  const std::wstring &iconSource = {});
