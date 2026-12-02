#pragma once
#include <cstdint>

namespace runtimegpu {
// A timer polls one GPU completion result at a time. Tickets prevent a cancelled
// query or late timer from allocating/acknowledging a superseded resource set.
enum class Query { Pending, Complete, Failed };
enum class Poll { Ignore, Waiting, Ready, Failed };
inline bool mayRecreateDevice(bool removed,Query completion){return removed||completion==Query::Complete;}
class StageGate {
    uint64_t ticket_=0,started_=0;bool waiting_=false;
  public:
    uint64_t begin(uint64_t now){++ticket_;started_=now;waiting_=true;return ticket_;}
    void cancel(){++ticket_;waiting_=false;}
    bool waiting()const{return waiting_;}
    Poll poll(uint64_t ticket,Query query,uint64_t now){
        if(!waiting_||ticket!=ticket_)return Poll::Ignore;
        if(query==Query::Failed||now-started_>=10000){waiting_=false;return Poll::Failed;}
        if(query==Query::Pending)return Poll::Waiting;
        waiting_=false;return Poll::Ready;
    }
};

enum class Client { Editor, Player };
enum class Recovery { Idle, Waiting, Failed, Restored, Restarted };
// Shared by the actual editor/player callbacks and CPU failure-injection tests.
// A failed prepare is observable even when a hidden view never receives paint.
class RecoveryGate {
    bool faulted_=false,restartRequested_=false,stopRequested_=false;
    bool hasHostState_=false,lastHostPlaying_=false,stopPending_=false;
  public:
    bool faulted()const{return faulted_;}
    void fail(){faulted_=true;}
    void backendResult(bool ok){faulted_=!ok;if(ok)stopRequested_=false;}
    bool takeStopRequest(){if(!faulted_||stopRequested_)return false;stopRequested_=stopPending_=true;return true;}
    void hostState(bool playing){
        if(playing&&faulted_&&hasHostState_&&!lastHostPlaying_)stopRequested_=false;
        hasHostState_=true;lastHostPlaying_=playing;if(!playing)stopPending_=false;
    }
    void requestRestart(){restartRequested_=true;}
    void cancelRestart(){restartRequested_=false;}
    template<class Ack> void prepared(bool ok,bool gpuFailure,Ack acknowledge){
        if(!ok&&gpuFailure){fail();stopRequested_=stopPending_=true;}
        acknowledge(); // Publish the fault before sending the matching false ACK.
    }
    template<class Rebuild,class Ready,class Start>
    Recovery advance(Client client,bool hostPlaying,bool staging,Rebuild rebuild,Ready ready,Start start){
        if(!faulted_){
            if(client==Client::Player&&restartRequested_){restartRequested_=false;start();return Recovery::Restarted;}
            return Recovery::Idle;
        }
        if((client==Client::Player&&!restartRequested_)||!hasHostState_||stopPending_||hostPlaying||staging)return Recovery::Waiting;
        // One explicit restart authorizes one device rebuild attempt. A failed
        // attempt needs another user action; a later host state never auto-plays.
        const bool restart=client==Client::Player&&restartRequested_;
        if(restart)restartRequested_=false;
        if(!rebuild())return Recovery::Failed;
        backendResult(true);ready();
        if(restart){start();return Recovery::Restarted;}
        return Recovery::Restored;
    }
};
}
