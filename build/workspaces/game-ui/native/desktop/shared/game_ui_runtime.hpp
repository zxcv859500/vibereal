#pragma once
#include "game_ui_paint.hpp"
#include <array>
#include <deque>
#include <memory>
#include <optional>

namespace gameuiruntime {
using Json=gameuipaint::Json;
struct Catalog {Json images=Json::array();std::array<double,2> referenceSize{1280,720};};
struct Viewport {uint32_t width=0,height=0;uint64_t revision=0;};
struct Identity {std::string epoch;uint64_t resource=0,frame=0,viewport=0;};
class Controller;
struct Frame {
    Identity identity;std::string phase;bool blocksGameplay=true;Json ui,projections,world;
private:
    Frame()=default;Frame(const Frame&)=delete;Frame& operator=(const Frame&)=delete;friend class Controller;uint64_t owner=0,generation=0;
};
using FramePtr=std::shared_ptr<const Frame>;
Catalog parseCatalog(const Json &);
Json stripWorld(const Json &flat);
// Platform invokes display only after one world+UI presentation AND its exact
// GPU completion succeeded. offer is validation/staging, never display.
class Controller {
public:
    Controller();
    Controller(const Controller&)=delete;Controller& operator=(const Controller&)=delete;
    void prepare(std::string epoch,uint64_t resource,Catalog,uint32_t width,uint32_t height);
    std::optional<Json> resize(uint32_t width,uint32_t height);
    FramePtr offer(const Json &flat);
    void display(FramePtr);
    void block() noexcept;
    void cancelPointer() noexcept;
    void stop() noexcept;
    bool pointerDown(double x,double y);
    std::optional<Json> pointerUp(double x,double y);
    std::optional<Json> intent(const std::string &);
    bool ack(const Json &packet); // stale visit returns false; malformed/current gap throws
    bool enabled()const noexcept{return enabled_;}
    bool blocked()const noexcept{return !ready_||!displayed_||displayed_->blocksGameplay||terminal_;}
    bool ready()const noexcept{return ready_&&!terminal_;}
    const Viewport &viewport()const noexcept{return viewport_;}
    const Catalog &catalog()const noexcept{return catalog_;}
    const FramePtr &displayed()const noexcept{return displayed_;}
    const std::string &phase()const noexcept{return phase_;}
    Json viewportACK()const;
    Json initialViewportACK()const;
private:
    struct Press {FramePtr frame;std::string screen,node;double x=0,y=0;};
    Catalog catalog_;Viewport viewport_,initialViewport_;std::string epoch_,phase_;uint64_t resource_=0,seen_=0,processed_=0,nextSeq_=0,acked_=0,owner_=0,generation_=0;
    bool enabled_=false,ready_=false,terminal_=false;FramePtr displayed_;std::optional<Press> press_;
    std::deque<Json> outstanding_;Json lastAck_;
    std::optional<Json> command(Json,FramePtr);
};
}
