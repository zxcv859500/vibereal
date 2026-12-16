// Real AppKit controls; run with native_properties_macos.py and the format9 QA host.
#import "../native/desktop/macos/LogicEditor.h"
#import "../native/desktop/macos/FunctionEditor.h"
#import "../native/desktop/macos/ActorRequirements.h"
@interface NSObject (PropertyQA)
- (void)edit:(id)sender;- (void)removeRequirements:(id)sender;- (void)addPropertyTarget:(id)sender;
@end
@interface VRClauseEditor:VRBehaviorWindow
- (instancetype)initWithValue:(NSDictionary *)value condition:(BOOL)condition scene:(NSDictionary *)scene levels:(NSArray *)levels variables:(NSArray *)variables signals:(NSArray *)signals event:(NSDictionary *)event catalog:(NSDictionary *)catalog;
@end
static void check(BOOL ok,const char *label){if(!ok){fprintf(stderr,"FAIL %s\n",label);exit(2);}}
static void pump(void){[[NSRunLoop currentRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:.025]];}
static void choose(NSPopUpButton *p,id value){NSInteger i=[p indexOfItemWithRepresentedObject:value];check(i>=0,"choice available");[p selectItemAtIndex:i];[p sendAction:p.action to:p.target];pump();}
static NSDictionary *actor(NSString *v){return @{@"kind":@"actor",@"actor":v};}
static NSDictionary *param(NSString *v){return @{@"kind":@"parameter",@"parameter":v};}
static NSDictionary *property(NSString *v,id target){return @{@"kind":@"property",@"property":v,@"target":target};}
static NSDictionary *op(NSString *v,NSArray *args){return @{@"kind":@"operation",@"op":v,@"args":args};}
static NSDictionary *call(NSString *f,id value,BOOL shared){NSMutableDictionary *a=[@{@"type":@"call",@"function":f,@"arguments":@[@{@"parameter":@"target",@"value":value}],@"result":@"level:mass"} mutableCopy];if(shared)a[@"scope"]=@"project";return a;}
static NSDictionary *rule(NSArray *actions){return @{@"id":@"start",@"name":@"속성 확인",@"event":@{@"type":@"start"},@"conditions":@[],@"actions":actions,@"once":@NO};}
static void screenshot(NSWindow *window,NSString *path){[window display];pump();NSTask *t=[NSTask new];t.executableURL=[NSURL fileURLWithPath:@"/usr/sbin/screencapture"];t.arguments=@[@"-x",@"-l",[@(window.windowNumber) description],path];if([t launchAndReturnError:nil])[t waitUntilExit];}
@interface Driver:NSObject<NSApplicationDelegate>
@property NSDictionary *state;@property NSString *output;@property NSWindow *parent;
@end
@implementation Driver
- (void)applicationDidFinishLaunching:(NSNotification *)note {self.parent=[[NSWindow alloc] initWithContentRect:NSMakeRect(60,40,880,850) styleMask:NSWindowStyleMaskTitled backing:NSBackingStoreBuffered defer:NO];[self.parent makeKeyAndOrderFront:nil];dispatch_async(dispatch_get_main_queue(),^{[self run];});}
- (void)run {
 NSDictionary *catalog=self.state[@"componentCatalog"],*scene=self.state[@"scene"],*legacy=scene[@"logic"];NSArray *levels=self.state[@"levels"];NSString *target=self.state[@"qaActor"],*error;
 check([catalog[@"version"] integerValue]>=5 && [catalog[@"expressions"][@"version"] integerValue]>=3,"catalog5 expressions3");
 check([catalog[@"expressions"][@"properties"] count]==59 && [catalog[@"expressions"][@"actorRequirements"] count]>=5,"59 properties and five requirements");
 NSMutableDictionary *synthetic=VRBehaviorCopy(scene);[synthetic[@"objects"] addObjectsFromArray:@[
  @{@"id":@"all",@"name":@"전체 기능",@"type":@"entity",@"components":@{@"render":@{},@"collider":@{},@"trigger":@{},@"controller":@{}}},
  @{@"id":@"bare",@"name":@"표시 없음",@"type":@"entity",@"components":@{}},
  @{@"id":@"tree",@"name":@"암시적 나무",@"type":@"tree"}]];
 NSDictionary *c=VRBehaviorContext(legacy,synthetic,catalog,nil,@{@"type":@"contactBegin",@"source":@"all"});
 for(NSDictionary *p in catalog[@"expressions"][@"properties"]) {
  check([VRExpressionType(property(p[@"id"],actor(@"all")),c,&error) isEqual:p[@"type"]],"all 59 property types validated");
  check((VRExpressionType(property(p[@"id"],actor(@"bare")),c,&error)==nil)==([p[@"requires"] length]>0),"static requirements enforced for all properties");
 }
 check([VRExpressionType(property(@"physics.mass",actor(@"tree")),c,&error) isEqual:@"number"],"implicit legacy tree has body");
 check(VRActorRequirementError(actor(@"tree"),c,@"",YES)!=nil,"implicit body does not imply legacy collision action");
 check(VRExpressionType(property(@"render.shape",actor(@"tree")),c,&error)==nil,"legacy mesh not explicit render component");
 check([VRExpressionType(property(@"controller.speed",@{@"kind":@"event",@"field":@"actor"}),c,&error) isEqual:@"number"],"event actor capabilities from event source");
 check(VRExpressionType(property(@"actor.name",@"all"),c,&error)==nil,"raw target forbidden");
 check(VRExpressionType(property(@"actor.name",@{@"kind":@"event",@"field":@"source"}),c,&error)==nil,"event source string is not actor");
 check(VRExpressionType(property(@"bad.path",actor(@"all")),c,&error)==nil,"closed property list");
 NSMutableDictionary *unknown=VRBehaviorCopy(property(@"actor.name",actor(@"all")));unknown[@"extra"]=@1;check(VRExpressionType(unknown,c,&error)==nil,"extra property field rejected");
 NSMutableDictionary *f=[@{@"id":@"mass",@"name":@"본체 질량 읽기",@"parameters":@[@{@"id":@"target",@"name":@"대상",@"type":@"actor",@"requires":@[@"collider"]}],@"locals":@[],@"returnType":@"number",@"actions":@[@{@"type":@"return",@"value":property(@"physics.mass",param(@"target"))}]} mutableCopy];
 NSDictionary *fc=VRBehaviorContext(legacy,synthetic,catalog,f,nil);
 check(VRBehaviorFunctionError(f,fc)==nil && VRActorRequirementError(param(@"target"),fc,@"body",YES)==nil,"collider requirement implies body and collision");
 for(NSString *required in VRActorRequirementIDs()) {
  NSMutableDictionary *copy=VRBehaviorCopy(f);copy[@"parameters"][0][@"requires"]=@[required];NSDictionary *ctx=VRBehaviorContext(legacy,synthetic,catalog,copy,nil);
  BOOL body=[@[@"body",@"collider",@"controller"] containsObject:required];
  check((VRActorRequirementError(param(@"target"),ctx,@"body",NO)==nil)==body,"body implication table");
  check((VRActorRequirementError(param(@"target"),ctx,@"",YES)==nil)==[@[@"collider",@"controller"] containsObject:required],"legacy collision implication table");
 }
 for(id invalid in @[(id)NSNull.null,@[],@[@"body",@"body"],@[@"missing"],@"body"]) {
  NSMutableDictionary *copy=VRBehaviorCopy(f);copy[@"parameters"][0][@"requires"]=invalid;
  check(VRBehaviorFunctionError(copy,VRBehaviorContext(legacy,synthetic,catalog,copy,nil))!=nil,"invalid requirement preserved and rejected");
 }
 NSMutableDictionary *forward=VRBehaviorCopy(f);forward[@"id"]=@"forward";forward[@"parameters"][0][@"requires"]=@[@"body"];
 NSMutableDictionary *lc=VRBehaviorCopy(legacy);lc[@"functions"]=@[f,forward];
 check(VRBehaviorActionError(call(@"mass",param(@"target"),NO),VRBehaviorContext(lc,synthetic,catalog,forward,nil))!=nil,"transitive call cannot weaken collider to body");
 NSDictionary *shared=VRBehaviorProjectContext(legacy,synthetic,catalog,f,nil,@[f],YES);
 check(VRExpressionType(property(@"physics.mass",param(@"target")),shared,&error)!=nil,"shared actor parameter property");
 check(VRExpressionType(property(@"physics.mass",actor(@"all")),shared,&error)==nil,"shared fixed actor forbidden");
 // Every target contributes one AST node and one level of nesting.
 id depth=property(@"physics.mass",actor(@"all"));for(int i=0;i<6;i++)depth=op(@"negate",@[depth]);
 check(VRExpressionType(depth,c,&error)!=nil,"depth8 including property target");depth=op(@"negate",@[depth]);check(VRExpressionType(depth,c,&error)==nil,"depth9 including property target rejected");
 id sixtyThree=@1;for(int i=0;i<5;i++)sixtyThree=op(@"add",@[sixtyThree,sixtyThree]);
 NSMutableDictionary *sixtyFour=VRBehaviorCopy(sixtyThree);NSMutableDictionary *leaf=sixtyFour;for(int i=0;i<4;i++)leaf=leaf[@"args"][0];leaf[@"args"][0]=property(@"physics.mass",actor(@"all"));
 check(VRExpressionType(sixtyFour,c,&error)!=nil,"64 nodes including target accepted");leaf[@"args"][1]=property(@"physics.mass",actor(@"all"));check(VRExpressionType(sixtyFour,c,&error)==nil,"65 nodes including targets rejected");
 // Real property tree edits retain the target, support nested target paths and cancel cleanly.
 NSDictionary *original=op(@"add",@[property(@"transform.world.position.x",actor(target)),@1]);
 VRExpressionEditor *tree=[[VRExpressionEditor alloc] initWithValue:original expectedType:@"number" context:VRBehaviorContext(legacy,scene,catalog,nil,@{@"type":@"start"})];
 [self.parent beginSheet:tree.window completionHandler:nil];pump();NSOutlineView *outline=[tree valueForKey:@"tree"];check(outline.numberOfRows==4,"target shown as child");
 [outline selectRowIndexes:[NSIndexSet indexSetWithIndex:1] byExtendingSelection:NO];pump();VRExpressionInput *input=[tree valueForKey:@"input"];
 choose([input valueForKey:@"choice"],@"physics.mass");check([[[tree draftWithError:&error] objectForKey:@"value"][@"args"][0][@"target"] isEqual:actor(target)],"property change retains actor AST");screenshot(tree.window,[self.output stringByAppendingString:@".property.png"]);
 [outline selectRowIndexes:[NSIndexSet indexSetWithIndex:2] byExtendingSelection:NO];pump();input=[tree valueForKey:@"input"];choose([input valueForKey:@"choice"],target);
 check([tree draftWithError:&error]!=nil,"nested property target replacement path works");screenshot(tree.window,[self.output stringByAppendingString:@".tree.png"]);[tree finish];pump();check([original[@"args"][0][@"property"] isEqual:@"transform.world.position.x"],"cancel preserves caller tree");
 tree=[[VRExpressionEditor alloc] initWithValue:@0 expectedType:@"number" context:c];[self.parent beginSheet:tree.window completionHandler:nil];pump();input=[tree valueForKey:@"input"];choose([input valueForKey:@"mode"],@"property");
 check([tree draftWithError:&error]==nil,"new property leaves actor unset");outline=[tree valueForKey:@"tree"];[outline selectRowIndexes:[NSIndexSet indexSetWithIndex:1] byExtendingSelection:NO];pump();choose([[tree valueForKey:@"input"] valueForKey:@"choice"],@"all");check([tree draftWithError:&error]!=nil,"explicit actor choice repairs new property");[tree finish];pump();
 NSDictionary *badProperty=property(@"future.unknown",actor(target));tree=[[VRExpressionEditor alloc] initWithValue:badProperty expectedType:@"number" context:c];check([tree draftWithError:&error]==nil && [[tree valueForKey:@"root"] isEqual:badProperty],"unknown AST retained for repair");[tree finish];
 tree=[[VRExpressionEditor alloc] initWithValue:@{@"kind":@"property",@"property":@"physics.mass"} expectedType:@"number" context:c];[self.parent beginSheet:tree.window completionHandler:nil];pump();check([tree draftWithError:&error]==nil,"missing target retained and blocked");[[tree valueForKey:@"input"] addPropertyTarget:nil];outline=[tree valueForKey:@"tree"];[outline selectRowIndexes:[NSIndexSet indexSetWithIndex:1] byExtendingSelection:NO];pump();choose([[tree valueForKey:@"input"] valueForKey:@"choice"],@"all");check([tree draftWithError:&error]!=nil,"explicit missing target repair");[tree finish];pump();
 NSDictionary *condition=@{@"variable":@"level:total",@"op":@"eq",@"value":property(@"physics.mass",@{@"kind":@"event",@"field":@"actor"})};
 VRClauseEditor *clause=[[VRClauseEditor alloc] initWithValue:condition condition:YES scene:scene levels:levels variables:legacy[@"variables"] signals:@[] event:@{@"type":@"contactBegin",@"source":target} catalog:catalog];
 check([[clause draftWithError:&error] isEqual:condition],"real condition form carries scene and event capabilities");[clause finish];
 clause=[[VRClauseEditor alloc] initWithValue:condition condition:YES scene:scene levels:levels variables:legacy[@"variables"] signals:@[] event:@{@"type":@"start"} catalog:catalog];
 check([clause draftWithError:&error]==nil && [[clause valueForKey:@"value"] isEqual:condition],"event change preserves property condition and blocks apply");[clause finish];
 // Actor requirements are edited through real checkboxes; unset is omitted.
 VRFunctionEditor *editor=[[VRFunctionEditor alloc] initWithFunction:f logic:legacy scene:scene levels:levels catalog:catalog];[self.parent beginSheet:editor.window completionHandler:nil];pump();[editor edit:nil];pump();VRBehaviorWindow *member=[editor valueForKey:@"child"];
 NSArray *checks=[member valueForKey:@"requirements"];check(checks.count==[catalog[@"expressions"][@"actorRequirements"] count],"catalog requirement checkboxes");check([[member draftWithError:&error] isEqual:f[@"parameters"][0]],"untouched actor signature preserves omitted collision flag");screenshot(member.window,[self.output stringByAppendingString:@".requirements.png"]);
 for(NSButton *button in checks)if(button.state==NSControlStateValueOn)[button performClick:nil];
 check(![member draftWithError:&error][@"requires"],"explicitly clearing all checks omits requires");
 for(NSButton *button in checks)if([button.identifier isEqual:@"actor-requires:controller"])[button performClick:nil];
 check([[member draftWithError:&error][@"requires"] isEqual:@[@"controller"]],"controller requirement saved through checkbox");
 VRBehaviorForm *form=[member valueForKey:@"form"];choose((id)[form controlForKey:@"type"],@"number");check([member draftWithError:&error]==nil,"actor to scalar preserves incompatible requirements");[member removeRequirements:nil];check([member draftWithError:&error]!=nil,"explicit constraint removal repairs scalar");[member finish];[editor finish];pump();
 NSMutableDictionary *invalid=VRBehaviorCopy(f);invalid[@"parameters"][0][@"requires"]=@[];editor=[[VRFunctionEditor alloc] initWithFunction:invalid logic:legacy scene:scene levels:levels catalog:catalog];[self.parent beginSheet:editor.window completionHandler:nil];pump();[editor edit:nil];pump();member=[editor valueForKey:@"child"];check([member draftWithError:&error]==nil && [[member valueForKey:@"value"][@"requires"] isEqual:@[]],"empty legacy requirement retained until explicit repair");[member removeRequirements:nil];check([member draftWithError:&error]!=nil,"invalid empty requirement explicitly removed");[member finish];[editor finish];pump();
 NSMutableDictionary *statusLogic=VRBehaviorCopy(legacy);statusLogic[@"version"]=@17;statusLogic[@"variables"]=@[@{@"id":@"route",@"name":@"route",@"scope":@"level",@"type":@"string",@"initial":@"idle"}];statusLogic[@"rules"]=@[rule(@[@{@"type":@"set",@"variable":@"level:route",@"value":property(@"navigation.status",actor(@"all"))}])];statusLogic=VRBehaviorCopy(VRBehaviorPromoteLogic(statusLogic));check([statusLogic[@"version"] isEqual:@18] && VRBehaviorLogicErrorInScene(statusLogic,catalog,synthetic)==nil,@"navigation status property promotes to behavior 18 and validates");
 // All value positions promote to 5; shared definitions do not promote the local caller.
 NSArray *actions=@[@{@"type":@"set",@"variable":@"level:total",@"value":property(@"physics.mass",actor(target))},@{@"type":@"emit",@"name":@"mass",@"payload":property(@"physics.mass",actor(target))},@{@"type":@"move",@"target":target,@"value":@[property(@"physics.mass",actor(target)),@0,@0]},@{@"type":@"visible",@"target":target,@"enabled":property(@"visible",actor(target))},@{@"type":@"message",@"text":property(@"actor.name",actor(target))},@{@"type":@"if",@"condition":property(@"visible",actor(target)),@"then":@[],@"else":@[]},@{@"type":@"return",@"value":property(@"physics.mass",actor(target))},@{@"type":@"call",@"function":@"x",@"arguments":@[@{@"parameter":@"value",@"value":property(@"physics.mass",actor(target))}]}];
 for(NSDictionary *a in actions){NSMutableDictionary *l=VRBehaviorCopy(legacy);l[@"rules"]=@[rule(@[a,call(@"mass",actor(target),YES)])];check([VRBehaviorPromoteLogic(l)[@"version"] isEqual:@5],"every action property position promotes without later downgrade");}
 lc=VRBehaviorCopy(legacy);NSMutableDictionary *conditionRule=VRBehaviorCopy(rule(@[]));conditionRule[@"conditions"]=@[@{@"variable":@"level:total",@"op":@"eq",@"value":property(@"physics.mass",actor(target))}];lc[@"rules"]=@[conditionRule];check([VRBehaviorPromoteLogic(lc)[@"version"] isEqual:@5],"condition property promotes");
 lc=VRBehaviorCopy(legacy);NSMutableDictionary *unused=VRBehaviorCopy(f);unused[@"actions"]=@[@{@"type":@"return",@"value":@0}];lc[@"functions"]=@[unused];check([VRBehaviorPromoteLogic(lc)[@"version"] isEqual:@5],"unused requires declaration promotes");
 for(int i=1;i<=5;i++){lc=VRBehaviorCopy(legacy);lc[@"version"]=@(i);check([VRBehaviorPromoteLogic(lc)[@"version"] isEqual:@(i)],"legacy or newer version never changed by no-op");}
 NSMutableDictionary *caller=VRBehaviorCopy(legacy);caller[@"rules"]=@[rule(@[call(@"mass",actor(target),YES)])];caller=VRBehaviorCopy(VRBehaviorPromoteLogic(caller));check([caller[@"version"] isEqual:@4] && VRBehaviorProjectError(caller,catalog,scene,@[f])==nil,"property-only project function leaves caller logic4");
 NSMutableDictionary *authored=VRBehaviorCopy(legacy);authored[@"functions"]=@[f];authored[@"rules"]=@[rule(@[@{@"type":@"move",@"target":target,@"value":@[@7,@0,@0]},@{@"type":@"set",@"variable":@"level:total",@"value":property(@"transform.world.position.x",actor(target))},call(@"mass",actor(target),NO),@{@"type":@"visible",@"target":target,@"enabled":op(@"not",@[property(@"visible",actor(target))])}])];authored=VRBehaviorCopy(VRBehaviorPromoteLogic(authored));check([authored[@"version"] isEqual:@5] && VRBehaviorLogicErrorInScene(authored,catalog,scene)==nil,"complete property logic valid");
 NSMutableDictionary *authoredScene=VRBehaviorCopy(scene);authoredScene[@"logic"]=authored;VRLogicEditor *manager=[[VRLogicEditor alloc] initWithScene:authoredScene levels:levels catalog:catalog];check([[manager draftWithError:&error] isEqual:authored],"whole logic property roundtrip");[manager showError:@"호스트 거절"];check([[manager draftWithError:&error] isEqual:authored],"rejected property draft retained");[manager finish];
 [[NSJSONSerialization dataWithJSONObject:@{@"logic":authored,@"function":f,@"sharedCaller":caller} options:NSJSONWritingPrettyPrinted error:nil] writeToFile:self.output atomically:YES];puts("PASS Mac 59 properties / static-transitive requirements / target tree / preserving forms / limits / minimal promotion");[NSApp terminate:nil];
}
@end
int main(int argc,const char **argv){@autoreleasepool{check(argc==3,"arguments");Driver *d=[Driver new];d.state=[NSJSONSerialization JSONObjectWithData:[NSData dataWithContentsOfFile:@(argv[1])] options:NSJSONReadingMutableContainers error:nil];d.output=@(argv[2]);[NSApplication sharedApplication];NSApp.delegate=d;[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];[NSApp run];}return 0;}
