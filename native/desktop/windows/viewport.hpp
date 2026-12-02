#pragma once
#include <windows.h>
#include <array>
#include <memory>
#include <optional>
#include <string>
#include <vector>
#include <unordered_map>
#include "../shared/viewport_camera.hpp"

struct Part {
    std::string id;
    std::vector<float> vertices; // interleaved local position, linear color
};
struct Pose {
    std::array<float, 3> p{};
    std::array<float, 4> q{0, 0, 0, 1};
    bool hidden = false;
    std::optional<editorview::Matrix> matrix;
    float scale = 1;
};
class Viewport {
  public:
    explicit Viewport(HWND);
    ~Viewport();
    bool backend(const std::string &requested, std::wstring &error);
    bool mesh(std::vector<Part>, std::wstring &error);
    void transform(std::unordered_map<std::string, Pose> values);
    void setProjectionMode(const std::string &mode);
    void setWireframeEnabled(bool enabled);
    void select(const std::string &id);
    void setTheme(const std::string &theme);
    void resetCamera();
    void pan(float dx, float dy);
    void orbit(float dx, float dy);
    void zoom(float lines);
    void fit(float extent);
    void playing(bool active);
    void focus(const std::string &id);
    void follow(const std::string &id);
    std::string pick(int x, int y) const;
    bool draw(std::array<unsigned char, 3> *centerPixel = nullptr);
    const std::string &driver() const;

  private:
    struct State;
    std::unique_ptr<State> s;
};
