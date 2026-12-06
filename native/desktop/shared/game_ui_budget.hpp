#pragma once
#include <cstdint>
#include <mutex>
#include <string>

// Application-owned UI pixel/texture admission, shared by editor and runtime.
// Driver/OS caches are outside these limits. No graphics APIs or scheduler here.
namespace gameuibudget {
constexpr uint64_t MaxGPUBytes = 32ull * 1024 * 1024;
constexpr uint64_t MaxCPUBytes = 128ull * 1024 * 1024;
struct Owner { uint64_t id=0, generation=0; };
struct Snapshot { uint64_t gpuBytes=0, quarantinedBytes=0; bool cpuBusy=false, poisoned=false; };
class Ledger;
class GPULease {
public:
    GPULease() noexcept = default;
    GPULease(const GPULease &) = delete;
    GPULease &operator=(const GPULease &) = delete;
    GPULease(GPULease &&) noexcept;
    GPULease &operator=(GPULease &&) noexcept;
    ~GPULease();
    explicit operator bool() const noexcept { return ledger_ != nullptr; }
    uint64_t bytes() const noexcept { return bytes_; }
    Owner owner() const noexcept { return owner_; }
    // Before the first allocation/upload that could enqueue device work.
    void markSubmitted() noexcept { submitted_=true; }
    // Only after all use completed, or when no asynchronous work was submitted.
    void complete() noexcept;
    // Unknown completion: preserve charge and permanently reject new uploads.
    void quarantine() noexcept;
private:
    friend class Ledger;
    GPULease(Ledger *,uint64_t,Owner) noexcept;
    void dispose() noexcept;
    Ledger *ledger_=nullptr; uint64_t bytes_=0; Owner owner_; bool submitted_=false;
};
class CPUAdmission {
public:
    CPUAdmission() noexcept = default;
    CPUAdmission(const CPUAdmission &) = delete;
    CPUAdmission &operator=(const CPUAdmission &) = delete;
    CPUAdmission(CPUAdmission &&) noexcept;
    CPUAdmission &operator=(CPUAdmission &&) noexcept;
    ~CPUAdmission();
    explicit operator bool() const noexcept { return ledger_ != nullptr; }
    Owner owner() const noexcept { return owner_; }
    // Retain until prepared pixels are consumed by upload or discarded.
    void release() noexcept;
private:
    friend class Ledger;
    CPUAdmission(Ledger *,Owner) noexcept;
    Ledger *ledger_=nullptr; Owner owner_;
};
class Ledger {
public:
    Ledger() = default;
    Ledger(const Ledger &) = delete;
    Ledger &operator=(const Ledger &) = delete;
    // Ledger must outlive every lease. All methods are thread safe.
    GPULease reserveGPU(uint64_t bytes,Owner,std::string &error);
    CPUAdmission acquireCPU(Owner,std::string &error);
    Snapshot snapshot() const noexcept;
    // Also used when a device fault has no texture allocation to quarantine.
    void poison() noexcept;
private:
    friend class GPULease; friend class CPUAdmission;
    void finishGPU(uint64_t,bool quarantine) noexcept;
    void finishCPU() noexcept;
    mutable std::mutex mutex_; Snapshot state_;
};
Ledger &processLedger();
} // namespace gameuibudget
