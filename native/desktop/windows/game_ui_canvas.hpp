#pragma once
#include "game_ui_resources.hpp"
#include <windows.h>
#include <functional>
#include <memory>

namespace gameui {
class Canvas {
public:
    struct Editing {
        std::function<bool(const gameuipaint::Json&)> current;
        std::function<void(const std::string&)> select;
        std::function<bool(const gameuipaint::Json&,const gameuipaint::Json&)> commit;
    };
    Canvas(HWND parent,HINSTANCE,std::function<void(const std::wstring&)> status);
    ~Canvas();
    HWND window()const;
    void editing(Editing);
    void selection(const std::string &id);
    void handleScale(double);
    bool active() const;
    bool cancel();
    void submit(const gameuipaint::Json &screen,const gameuipaint::Json &projection,const gameuipaint::Json &images,const std::string &backend);
    void invalidate();
    void backend(const std::string &);
private:
    struct State;
    std::unique_ptr<State> s;
};
}
