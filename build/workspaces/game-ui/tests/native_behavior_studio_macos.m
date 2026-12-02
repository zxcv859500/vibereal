// Full Studio + real host/engine integration. Run with the Python companion.
#import "../native/desktop/macos/StudioInternal.h"
#import "../native/desktop/macos/ComponentEditor.h"
#import "../native/desktop/macos/LogicEditor.h"
#include <signal.h>
@interface Studio (BehaviorIntegration)
- (void)receive:(NSDictionary *)packet;
- (void)select:(NSString *)identifier;
- (void)apply:(id)sender;
- (void)play:(id)sender;
@end
@interface NSObject (BehaviorIntegrationForms)
- (void)addComponent:(id)sender;
- (void)selectComponent:(id)sender;
- (void)add:(id)sender;
- (void)eventChanged:(id)sender;
- (void)addAction:(id)sender;
@end
static void check(BOOL ok,const char *reason){if(!ok){fprintf(stderr,"FAIL %s\n",reason);exit(2);}}
static void pump(void){[[NSRunLoop currentRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:.12]];}
static void choose(NSPopUpButton *menu,id value){NSInteger i=[menu indexOfItemWithRepresentedObject:value];check(i>=0,"choice present");[menu selectItemAtIndex:i];[menu sendAction:menu.action to:menu.target];}
@interface IntegrationDriver : Studio
@end
@implementation IntegrationDriver {
    NSInteger _stage;
    NSString *_controllerID,*_triggerID;
    BOOL _pixels;
}
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    [super applicationDidFinishLaunching:note];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW,40*NSEC_PER_SEC),dispatch_get_main_queue(),^{
        fprintf(stderr,"FAIL behavior integration timeout at %ld\n",(long)self->_stage);exit(2);
    });
}
- (HostBridge *)host{return [self valueForKey:@"_host"];}
- (VRViewport *)viewport{return [self valueForKey:@"_viewport"];}
- (void)later:(void (^)(void))work {dispatch_after(dispatch_time(DISPATCH_TIME_NOW,.2*NSEC_PER_SEC),dispatch_get_main_queue(),work);}
- (NSEvent *)key:(NSEventType)type {
    return [NSEvent keyEventWithType:type location:NSZeroPoint modifierFlags:0 timestamp:0
        windowNumber:[[self valueForKey:@"window"] windowNumber] context:nil characters:@"e" charactersIgnoringModifiers:@"e" isARepeat:NO keyCode:14];
}
- (void)receive:(NSDictionary *)packet {
    [super receive:packet];
    NSString *type=packet[@"type"];
    if([type isEqual:@"notice"] && ![packet[@"pending"] boolValue]){
        fprintf(stderr,"NOTICE: %s\n",[packet[@"message"] UTF8String]);return;
    }
    if([type isEqual:@"frame"]) {
        if(_stage==7) {
            check([[self.viewport valueForKey:@"actor"] isEqual:_controllerID],"camera follows component controller");
            _stage=8;[self.viewport keyDown:[self key:NSEventTypeKeyDown]];
        } else if(_stage==8 && [packet[@"frame"][@"status"][@"message"] isEqual:@"Mac E 연결 확인"]) {
            [self.viewport keyUp:[self key:NSEventTypeKeyUp]];_stage=9;[self.host send:@{@"type":@"stop"}];
        }
        return;
    }
    if(![type isEqual:@"state"])return;
    NSDictionary *scene=packet[@"scene"],*controller,*trigger;
    for(NSDictionary *o in scene[@"objects"]) {
        if(o[@"components"][@"controller"])controller=o;
        else if([o[@"type"] isEqual:@"entity"])trigger=o;
    }
    if(_stage==0 && packet[@"componentCatalog"]) {
        _stage=1;[self convertPlayer:nil];
    } else if(_stage==1 && controller) {
        _controllerID=controller[@"id"];_stage=2;
        [self later:^{
            [self select:self->_controllerID];[self editComponents:nil];
            VRComponentEditor *editor=[self valueForKey:@"behaviorEditor"];
            choose([editor valueForKey:@"installed"],@"controller");
            VRBehaviorForm *form=[editor valueForKey:@"form"];[[form controlForKey:@"speed"] setStringValue:@"6"];
            [editor applyDraft:nil];
        }];
    } else if(_stage==2 && [controller[@"components"][@"controller"][@"speed"] doubleValue]==6) {
        _stage=3;[self later:^{[self addEntity:nil];}];
    } else if(_stage==3 && trigger) {
        _triggerID=trigger[@"id"];_stage=4;
        [self later:^{
            [self select:self->_triggerID];[self editComponents:nil];
            VRComponentEditor *editor=[self valueForKey:@"behaviorEditor"];
            NSPopUpButton *available=[editor valueForKey:@"available"];
            [available selectItemAtIndex:[available indexOfItemWithRepresentedObject:@"trigger"]];[editor addComponent:nil];
            NSArray *axes=(id)[(VRBehaviorForm *)[editor valueForKey:@"form"] controlForKey:@"size"];
            for(NSTextField *axis in axes)axis.stringValue=@"20";
            [editor applyDraft:nil];
        }];
    } else if(_stage==4 && trigger[@"components"][@"trigger"]) {
        _stage=5;
        [self later:^{
            [self select:@""];
            NSDictionary *fields=[self valueForKey:@"fields"];
            check([[fields[@"speed"] stringValue] doubleValue]==6,"world speed uses component controller");
            choose(fields[@"mode"],@"custom");[self apply:nil];
        }];
    } else if(_stage==5 && [scene[@"rules"][@"mode"] isEqual:@"custom"]) {
        _stage=6;
        self.viewport.probeScene=YES;
        __weak IntegrationDriver *weak=self;
        self.viewport.probe=^(BOOL drawn){check(drawn,"rendered component scene pixels");IntegrationDriver *driver=weak;if(driver)driver->_pixels=YES;};
        [self later:^{
            [self editLogic:nil];VRLogicEditor *logic=[self valueForKey:@"behaviorEditor"];
            NSSegmentedControl *tabs=[logic valueForKey:@"tabs"];tabs.selectedSegment=1;[tabs sendAction:tabs.action to:tabs.target];
            [logic add:nil];pump();VRBehaviorWindow *rule=[logic valueForKey:@"child"];
            choose([rule valueForKey:@"event"],@"interact");
            choose((id)[(VRBehaviorForm *)[rule valueForKey:@"eventForm"] controlForKey:@"source"],self->_triggerID);
            [rule addAction:nil];pump();id actionTree=[rule valueForKey:@"actionTree"];VRBehaviorWindow *action=actionTree?[actionTree valueForKey:@"child"]:[rule valueForKey:@"child"];
            check(action!=nil,"action tree editor opened");
            [[(VRBehaviorForm *)[action valueForKey:@"form"] controlForKey:@"text"] setStringValue:@"Mac E 연결 확인"];
            NSString *issue;check([action draftWithError:&issue]!=nil,"action draft valid");[action applyDraft:nil];pump();check([rule draftWithError:&issue]!=nil,"rule draft valid");[rule applyDraft:nil];pump();check([logic draftWithError:&issue]!=nil,"logic draft valid");[logic applyDraft:nil];
        }];
    } else if(_stage==6 && [scene[@"logic"][@"rules"] count]) {
        _stage=7;[self later:^{[self play:nil];}];
    } else if(_stage==9 && ![packet[@"playing"] boolValue]) {
        check(_pixels,"GPU pixel probe completed");_stage=10;
        [self later:^{
            [self editLogic:nil];
            NSMutableDictionary *changed=[trigger mutableCopy];changed[@"name"]=@"외부에서 바뀐 이름";
            [self.host send:@{@"type":@"update",@"object":changed}];
        }];
    } else if(_stage==10 && [trigger[@"name"] isEqual:@"외부에서 바뀐 이름"]) {
        _stage=11;VRBehaviorWindow *editor=[self valueForKey:@"behaviorEditor"];
        [editor applyDraft:nil];check(!editor.pending && !editor.submittedValue,"stale scene draft was not submitted");
        [editor finish];
        fprintf(stderr,"PASS Studio component/logic entries, host acknowledgment, controller speed/camera, GPU pixels, KeyE engine interaction, stop and stale-state protection (%s)\n",self.viewport.backend.UTF8String);
        [self.host send:@{@"type":@"quit"}];
    }
}
@end
int main(int argc,char **argv) {
    @autoreleasepool {
        signal(SIGPIPE,SIG_IGN);
        NSApplication *app=NSApplication.sharedApplication;[app setActivationPolicy:NSApplicationActivationPolicyRegular];
        __attribute__((objc_precise_lifetime)) IntegrationDriver *driver=[[IntegrationDriver alloc] initWithBackend:argc>1?@(argv[1]):@"metal" smoke:NO];
        app.delegate=driver;[app run];
    }return 0;
}
