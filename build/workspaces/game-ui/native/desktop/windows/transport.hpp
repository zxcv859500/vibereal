#pragma once
#include "viewport.hpp"
#include "vendor/json.hpp"
#include <deque>
#include <mutex>
#include <condition_variable>
#include <functional>
#include <memory>
#include <utility>

using Json = nlohmann::json;
constexpr UINT HostMessage = WM_APP + 1;
constexpr UINT HostQuitMessage = WM_APP + 3;
struct Packet {
    Json data;
    std::vector<Part> parts;
};
// The queue budget continues to include a batch until its UI callbacks return.
struct PacketBatch {
    std::deque<Packet> packets;
    std::function<void()> release;
    PacketBatch() = default;
    PacketBatch(const PacketBatch &) = delete;
    PacketBatch &operator=(const PacketBatch &) = delete;
    PacketBatch(PacketBatch &&other) noexcept
        : packets(std::move(other.packets)), release(std::exchange(other.release, {})) {}
    ~PacketBatch() { if (release) release(); }
    auto begin() { return packets.begin(); }
    auto end() { return packets.end(); }
};
class Transport {
  public:
    Transport() = default;
    ~Transport();
    Transport(const Transport &) = delete;
    Transport &operator=(const Transport &) = delete;
    void start(HWND window, const std::string &role = "editor");
    void send(Json message);
    // Returns true only when no live connection remains. Otherwise the UI
    // keeps pumping until HostQuitMessage after host EOF or a 5s deadline.
    bool requestQuit();
    void finish();
    PacketBatch receive();
#ifdef VIBEREAL_TRANSPORT_TEST
    static void testPauseBeforeIO(bool writing, HANDLE entered, HANDLE resume);
    static void testFailLaunch(int kind);
    static unsigned testWorkers();
#endif

  private:
    struct State;
    std::shared_ptr<State> state;
};
