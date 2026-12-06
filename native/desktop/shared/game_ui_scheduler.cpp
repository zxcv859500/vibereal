#include "game_ui_scheduler.hpp"
#include <algorithm>
#include <atomic>
#include <limits>
#include <stdexcept>
#include <utility>
namespace gameuischeduler {
Lease::Lease(Lease &&o) noexcept{*this=std::move(o);}
Lease &Lease::operator=(Lease &&o) noexcept{if(this!=&o){release();scheduler_=o.scheduler_;ticket_=o.ticket_;admission_=std::move(o.admission_);o.scheduler_=nullptr;}return *this;}
Lease::~Lease(){release();}
bool Lease::cancelled()const noexcept{return !scheduler_||!scheduler_->valid(ticket_);}
void Lease::release()noexcept{if(scheduler_){auto *s=scheduler_;scheduler_=nullptr;admission_.release();s->finish(ticket_);}}
Ticket Scheduler::request(Owner owner){
    if(!owner.id||!owner.generation)throw std::runtime_error("UI work owner/generation is missing");
    std::lock_guard<std::mutex> lock(mutex_);
    if(sequence_==std::numeric_limits<uint64_t>::max())throw std::runtime_error("UI work sequence exhausted");
    auto found=owners_.find(owner.id);
    if(found==owners_.end()){
        if(owners_.size()>=16)throw std::runtime_error("Too many UI preparation owners");
        found=owners_.emplace(owner.id,Slot{}).first;
    }
    auto &slot=found->second;
    if(owner.generation<slot.generation||(!slot.live&&slot.generation&&owner.generation==slot.generation))throw std::runtime_error("Stale or cancelled UI work generation");
    if(!slot.pending)queue_.push_back(owner.id);
    slot={owner.generation,++sequence_,true};return {owner,slot.pending};
}
Lease Scheduler::begin(Ticket t){
    std::lock_guard<std::mutex> lock(mutex_);auto it=owners_.find(t.owner.id);
    if(active_.serial||queue_.empty()||queue_.front()!=t.owner.id||it==owners_.end()||!it->second.live||it->second.generation!=t.owner.generation||it->second.pending!=t.serial)return {};
    std::string error;auto admission=gameuibudget::processLedger().acquireCPU(t.owner,error);if(!admission)return {};
    Lease result;result.scheduler_=this;result.ticket_=t;result.admission_=std::move(admission);
    active_=t;it->second.pending=0;queue_.pop_front();return result;
}
bool Scheduler::valid(Ticket t)const noexcept{std::lock_guard<std::mutex> lock(mutex_);auto i=owners_.find(t.owner.id);return t.serial&&i!=owners_.end()&&i->second.live&&i->second.generation==t.owner.generation;}
bool Scheduler::pending(Ticket t)const noexcept{std::lock_guard<std::mutex> lock(mutex_);auto i=owners_.find(t.owner.id);return t.serial&&i!=owners_.end()&&i->second.live&&i->second.generation==t.owner.generation&&i->second.pending==t.serial;}
void Scheduler::cancel(Owner owner)noexcept{std::lock_guard<std::mutex> lock(mutex_);auto i=owners_.find(owner.id);if(i==owners_.end()||i->second.generation!=owner.generation)return;queue_.erase(std::remove(queue_.begin(),queue_.end(),owner.id),queue_.end());if(active_.serial&&active_.owner.id==owner.id&&active_.owner.generation==owner.generation){i->second.live=false;i->second.pending=0;}else owners_.erase(i);}
void Scheduler::finish(Ticket t)noexcept{std::lock_guard<std::mutex> lock(mutex_);if(active_.serial==t.serial&&active_.owner.id==t.owner.id&&active_.owner.generation==t.owner.generation){active_={};auto i=owners_.find(t.owner.id);if(i!=owners_.end()&&!i->second.live&&!i->second.pending)owners_.erase(i);}}
Scheduler &processScheduler(){static auto *value=new Scheduler;return *value;}
uint64_t nextOwner()noexcept{static std::atomic<uint64_t> value{1};return value.fetch_add(1);}
}
