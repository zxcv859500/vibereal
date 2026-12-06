#pragma once
#include "game_ui_budget.hpp"
#include <cstdint>
#include <deque>
#include <map>
#include <mutex>

// Process-wide admission/fairness; platform adapters own their latest Job.
// No thread, HWND, graphics API or user callback is retained here.
namespace gameuischeduler {
using Owner=gameuibudget::Owner;
struct Ticket { Owner owner; uint64_t serial=0; };
class Scheduler;
class Lease {
public:
    Lease() noexcept=default;
    Lease(const Lease&)=delete; Lease& operator=(const Lease&)=delete;
    Lease(Lease&&) noexcept; Lease& operator=(Lease&&) noexcept;
    ~Lease();
    explicit operator bool() const noexcept{return scheduler_!=nullptr;}
    bool cancelled() const noexcept;
    Ticket ticket() const noexcept{return ticket_;}
    // Release only AFTER all prepared pixels have been uploaded or destroyed.
    void release() noexcept;
private:
    friend class Scheduler;
    Scheduler *scheduler_=nullptr;Ticket ticket_{};gameuibudget::CPUAdmission admission_;
};
class Scheduler {
public:
    Ticket request(Owner); // owner-local latest pending; never cancels same-generation active work
    Lease begin(Ticket);   // empty until this exact pending ticket is first and CPU/result slot is free
    bool valid(Ticket) const noexcept; // generation lifetime, not latest pending equality
    bool pending(Ticket) const noexcept;
    void cancel(Owner) noexcept;
private:
    friend class Lease;
    void finish(Ticket) noexcept;
    struct Slot {uint64_t generation=0,pending=0;bool live=false;};
    mutable std::mutex mutex_;std::map<uint64_t,Slot> owners_;std::deque<uint64_t> queue_;
    Ticket active_{};uint64_t sequence_=0;
};
Scheduler &processScheduler(); // process-lived, like the shared budget ledger
uint64_t nextOwner() noexcept;
}
