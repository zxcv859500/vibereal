// Actual AppKit controls; run with native_functions_macos.py against the format-7 QA host.
#import "../native/desktop/macos/LogicEditor.h"
#import "../native/desktop/macos/FunctionEditor.h"
@interface NSObject (FunctionQA)
- (void)add:(id)sender;- (void)edit:(id)sender;- (void)remove:(id)sender;
- (void)addArgument:(id)sender;- (void)removeArgument:(id)sender;
- (void)removeReturnValue:(id)sender;
@end
static void check(BOOL value,const char *message){if(!value){fprintf(stderr,"FAIL %s\n",message);exit(2);}}
static void pump(void){[[NSRunLoop currentRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:.025]];}
static void choose(NSPopUpButton *menu,id value){NSInteger i=[menu indexOfItemWithRepresentedObject:value];check(i>=0,"choice exists");[menu selectItemAtIndex:i];[menu sendAction:menu.action to:menu.target];pump();}
static NSDictionary *param(NSString *name){return @{@"kind":@"parameter",@"parameter":name};}
static NSDictionary *var(NSString *name){return @{@"kind":@"variable",@"variable":name};}
static NSDictionary *op(NSString *name,NSArray *args){return @{@"kind":@"operation",@"op":name,@"args":args};}
static void apply(VRBehaviorWindow *w){NSString *error;check([w draftWithError:&error]!=nil,[[NSString stringWithFormat:@"draft valid: %@",error] UTF8String]);[w applyDraft:nil];pump();}
static void screenshot(NSWindow *window,NSString *path){[window display];pump();NSTask *task=[NSTask new];task.executableURL=[NSURL fileURLWithPath:@"/usr/sbin/screencapture"];task.arguments=@[@"-x",@"-l",[@(window.windowNumber) description],path];if([task launchAndReturnError:nil])[task waitUntilExit];}
@interface Driver:NSObject<NSApplicationDelegate>
@property NSDictionary *state;@property NSString *output;@property NSWindow *parent;
@end
@implementation Driver
- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    self.parent=[[NSWindow alloc] initWithContentRect:NSMakeRect(80,40,880,850) styleMask:NSWindowStyleMaskTitled backing:NSBackingStoreBuffered defer:NO];[self.parent makeKeyAndOrderFront:nil];dispatch_async(dispatch_get_main_queue(),^{[self run];});
}
- (void)run {
    NSDictionary *scene=self.state[@"scene"],*catalog=self.state[@"componentCatalog"];NSArray *levels=self.state[@"levels"];
    check([catalog[@"version"] integerValue]>=3,"function catalog actual host");check([catalog[@"expressions"][@"version"] integerValue]>=2,"expressions2 metadata");
    NSMutableDictionary *logic=VRBehaviorCopy(scene[@"logic"]);NSString *door1=self.state[@"qaDoors"][0],*door2=self.state[@"qaDoors"][1];
    NSDictionary *helper=@{@"id":@"increment",@"name":@"한 칸 더",@"parameters":@[@{@"id":@"number",@"name":@"숫자",@"type":@"number"}],@"locals":@[],@"returnType":@"number",@"actions":@[@{@"type":@"return",@"value":op(@"add",@[param(@"number"),@1])}]};
    NSDictionary *function=@{@"id":@"door",@"name":@"문 작동",@"parameters":@[@{@"id":@"target",@"name":@"문",@"type":@"actor",@"requiresCollision":@YES},@{@"id":@"angle",@"name":@"회전각",@"type":@"number"},@{@"id":@"show",@"name":@"표시",@"type":@"boolean"},@{@"id":@"message",@"name":@"문구",@"type":@"string"}],@"locals":@[@{@"id":@"current",@"name":@"현재값",@"type":@"number",@"initial":@0}],@"returnType":@"number",@"actions":@[
        @{@"type":@"set",@"variable":@"local:current",@"value":param(@"angle")},
        @{@"type":@"if",@"condition":param(@"show"),@"then":@[@{@"type":@"rotate",@"target":param(@"target"),@"value":@[@0,var(@"local:current"),@0]},@{@"type":@"visible",@"target":param(@"target"),@"enabled":param(@"show")}],@"else":@[@{@"type":@"visible",@"target":param(@"target"),@"enabled":@NO}]},
        @{@"type":@"collision",@"target":param(@"target"),@"enabled":op(@"not",@[param(@"show")])},
        @{@"type":@"message",@"text":param(@"message")},
        @{@"type":@"call",@"function":@"increment",@"arguments":@[@{@"parameter":@"number",@"value":var(@"local:current")}],@"result":@"local:current"},
        @{@"type":@"return",@"value":var(@"local:current")} ]};
    logic[@"functions"]=@[helper,function];logic[@"signals"]=@[];
    NSDictionary *context=VRBehaviorContext(logic,scene,catalog,function,nil);NSString *error;
    check([VRExpressionType(param(@"target"),context,&error) isEqual:@"actor"],"actor parameter type");
    check(VRExpressionType(@{@"kind":@"event",@"field":@"type"},context,&error)==nil,"function event forbidden");
    check(VRExpressionType(op(@"eq",@[param(@"target"),param(@"target")]),context,&error)==nil,"actor not scalar equality");
    check(VRExpressionType(var(@"local:current"),VRBehaviorContext(logic,scene,catalog,nil,nil),&error)==nil,"locals unavailable outside function");
    check(VRBehaviorFunctionError(function,context)==nil,"typed function valid");
    NSMutableDictionary *bad=VRBehaviorCopy(function);bad[@"actions"]=@[@{@"type":@"message",@"text":@"끝"}];check(VRBehaviorFunctionError(bad,VRBehaviorContext(logic,scene,catalog,bad,nil))!=nil,"missing return rejected");
    bad[@"actions"]=@[@{@"type":@"if",@"condition":@YES,@"then":@[@{@"type":@"return",@"value":@1}],@"else":@[]}];check(VRBehaviorFunctionError(bad,VRBehaviorContext(logic,scene,catalog,bad,nil))!=nil,"one return branch insufficient");
    bad[@"actions"]=@[@{@"type":@"if",@"condition":@YES,@"then":@[@{@"type":@"return",@"value":@1}],@"else":@[@{@"type":@"win",@"text":@"완료"}]}];check(VRBehaviorFunctionError(bad,VRBehaviorContext(logic,scene,catalog,bad,nil))==nil,"terminal game path accepted");
    bad=VRBehaviorCopy(function);[bad[@"parameters"][0] removeObjectForKey:@"requiresCollision"];check(VRBehaviorFunctionError(bad,VRBehaviorContext(logic,scene,catalog,bad,nil))!=nil,"collision parameter constraint required");
    check(VRBehaviorActionError(@{@"type":@"return",@"value":@1},VRBehaviorContext(logic,scene,catalog,nil,nil))!=nil,"return outside function rejected");
    NSDictionary *eventContext=VRBehaviorContext(logic,scene,catalog,nil,@{@"type":@"contactBegin",@"source":door1});check([VRExpressionType(@{@"kind":@"event",@"field":@"actor"},eventContext,&error) isEqual:@"actor"],"event actor available");
    NSString *longText=[@"가" stringByPaddingToLength:240 withString:@"가" startingAtIndex:0];
    VRActionProperties *action=[[VRActionProperties alloc] initWithAction:@{@"type":@"message",@"text":longText} context:context levels:levels];check([[[action draftWithError:&error] objectForKey:@"text"] isEqual:longText],"legacy 240 raw text retained");
    check(VRBehaviorActionError(@{@"type":@"message",@"text":@{@"kind":@"literal",@"value":longText}},context)!=nil,"wrapped computed text160 enforced");
    NSDictionary *rawMove=@{@"type":@"move",@"target":door1,@"value":@[@2,@0,@3]};action=[[VRActionProperties alloc] initWithAction:rawMove context:context levels:levels];check([[action draftWithError:&error] isEqual:rawMove],"old raw XYZ and string target exact round trip");
    NSDictionary *astRotate=@{@"type":@"rotate",@"target":@{@"kind":@"actor",@"actor":door1},@"value":@[@0,param(@"angle"),@0]};action=[[VRActionProperties alloc] initWithAction:astRotate context:context levels:levels];check([[action draftWithError:&error] isEqual:astRotate],"actor AST target and axis AST round trip");
    [self.parent beginSheet:action.window completionHandler:nil];pump();screenshot(action.window,[self.output stringByAppendingString:@".axes.png"]);[action finish];pump();
    VRFunctionEditor *editor=[[VRFunctionEditor alloc] initWithFunction:function logic:logic scene:scene levels:levels catalog:catalog];[self.parent beginSheet:editor.window completionHandler:nil];pump();
    check([[editor draftWithError:&error] isEqual:function],"function untouched exact round trip");
    VRBehaviorForm *identity=[editor valueForKey:@"identity"];
    NSMutableString *unicodeName=[NSMutableString string];for(int i=0;i<80;i++)[unicodeName appendString:@"🌟"];
    [identity controlForKey:@"name"].stringValue=unicodeName;check([editor draftWithError:&error]!=nil,"80 supplementary Unicode name codepoints accepted");
    [identity controlForKey:@"name"].stringValue=[unicodeName stringByAppendingString:@"🌟"];check([editor draftWithError:&error]==nil,"81 name codepoints rejected");
    [identity controlForKey:@"name"].stringValue=@"재사용 문 함수";
    NSDictionary *renamed=[editor draftWithError:&error];check([renamed[@"id"] isEqual:@"door"] && [renamed[@"actions"] isEqual:function[@"actions"]],"rename retains stable references");
    VRActionTree *tree=[editor valueForKey:@"actions"];NSOutlineView *outline=[tree valueForKey:@"tree"];check(outline.numberOfRows>10,"nested branches shown in common outline");
    screenshot(editor.window,[self.output stringByAppendingString:@".function.png"]);
    // Add and cancel inside a branch: authored function remains unchanged.
    [outline selectRowIndexes:[NSIndexSet indexSetWithIndex:3] byExtendingSelection:NO];[tree addAction:nil];pump();VRBehaviorWindow *treeChild=[tree valueForKey:@"child"];[treeChild finish];pump();check([tree.actions isEqual:function[@"actions"]],"branch child cancellation preserves entire tree");
    // Edit one actor parameter into a number, retaining its incompatible collision property.
    NSPopUpButton *members=[editor valueForKey:@"members"];[members selectItemAtIndex:0];[editor edit:nil];pump();VRBehaviorWindow *member=[editor valueForKey:@"child"];VRBehaviorForm *memberForm=[member valueForKey:@"form"];choose((id)[memberForm controlForKey:@"type"],@"number");check([member draftWithError:&error]==nil,"incompatible parameter constraint retained and blocked");[member finish];pump();
    [editor finish];pump();
    // Calls preserve values and obsolete mappings on target change, and expose explicit removal.
    NSDictionary *call=@{@"type":@"call",@"function":@"increment",@"arguments":@[@{@"parameter":@"number",@"value":@37}],@"result":@"level:total"};
    action=[[VRActionProperties alloc] initWithAction:call context:context levels:levels];check([[action draftWithError:&error] isEqual:call],"call round trip and result destination");
    [self.parent beginSheet:action.window completionHandler:nil];choose([action valueForKey:@"function"],@"door");check([action draftWithError:&error]==nil,"callee change keeps obsolete binding and blocks");
    NSArray *retained=[action valueForKey:@"arguments"];check(retained.count==1 && [retained[0][@"value"] isEqual:@37],"no silent argument reset or missing default fill");screenshot(action.window,[self.output stringByAppendingString:@".call-invalid.png"]);[action finish];pump();
    NSMutableArray *calls=[NSMutableArray array];for(NSString *door in @[door1,door2])[calls addObject:@{@"type":@"call",@"function":@"door",@"arguments":@[@{@"parameter":@"target",@"value":@{@"kind":@"actor",@"actor":door}},@{@"parameter":@"angle",@"value":@37},@{@"parameter":@"show",@"value":@YES},@{@"parameter":@"message",@"value":@"문 열림"}],@"result":@"level:total"}];
    logic[@"rules"]=@[@{@"id":@"open",@"name":@"두 문 열기",@"event":@{@"type":@"start"},@"conditions":@[],@"actions":calls,@"once":@NO}];logic=VRBehaviorCopy(VRBehaviorPromoteLogic(logic));check([logic[@"version"] isEqual:@3],"new functions promote logic3");check(VRBehaviorLogicErrorInScene(logic,catalog,scene)==nil,"authored full logic valid");
    NSMutableDictionary *editedScene=[scene mutableCopy];editedScene[@"logic"]=logic;VRLogicEditor *manager=[[VRLogicEditor alloc] initWithScene:editedScene levels:levels catalog:catalog];[self.parent beginSheet:manager.window completionHandler:nil];pump();check([[manager draftWithError:&error] isEqual:logic],"whole logic unchanged reopened");
    [manager showError:@"실제 호스트 거절을 흉내 낸 안내"];check([[manager draftWithError:&error] isEqual:logic],"host error retains complete functions and AST");[manager finish];pump();
    NSDictionary *legacy=scene[@"logic"];manager=[[VRLogicEditor alloc] initWithScene:scene levels:levels catalog:catalog];NSSegmentedControl *tabs=[manager valueForKey:@"tabs"];tabs.selectedSegment=3;[tabs sendAction:tabs.action to:tabs.target];check([[manager draftWithError:&error] isEqual:legacy],"visiting functions tab preserves logic1 exactly");
    // Author a new definition entirely through the function/member/body controls.
    [self.parent beginSheet:manager.window completionHandler:nil];pump();[manager add:nil];pump();VRFunctionEditor *created=[manager valueForKey:@"child"];
    [created add:nil];pump();VRBehaviorWindow *newMember=[created valueForKey:@"child"];VRBehaviorForm *newForm=[newMember valueForKey:@"form"];[newForm controlForKey:@"name"].stringValue=@"계산 입력";apply(newMember);
    NSSegmentedControl *memberTabs=[created valueForKey:@"tabs"];memberTabs.selectedSegment=1;[memberTabs sendAction:memberTabs.action to:memberTabs.target];[created add:nil];pump();newMember=[created valueForKey:@"child"];apply(newMember);
    VRActionTree *newTree=[created valueForKey:@"actions"];[newTree addAction:nil];pump();apply([newTree valueForKey:@"child"]);apply(created);
    NSDictionary *newLogic=[manager draftWithError:&error];check([newLogic[@"version"] isEqual:@3] && [newLogic[@"functions"] count]==1 && [newLogic[@"functions"][0][@"parameters"] count]==1 && [newLogic[@"functions"][0][@"locals"] count]==1,"function parameters local and body authored with controls");[manager remove:nil];check([[manager draftWithError:&error] isEqual:legacy],"add then remove function preserves original logic1");[manager finish];pump();
    NSMutableDictionary *bounds=VRBehaviorCopy(function);NSMutableArray *many=[NSMutableArray array];for(int i=0;i<33;i++)[many addObject:@{@"type":@"message",@"text":@"x"}];bounds[@"actions"]=many;check(VRBehaviorFunctionError(bounds,VRBehaviorContext(logic,scene,catalog,bounds,nil))!=nil,"top block count33 rejected");
    id deep=@{@"type":@"return",@"value":@1};for(int i=0;i<8;i++)deep=@{@"type":@"if",@"condition":@YES,@"then":@[deep],@"else":@[]};bounds[@"actions"]=@[deep];check(VRBehaviorFunctionError(bounds,VRBehaviorContext(logic,scene,catalog,bounds,nil))!=nil,"block depth9 rejected");
    NSMutableDictionary *bounded=VRBehaviorCopy(helper);bounded[@"returnType"]=@"void";bounded[@"parameters"]=@[];bounded[@"actions"]=@[@{@"type":@"message",@"text":@"ok"}];
    NSMutableArray *parameters=[NSMutableArray array],*locals=[NSMutableArray array];for(int i=0;i<8;i++){NSString *identifier=[NSString stringWithFormat:@"n%d",i];[parameters addObject:@{@"id":identifier,@"name":identifier,@"type":@"number"}];[locals addObject:@{@"id":identifier,@"name":identifier,@"type":@"number",@"initial":@0}];}
    bounded[@"parameters"]=parameters;bounded[@"locals"]=locals;check(VRBehaviorFunctionError(bounded,VRBehaviorContext(logic,scene,catalog,bounded,nil))==nil,"eight params and eight locals accepted in independent namespaces");
    [parameters addObject:@{@"id":@"n8",@"name":@"n8",@"type":@"number"}];check(VRBehaviorFunctionError(bounded,VRBehaviorContext(logic,scene,catalog,bounded,nil))!=nil,"ninth parameter rejected");[parameters removeLastObject];
    [locals addObject:@{@"id":@"n8",@"name":@"n8",@"type":@"number",@"initial":@0}];check(VRBehaviorFunctionError(bounded,VRBehaviorContext(logic,scene,catalog,bounded,nil))!=nil,"ninth local rejected");[locals removeLastObject];
    NSMutableArray *branches=[NSMutableArray array];for(int i=0;i<4;i++){NSMutableArray *items=[NSMutableArray array];for(int j=0;j<31;j++)[items addObject:@{@"type":@"message",@"text":@"ok"}];[branches addObject:[@{@"type":@"if",@"condition":@YES,@"then":items,@"else":@[]} mutableCopy]];}
    bounded[@"actions"]=branches;check(VRBehaviorFunctionError(bounded,VRBehaviorContext(logic,scene,catalog,bounded,nil))==nil,"128 action nodes accepted");[branches[0][@"then"] addObject:@{@"type":@"message",@"text":@"overflow"}];check(VRBehaviorFunctionError(bounded,VRBehaviorContext(logic,scene,catalog,bounded,nil))!=nil,"129 action nodes rejected");
    deep=@{@"type":@"message",@"text":@"leaf"};for(int i=0;i<7;i++)deep=@{@"type":@"if",@"condition":@YES,@"then":@[deep],@"else":@[]};bounded[@"actions"]=@[deep];check(VRBehaviorFunctionError(bounded,VRBehaviorContext(logic,scene,catalog,bounded,nil))==nil,"block depth8 accepted");
    NSMutableArray *definitions=[NSMutableArray array];for(int i=0;i<32;i++){NSMutableDictionary *f=VRBehaviorCopy(bounded);f[@"id"]=[NSString stringWithFormat:@"function%d",i];[definitions addObject:f];}NSMutableDictionary *limitsLogic=VRBehaviorCopy(legacy);limitsLogic[@"functions"]=definitions;check(VRBehaviorLogicErrorInScene(limitsLogic,catalog,scene)==nil,"32 functions accepted");NSMutableDictionary *extra=VRBehaviorCopy(bounded);extra[@"id"]=@"extra";[definitions addObject:extra];check(VRBehaviorLogicErrorInScene(limitsLogic,catalog,scene)!=nil,"33 functions rejected");
    NSMutableDictionary *logic2=VRBehaviorCopy(legacy);logic2[@"version"]=@2;logic2[@"signals"]=@[];logic2[@"functions"]=@[];check([VRBehaviorPromoteLogic(logic2)[@"version"] isEqual:@2] && !VRBehaviorPromoteLogic(logic2)[@"functions"],"empty functions do not promote logic2");
    NSData *json=[NSJSONSerialization dataWithJSONObject:@{@"logic":logic} options:NSJSONWritingPrettyPrinted error:nil];[json writeToFile:self.output atomically:YES];puts("PASS AppKit functions/typed actors/locals/action tree/call preservation/legacy formats");[NSApp terminate:nil];
}
@end
int main(int argc,const char **argv){@autoreleasepool{check(argc==3,"arguments");Driver *driver=[Driver new];driver.state=[NSJSONSerialization JSONObjectWithData:[NSData dataWithContentsOfFile:@(argv[1])] options:NSJSONReadingMutableContainers error:nil];driver.output=@(argv[2]);[NSApplication sharedApplication];NSApp.delegate=driver;[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];[NSApp run];}return 0;}
