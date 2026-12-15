#pragma once
#include <windows.h>
#include <array>
#include <cstddef>
#include <memory>
#include <functional>
#include <optional>
#include <string>
#include <vector>
#include <unordered_map>
#include "../shared/viewport_camera.hpp"
#include "../shared/viewport_alpha.hpp"
#include "../shared/runtime_catalog.hpp"
#include "../shared/player_graphics_quality.hpp"

struct RuntimeTextureData {
    std::string id,uvOrigin;uint32_t width=0,height=0;std::vector<uint8_t> png;
};
struct Part {
    std::string id;
    std::vector<float> vertices; // interleaved local position, linear color
    std::vector<uint32_t> indices; // empty means non-indexed triangle list
    bool pbr=false;
    float roughness=.96f,metalness=0;
    viewportalpha::Mode alphaMode=viewportalpha::Mode::Opaque;
    float alphaCutoff=.5f;
    std::string textureID,normalTextureID,metalRoughnessTextureID;
    std::shared_ptr<const RuntimeTextureData> texture,normalTexture,metalRoughnessTexture;
    size_t stride() const { return texture||normalTexture||metalRoughnessTexture?11u:pbr?9u:6u; }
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
    explicit Viewport(HWND, uint32_t graphicsQuality = VRPlayerGraphicsQualityStandard);
    ~Viewport();
    bool backend(const std::string &requested, std::wstring &error);
    bool mesh(std::vector<Part>, std::wstring &error); // Initial diagnostic mesh only.
    void meshAsync(std::vector<Part>, std::function<void(bool,std::wstring)> completion);
    static constexpr UINT_PTR RuntimePollTimer = 0x7652;
    static constexpr UINT_PTR RuntimeUIPollTimer = 0x7653;
    void runtimePrepare(const nlohmann::json &, std::vector<Part>, std::function<void(bool,std::wstring)> completion);
    void pollRuntime();
    bool runtimeFrame(const nlohmann::json &, bool &applied, std::wstring &error);
    void runtimeCancel(const std::string &epoch, uint64_t revision);
    void stopRuntime();
    nlohmann::json runtimeToken() const;
    bool runtimeDisplay() const;
    bool runtimeBusy() const;
    bool needsGraphicsRecovery() const;
    void runtimeUISender(std::function<void(nlohmann::json)>);
    void runtimeUIDisplayed(std::function<void(const nlohmann::json &)>);
    // Smoke only; no readback cost when unset. Success requires this actual
    // solid-UI pixel and the same pair's confirmed completion/presentation.
    void runtimeUIProbe(std::function<void(bool,const nlohmann::json &)>);
    bool runtimeUIEnabled() const;
    bool runtimeUIBlocked() const;
    bool runtimeUISuspended() const;
    std::string runtimeUIPhase() const;
    nlohmann::json runtimeUIViewportACK() const;
    void runtimeUIResize();
    void runtimeUIAck(const nlohmann::json &);
    bool runtimeUIPointerDown(double,double);
    void runtimeUIPointerUp(double,double);
    void runtimeUICancelPointer();
    void runtimeUIIntent(const std::string &);
    void transform(std::unordered_map<std::string, Pose> values);
    void setProjectionMode(const std::string &mode);
    void setWireframeEnabled(bool enabled);
    void select(const std::string &id);
    void setTheme(const std::string &theme);
    void authoredLights(const nlohmann::json &scene);
    std::wstring authoredLightWarning() const;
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
    bool runtimeWorldFrame(const nlohmann::json &, bool &, std::wstring &);
    struct State;
    std::unique_ptr<State> s;
};
