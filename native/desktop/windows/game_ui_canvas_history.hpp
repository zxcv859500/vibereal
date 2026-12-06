#pragma once
#include "game_ui_authoring_model.hpp"
#include "../shared/game_ui_interaction.hpp"
#include <functional>

namespace gameui {
enum class CanvasHistoryResult { GestureCancelled, Blocked, Empty, Applied };
// Every entry (button, accessibility command and Canvas shortcut) must reach
// this boundary before any generic command cancellation. The first request
// during a gesture consumes cancellation only; the history cursor is intact.
inline CanvasHistoryResult applyCanvasHistory(model::Draft &draft,gameuiedit::History &history,
                                             bool redo,bool formBlocked,const std::function<bool()> &cancelGesture) {
    if(cancelGesture&&cancelGesture())return CanvasHistoryResult::GestureCancelled;
    if(formBlocked||!draft.editable())return CanvasHistoryResult::Blocked;
    const auto before=draft.value;
    auto candidate=redo?history.redo(before):history.undo(before);
    if(!draft.applyCanvas(before,std::move(candidate)))return CanvasHistoryResult::Empty;
    if(redo)history.acceptRedo(draft.value);else history.acceptUndo(draft.value);
    return CanvasHistoryResult::Applied;
}
}
