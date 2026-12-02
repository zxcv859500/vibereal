#include "game_ui_worker.hpp"
#include <windows.h>
#include <condition_variable>
#include <map>
#include <mutex>
#include <thread>
#include <chrono>
namespace gameui {
namespace {
struct Job {gameuischeduler::Ticket ticket;PrepareWork work;std::shared_ptr<const void> context;};
class Worker {
    std::mutex mutex;std::condition_variable wake;std::map<uint64_t,Job> pending;
    std::optional<PreparedResult> result;bool stopping=false;std::thread thread;
    void run(){
        const HRESULT initialized=CoInitializeEx(nullptr,COINIT_MULTITHREADED);
        for(;;){Job job;gameuischeduler::Lease lease;
            {std::unique_lock<std::mutex> lock(mutex);
                wake.wait_for(lock,std::chrono::milliseconds(16),[&]{return stopping||!pending.empty();});if(stopping)break;
                for(auto i=pending.begin();i!=pending.end();){
                    if(!gameuischeduler::processScheduler().pending(i->second.ticket)){i=pending.erase(i);continue;}
                    lease=gameuischeduler::processScheduler().begin(i->second.ticket);
                    if(lease){job=std::move(i->second);pending.erase(i);break;}++i;
                }
                if(!lease){wake.wait_for(lock,std::chrono::milliseconds(16));continue;}
            }
            PreparedResult done;done.lease=std::move(lease);done.ticket=job.ticket;done.context=std::move(job.context);
            try{if(FAILED(initialized))throw std::runtime_error("UI worker COM initialization failed");auto cancelled=[&]{return done.lease.cancelled();};if(!cancelled())done.prepared=std::make_unique<PreparedCanvas>(job.work(cancelled));}
            catch(const std::exception &error){done.error=error.what();}
            {std::lock_guard<std::mutex> lock(mutex);if(!stopping&&!done.lease.cancelled())result=std::move(done);}
        }
        if(SUCCEEDED(initialized))CoUninitialize();
    }
public:
    Worker():thread([this]{run();}){}
    ~Worker(){{std::lock_guard<std::mutex> lock(mutex);stopping=true;for(const auto &[id,job]:pending)gameuischeduler::processScheduler().cancel(job.ticket.owner);pending.clear();result.reset();}wake.notify_one();thread.join();}
    gameuischeduler::Ticket submit(gameuischeduler::Owner owner,PrepareWork work,std::shared_ptr<const void> context){std::lock_guard<std::mutex> lock(mutex);auto entry=pending.try_emplace(owner.id);try{auto ticket=gameuischeduler::processScheduler().request(owner);entry.first->second={ticket,std::move(work),std::move(context)};wake.notify_one();return ticket;}catch(...){if(entry.second)pending.erase(entry.first);throw;}}
    std::optional<PreparedResult> take(gameuischeduler::Owner owner){std::lock_guard<std::mutex> lock(mutex);if(!result||result->ticket.owner.id!=owner.id||result->ticket.owner.generation!=owner.generation)return {};auto value=std::move(result);result.reset();return value;}
    void cancel(gameuischeduler::Owner owner){std::lock_guard<std::mutex> lock(mutex);gameuischeduler::processScheduler().cancel(owner);auto i=pending.find(owner.id);if(i!=pending.end()&&i->second.ticket.owner.generation==owner.generation)pending.erase(i);if(result&&result->ticket.owner.id==owner.id&&result->ticket.owner.generation==owner.generation)result.reset();wake.notify_one();}
};
Worker &worker(){static Worker value;return value;}
}
gameuischeduler::Ticket submitPreparation(gameuischeduler::Owner o,PrepareWork work,std::shared_ptr<const void> context){return worker().submit(o,std::move(work),std::move(context));}
std::optional<PreparedResult> takePreparation(gameuischeduler::Owner o){return worker().take(o);}
void cancelPreparation(gameuischeduler::Owner o){worker().cancel(o);}
}
