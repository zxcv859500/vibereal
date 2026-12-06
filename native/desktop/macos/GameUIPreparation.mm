#import "GameUIPreparation.h"
#import "GameUIRaster.h"
BOOL VRPrepareGameUI(gameuischeduler::Ticket ticket,NSArray *projections,NSArray *images,uint32_t width,uint32_t height,BOOL borrowed,
    void (^completion)(std::shared_ptr<VRGameUIPrepared>,NSString *)) {
    try {
    auto lease=gameuischeduler::processScheduler().begin(ticket);if(!lease)return NO;
    auto bundle=std::make_shared<VRGameUIPrepared>();bundle->admission=std::move(lease);
    static dispatch_queue_t queue;static dispatch_once_t once;
    dispatch_once(&once,^{queue=dispatch_queue_create("vibereal.game-ui.preparation",DISPATCH_QUEUE_SERIAL);});
    NSData *font=VRGameUIFontData();
    dispatch_async(queue,^{@autoreleasepool {
        NSString *issue=nil;
        try {
            auto cancelled=[&]{return bundle->admission.cancelled();};
            if(cancelled())throw std::runtime_error("UI preparation cancelled");
            bundle->plan=std::make_shared<gameuipaint::Plan>(gameuipaint::prepareScreens(VRGameUIJSON(projections),VRGameUIJSON(images),width,height));
            bundle->pixels=VRGameUIRasterize(*bundle->plan,font,cancelled);
            if(borrowed){bundle->renderResources=std::make_unique<VRGameUIRenderResources>(std::move(*bundle->plan),std::move(bundle->pixels),std::move(bundle->admission));bundle->plan.reset();}
        }catch(const std::exception &e){issue=[NSString stringWithUTF8String:e.what()]?:@"UI 준비 실패";}
        dispatch_async(dispatch_get_main_queue(),^{completion(bundle,issue);});
    }});
    return YES;
    }catch(const std::exception &e){
        NSString *issue=[NSString stringWithUTF8String:e.what()]?:@"UI 준비 메모리를 확보하지 못했습니다.";
        dispatch_async(dispatch_get_main_queue(),^{completion(nullptr,issue);});
        return YES;
    }
}
