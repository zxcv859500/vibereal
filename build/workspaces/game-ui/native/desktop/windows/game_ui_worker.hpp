#pragma once
#include "game_ui_resources.hpp"
#include "../shared/game_ui_scheduler.hpp"
#include <memory>
#include <optional>
namespace gameui {
struct PreparedResult {
    // Reverse destruction order: pixels/context die before admission releases.
    gameuischeduler::Lease lease;
    gameuischeduler::Ticket ticket;
    std::shared_ptr<const void> context;
    std::unique_ptr<PreparedCanvas> prepared;
    std::string error;
};
using PrepareWork=std::function<PreparedCanvas(const std::function<bool()>&)>;
gameuischeduler::Ticket submitPreparation(gameuischeduler::Owner,PrepareWork,std::shared_ptr<const void> context={});
std::optional<PreparedResult> takePreparation(gameuischeduler::Owner);
void cancelPreparation(gameuischeduler::Owner);
}
