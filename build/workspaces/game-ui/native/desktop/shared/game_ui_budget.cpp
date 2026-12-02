#include "game_ui_budget.hpp"
#include <utility>

namespace gameuibudget {
GPULease::GPULease(Ledger *l,uint64_t n,Owner o) noexcept:ledger_(l),bytes_(n),owner_(o) {}
GPULease::GPULease(GPULease &&o) noexcept { *this=std::move(o); }
GPULease &GPULease::operator=(GPULease &&o) noexcept {
    if(this!=&o){dispose();ledger_=o.ledger_;bytes_=o.bytes_;owner_=o.owner_;submitted_=o.submitted_;o.ledger_=nullptr;o.bytes_=0;o.submitted_=false;}
    return *this;
}
GPULease::~GPULease(){dispose();}
void GPULease::dispose() noexcept {if(submitted_)quarantine();else complete();}
void GPULease::complete() noexcept {if(ledger_){ledger_->finishGPU(bytes_,false);ledger_=nullptr;bytes_=0;submitted_=false;}}
void GPULease::quarantine() noexcept {if(ledger_){ledger_->finishGPU(bytes_,true);ledger_=nullptr;bytes_=0;submitted_=false;}}
CPUAdmission::CPUAdmission(Ledger *l,Owner o) noexcept:ledger_(l),owner_(o) {}
CPUAdmission::CPUAdmission(CPUAdmission &&o) noexcept { *this=std::move(o); }
CPUAdmission &CPUAdmission::operator=(CPUAdmission &&o) noexcept {
    if(this!=&o){release();ledger_=o.ledger_;owner_=o.owner_;o.ledger_=nullptr;}return *this;
}
CPUAdmission::~CPUAdmission(){release();}
void CPUAdmission::release() noexcept {if(ledger_){ledger_->finishCPU();ledger_=nullptr;}}
GPULease Ledger::reserveGPU(uint64_t bytes,Owner owner,std::string &error) {
    std::lock_guard<std::mutex> lock(mutex_);error.clear();
    if(!owner.id||!owner.generation){error="UI resource owner/generation is missing";return {};}
    if(state_.poisoned){error="UI GPU completion is unknown; restart the application";return {};}
    if(bytes>MaxGPUBytes||state_.gpuBytes>MaxGPUBytes-bytes){error="UI textures exceed the shared 32 MiB budget";return {};}
    state_.gpuBytes+=bytes;return GPULease(this,bytes,owner);
}
CPUAdmission Ledger::acquireCPU(Owner owner,std::string &error) {
    std::lock_guard<std::mutex> lock(mutex_);error.clear();
    if(!owner.id||!owner.generation){error="UI preparation owner/generation is missing";return {};}
    if(state_.cpuBusy){error="UI preparation/result is still owned by another request";return {};}
    state_.cpuBusy=true;return CPUAdmission(this,owner);
}
Snapshot Ledger::snapshot() const noexcept {std::lock_guard<std::mutex> lock(mutex_);return state_;}
void Ledger::poison() noexcept {std::lock_guard<std::mutex> lock(mutex_);state_.poisoned=true;}
void Ledger::finishGPU(uint64_t bytes,bool quarantine) noexcept {
    std::lock_guard<std::mutex> lock(mutex_);
    if(quarantine){state_.quarantinedBytes+=bytes;state_.poisoned=true;}else state_.gpuBytes-=bytes;
}
void Ledger::finishCPU() noexcept {std::lock_guard<std::mutex> lock(mutex_);state_.cpuBusy=false;}
// Detached retirement owners can outlive other function statics during exit.
// Intentionally process-lived: a late lease must never touch a dead mutex.
Ledger &processLedger(){static Ledger *const ledger=new Ledger;return *ledger;}
} // namespace gameuibudget
