#include "../native/desktop/shared/game_ui_budget.hpp"
#include <condition_variable>
#include <iostream>
#include <limits>
#include <stdexcept>
#include <thread>
#include <type_traits>
#include <vector>
using namespace gameuibudget;
unsigned checks=0;
void check(bool b,const char *s){++checks;if(!b)throw std::runtime_error(s);}
int main(){try{
    static_assert(!std::is_copy_constructible<GPULease>::value,"single owner");
    static_assert(std::is_nothrow_move_constructible<GPULease>::value,"safe transfer");
    static_assert(!std::is_copy_constructible<CPUAdmission>::value,"single worker");
    std::string error;Owner editor{1,1},runtime{2,5};
    {Ledger l;check(!l.reserveGPU(1,{0,1},error),"missing owner rejected");check(!error.empty(),"owner error visible");
        check(!l.reserveGPU(1,{1,0},error),"missing generation rejected");
        check(!l.reserveGPU(UINT64_MAX,editor,error),"overflow rejected");
        check(l.snapshot().gpuBytes==0,"rejection has no charge");
        auto a=l.reserveGPU(MaxGPUBytes/2,editor,error);check(bool(a)&&error.empty(),"editor reserve");
        auto b=l.reserveGPU(MaxGPUBytes/2,runtime,error);check(bool(b),"runtime shares remaining budget");
        check(!l.reserveGPU(1,runtime,error),"aggregate overflow rejected");
        check(l.snapshot().gpuBytes==MaxGPUBytes,"active plus pending counted");
        a.markSubmitted();auto transferred=std::move(a);check(!a&&transferred.bytes()==MaxGPUBytes/2,"move retains charge");
        check(transferred.owner().id==1&&transferred.owner().generation==1,"owner survives transfer");
        transferred.complete();transferred.complete();check(l.snapshot().gpuBytes==MaxGPUBytes/2,"completion refunds once");
        b.complete();check(l.snapshot().gpuBytes==0&&!l.snapshot().poisoned,"all known work refunded");
        {auto unused=l.reserveGPU(10,editor,error);check(bool(unused),"unused reservation");}
        check(l.snapshot().gpuBytes==0,"unused reservation auto rollback");
        auto zero=l.reserveGPU(0,runtime,error);check(bool(zero),"solid only bundle admitted");zero.markSubmitted();zero.complete();check(!l.snapshot().poisoned,"solid completed safely");}
    {Ledger l;{auto partial=l.reserveGPU(MaxGPUBytes,editor,error);partial.markSubmitted();}
        check(l.snapshot().gpuBytes==MaxGPUBytes,"abandoned partial upload remains charged");
        check(l.snapshot().quarantinedBytes==MaxGPUBytes&&l.snapshot().poisoned,"unknown upload quarantined");
        check(!l.reserveGPU(0,runtime,error),"even zero bytes cannot restart unknown device");}
    {Ledger l;auto a=l.reserveGPU(3,editor,error);a.markSubmitted();auto b=l.reserveGPU(7,runtime,error);a=std::move(b);
        check(l.snapshot().gpuBytes==10&&l.snapshot().quarantinedBytes==3,"overwrite submitted owner quarantines");
        a.complete();check(l.snapshot().gpuBytes==3,"known unrelated owner can release");}
    {Ledger l;auto a=l.reserveGPU(4,editor,error);a.quarantine();a.quarantine();
        check(l.snapshot().quarantinedBytes==4,"explicit quarantine only once");check(!l.reserveGPU(1,runtime,error),"quarantine shared across owners");}
    {Ledger l;auto a=l.acquireCPU(editor,error);check(bool(a)&&l.snapshot().cpuBusy,"worker admitted");
        check(!l.acquireCPU(runtime,error),"second worker refused");auto result=std::move(a);
        check(!a&&result.owner().generation==1,"result takes worker admission");
        check(!l.acquireCPU(runtime,error),"queued completed pixels still block next worker");result.release();
        auto next=l.acquireCPU(runtime,error);check(bool(next)&&next.owner().id==2,"consumer release allows next owner");next.release();check(!l.snapshot().cpuBusy,"CPU token explicit release");
        {auto token=l.acquireCPU(editor,error);check(bool(token),"CPU cancellation admitted");}check(!l.snapshot().cpuBusy,"cancelled preparation releases admission");
        check(!l.acquireCPU({0,1},error),"CPU owner required");check(!l.acquireCPU({1,0},error),"CPU generation required");}
    {Ledger l;std::mutex mutex;std::condition_variable cv;unsigned arrived=0,accepted=0;bool release=false;std::vector<std::thread> threads;
        for(unsigned i=0;i<64;i++)threads.emplace_back([&,i]{std::string e;auto lease=l.reserveGPU(1024*1024,{i+1,1},e);if(lease)lease.markSubmitted();
            {std::unique_lock<std::mutex> lock(mutex);++arrived;if(lease)++accepted;cv.notify_all();cv.wait(lock,[&]{return release;});}lease.complete();});
        {std::unique_lock<std::mutex> lock(mutex);cv.wait(lock,[&]{return arrived==64;});check(accepted==32,"concurrent reservation exact capacity");check(l.snapshot().gpuBytes==MaxGPUBytes,"concurrent peak never exceeds limit");release=true;}cv.notify_all();for(auto &t:threads)t.join();check(l.snapshot().gpuBytes==0&&!l.snapshot().poisoned,"concurrent known completions all refund");}
    check(&processLedger()==&processLedger(),"process singleton stable");
    std::cout<<"PASS "<<checks<<" shared UI budget assertions\n";return 0;
}catch(const std::exception &e){std::cerr<<"FAIL after "<<checks<<": "<<e.what()<<"\n";return 1;}}
