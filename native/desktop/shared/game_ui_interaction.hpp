#pragma once
#include "game_ui_paint.hpp"
#include <deque>

// Editor interaction over an already-validated, displayed projection. This is
// independent of game button hit testing and never evaluates tree layout.
namespace gameuiedit {
using Json = gameuipaint::Json;
using Rect = gameuipaint::Rect;
struct View { double width=0, height=0, handleScale=1; }; // physical client pixels
struct Guide { Rect rect; std::array<float,4> color; }; // clipped physical pixels

enum class Operation { None, Move, Reorder, NW, N, NE, E, SE, S, SW, W };
class Interaction {
public:
    // Caller supplies the exact screen/projection that reached GPU Ready. Any
    // revision/backend/size/DPI/focus change must cancel before replacing it.
    void install(const Json &screen, const Json &projection, View view,
                 const std::string &selected);
    void clear();
    void select(const std::string &nodeID);
    // begin also updates selection. A false return means no pointer capture is
    // needed (root/background/outside); selected() still reports the selection.
    bool begin(double x, double y);
    void move(double x, double y);
    // A complete changed screen, or null for click/cancel/error/no-op. The
    // caller verifies snapshot()==current flushed draft, then applies once.
    Json finish(double x, double y);
    void cancel();
    bool installed() const { return installed_; }
    bool active() const { return active_; }
    bool moved() const { return moved_; }
    bool valid() const { return error_.empty(); }
    const std::string &selected() const { return selected_; }
    const std::string &error() const { return error_; }
    const Json &snapshot() const { return screen_; }
    Operation operation() const { return operation_; }
    std::vector<Guide> guides() const;
    std::vector<gameuipaint::Draw> overlayDraws() const;
private:
    struct Node { std::string id,parent; Rect rect,clip; bool visible=false; };
    const Node *projected(const std::string &) const;
    const Json *authored(const std::string &) const;
    Rect physical(Rect) const;
    Rect visibleClip(const Node &) const;
    std::vector<std::pair<Operation,Rect>> handles() const;
    Json screen_, projection_, candidate_;
    std::vector<Node> nodes_;
    View view_; Rect viewport_, ghost_, marker_;
    double density_=1, scale_=1, startX_=0, startY_=0;
    std::string selected_, error_;
    Operation operation_=Operation::None;
    bool installed_=false, active_=false, moved_=false;
};

// Canvas edits only. Any unrelated form/tree/screen edit clears this history.
// Call push only after the local draft callback accepted the whole candidate.
// Undo/redo return candidates without changing the cursor; acceptUndo/Redo are
// called only after the same local callback succeeds. Nothing saves to host.
class History {
public:
    void clear();
    // Failure preserves the already-applied draft, clears history and returns
    // false; the caller displays an undo-record warning.
    bool push(const Json &before, const Json &after) noexcept;
    bool canUndo(const Json &current) const;
    bool canRedo(const Json &current) const;
    Json undo(const Json &current) const;
    Json redo(const Json &current) const;
    void acceptUndo(const Json &newCurrent);
    void acceptRedo(const Json &newCurrent);
    size_t count() const { return entries_.size(); }
    size_t bytes() const { return bytes_; }
private:
    struct Entry { Json before,after; size_t bytes; };
    std::deque<Entry> entries_;
    size_t cursor_=0, bytes_=0;
};
} // namespace gameuiedit
