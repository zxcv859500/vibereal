#import "GameUIRuntime.h"
#import "GameUIRaster.h"
#include "../shared/runtime_catalog.hpp"
#include <algorithm>
id VRGameUINativeJSON(const gameuipaint::Json &value){const auto bytes=value.dump();NSData *data=[NSData dataWithBytes:bytes.data() length:bytes.size()];return [NSJSONSerialization JSONObjectWithData:data options:NSJSONReadingFragmentsAllowed error:nil];}
static NSString *issue(const std::exception &e){return [NSString stringWithUTF8String:e.what()]?:@"게임 UI 자료가 잘못되었습니다.";}
@implementation VRGameUIRuntime {
    gameuiruntime::Controller _controller;
    gameuibudget::Owner _owner;
    gameuischeduler::Ticket _ticket;
    gameuiruntime::FramePtr _pending;
    NSDictionary *_prepare;
    NSDictionary *_initialViewportACK;
    NSArray *_pendingProjections;
    BOOL _busy,_retry;
    uint64_t _blockedUntilFrame;
}
- (instancetype)init {if((self=[super init]))_owner={gameuischeduler::nextOwner(),1};return self;}
- (BOOL)enabled{return _controller.enabled();}
- (BOOL)ready{return _controller.ready();}
- (BOOL)inputPausedForFocus:(BOOL)paused{return paused||(_controller.enabled()&&!_controller.ready());}
- (BOOL)blocksGameplay{return _controller.blocked();}
- (NSString *)phase{return [[NSString alloc] initWithBytes:_controller.phase().data() length:_controller.phase().size() encoding:NSUTF8StringEncoding];}
- (NSDictionary *)viewportACK {return _controller.enabled()&&_controller.viewport().width&&_controller.viewport().height?VRGameUINativeJSON(_controller.viewportACK()):nil;}
- (NSDictionary *)initialViewportACK{return _initialViewportACK;}
- (gameuibudget::Owner)owner{return _owner;}
- (void)cancelWork {gameuischeduler::processScheduler().cancel(_owner);++_owner.generation;_pending.reset();_pendingProjections=nil;_blockedUntilFrame=0;}
- (BOOL)prepare:(NSDictionary *)packet width:(uint32_t)width height:(uint32_t)height error:(NSString **)error {
    try {
        // World mesh bytes have already been decoded to NSData by HostBridge;
        // validate just the JSON identity instead of converting that payload.
        const auto epoch=runtimecatalog::id(VRGameUIJSON(packet[@"visitEpoch"]?:NSNull.null));
        const auto resource=runtimecatalog::integer(VRGameUIJSON(packet[@"resourceRevision"]?:NSNull.null),1,9007199254740990ULL);
        const BOOL hasUI=packet[@"ui"]!=nil;
        auto catalog=hasUI?gameuiruntime::parseCatalog(VRGameUIJSON(packet[@"ui"])):gameuiruntime::Catalog{};
        if(_prepare && [_prepare[@"visitEpoch"] isEqual:packet[@"visitEpoch"]] && [_prepare[@"resourceRevision"] isEqual:packet[@"resourceRevision"]]) {
            if(![_prepare[@"ui"] isEqual:packet[@"ui"]?:NSNull.null])throw std::runtime_error("Changed UI catalog under the same visit identity");return YES;
        }
        if(!hasUI){[self stop];_prepare=@{@"visitEpoch":packet[@"visitEpoch"],@"resourceRevision":packet[@"resourceRevision"],@"ui":NSNull.null};return YES;}
        [self cancelWork];_controller.prepare(epoch,resource,std::move(catalog),width,height);
        _initialViewportACK=VRGameUINativeJSON(_controller.initialViewportACK());
        _prepare=@{@"visitEpoch":packet[@"visitEpoch"],@"resourceRevision":packet[@"resourceRevision"],@"ui":packet[@"ui"]};return YES;
    }catch(const std::exception &e){if(error)*error=issue(e);return NO;}
}
- (NSInteger)offer:(NSDictionary *)frame error:(NSString **)error {
    try{auto candidate=_controller.offer(VRGameUIJSON(frame));if(!candidate)return 0;
        _ticket=gameuischeduler::processScheduler().request(_owner);_pending=std::move(candidate);_pendingProjections=frame[@"ui"][@"projections"];[self startWorker];return 1;
    }catch(const std::exception &e){if(error)*error=issue(e);return -1;}
}
- (void)startWorker {
    if(_busy||!_pending||!_controller.enabled())return;
    auto frame=_pending;auto ticket=_ticket;__weak VRGameUIRuntime *weak=self;
    const auto &size=_controller.viewport();NSArray *projections=_pendingProjections,*images=_prepare[@"ui"][@"images"];
    if(!VRPrepareGameUI(ticket,projections,images,size.width,size.height,YES,^(std::shared_ptr<VRGameUIPrepared> result,NSString *error){
        VRGameUIRuntime *runtime=weak;if(!runtime)return;runtime->_busy=NO;
        if(gameuischeduler::processScheduler().valid(ticket)&&[runtime current:frame owner:ticket.owner]){
            if(error){[runtime block];if(runtime.failed)runtime.failed(error);}else if(runtime.prepared)runtime.prepared(frame,result);
        }
        [runtime startWorker];
    })) {
        if(!_retry){_retry=YES;dispatch_after(dispatch_time(DISPATCH_TIME_NOW,16*NSEC_PER_MSEC),dispatch_get_main_queue(),^{VRGameUIRuntime *runtime=weak;if(runtime){runtime->_retry=NO;[runtime startWorker];}});}return;
    }
    _pending.reset();_pendingProjections=nil;_busy=YES;
}
- (BOOL)current:(gameuiruntime::FramePtr)frame owner:(gameuibudget::Owner)owner {
    return _controller.enabled()&&frame&&owner.id==_owner.id&&owner.generation==_owner.generation&&frame->identity.viewport==_controller.viewport().revision;
}
- (void)resizeWidth:(uint32_t)width height:(uint32_t)height {
    try {const auto previous=_controller.viewport();auto packet=_controller.resize(width,height);
        if(previous.width!=width||previous.height!=height)[self cancelWork];if(packet&&self.send)self.send(VRGameUINativeJSON(*packet));
    }catch(const std::exception &e){[self block];if(self.failed)self.failed(issue(e));}
}
- (BOOL)display:(gameuiruntime::FramePtr)frame {
    try {
        // Metal presentation callbacks may reach the main queue after a newer
        // confirmed surface. Such a callback must not roll the input token back.
        const auto displayed=_controller.displayed();
        if(frame&&displayed&&frame->identity.frame<displayed->identity.frame)return NO;
        _controller.display(frame);
        if(frame->identity.frame<_blockedUntilFrame)_controller.block();else _blockedUntilFrame=0;
        return YES;
    }catch(const std::exception &e){[self block];if(self.failed)self.failed(issue(e));return NO;}
}
- (void)blockUntilFrame:(uint64_t)frame {_blockedUntilFrame=std::max(_blockedUntilFrame,frame);_controller.block();}
- (void)block{_controller.block();}
- (void)cancelPointer{_controller.cancelPointer();}
- (BOOL)pointerDownX:(double)x y:(double)y {try{return _controller.pointerDown(x,y);}catch(const std::exception &e){if(self.failed)self.failed(issue(e));return YES;}}
- (void)pointerUpX:(double)x y:(double)y {try{auto packet=_controller.pointerUp(x,y);if(packet&&self.send)self.send(VRGameUINativeJSON(*packet));}catch(const std::exception &e){if(self.failed)self.failed(issue(e));}}
- (void)intent:(NSString *)name {try{auto packet=_controller.intent(VRGameUIJSON(name).get<std::string>());if(packet&&self.send)self.send(VRGameUINativeJSON(*packet));}catch(const std::exception &e){if(self.failed)self.failed(issue(e));}}
- (BOOL)ack:(NSDictionary *)packet error:(NSString **)error {try{_controller.ack(VRGameUIJSON(packet));return YES;}catch(const std::exception &e){if(error)*error=issue(e);return NO;}}
- (void)stop{[self cancelWork];_controller.stop();_prepare=nil;_initialViewportACK=nil;}
- (void)dealloc{gameuischeduler::processScheduler().cancel(_owner);}
@end
