// Actual AppKit controls and AST round trips. Run through native_expressions_macos.py.
#import "../native/desktop/macos/LogicEditor.h"
#import "../native/desktop/macos/ExpressionEditor.h"
@interface NSObject (ExpressionQA)
- (void)add:(id)sender;
- (void)edit:(id)sender;
- (void)remove:(id)sender;
- (void)addCondition:(id)sender;
- (void)addAction:(id)sender;
- (void)eventChanged:(id)sender;
- (void)editExpression:(id)sender;
@end
static void check(BOOL value,const char *message){if(!value){fprintf(stderr,"FAIL %s\n",message);exit(2);}}
static void pump(void){[[NSRunLoop currentRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:.04]];}
static VRBehaviorForm *form(id window){return [window valueForKey:@"form"];}
static void choose(NSPopUpButton *menu,id value){NSInteger index=[menu indexOfItemWithRepresentedObject:value];check(index>=0,"choice exists");[menu selectItemAtIndex:index];[menu sendAction:menu.action to:menu.target];pump();}
static void fieldChoice(VRBehaviorForm *form,NSString *key,id value){choose((id)[form controlForKey:key],value);}
static void text(VRBehaviorForm *form,NSString *key,NSString *value){[form controlForKey:key].stringValue=value;}
static VRBehaviorWindow *activeChild(id window){
    @try {id tree=[window valueForKey:@"actionTree"];VRBehaviorWindow *action=[tree valueForKey:@"child"];if(action.window.sheetParent)return action;}@catch(NSException *e){}
    return [window valueForKey:@"child"];
}
static VRBehaviorWindow *child(id window){return activeChild(window);}
static VRExpressionInput *input(id window,NSString *key){return [form(window) expressionForKey:key];}
static void mode(VRExpressionInput *input,NSString *kind){choose([input valueForKey:@"mode"],kind);}
static void reference(VRExpressionInput *input,NSString *reference){choose([input valueForKey:@"choice"],reference);}
static void apply(VRBehaviorWindow *window){NSString *error;check([window draftWithError:&error]!=nil,[[NSString stringWithFormat:@"draft valid: %@",error] UTF8String]);[window applyDraft:nil];pump();}
static NSDictionary *op(NSString *name,NSArray *args){return @{@"kind":@"operation",@"op":name,@"args":args};}
static NSDictionary *event(NSString *field){return @{@"kind":@"event",@"field":field};}
static NSDictionary *variable(NSString *name){return @{@"kind":@"variable",@"variable":name};}
static BOOL containsLabel(NSView *view,NSString *text){if([view isKindOfClass:NSTextField.class] && [[(NSTextField *)view stringValue] containsString:text])return YES;for(NSView *child in view.subviews)if(containsLabel(child,text))return YES;return NO;}
static void screenshot(NSWindow *window,NSString *path){[window display];pump();NSTask *task=[NSTask new];task.executableURL=[NSURL fileURLWithPath:@"/usr/sbin/screencapture"];task.arguments=@[@"-x",@"-l",[@(window.windowNumber) description],path];if([task launchAndReturnError:nil])[task waitUntilExit];}
@interface Driver:NSObject<NSApplicationDelegate>
@property NSDictionary *state;
@property NSString *output;
@property NSWindow *parent;
@end
@implementation Driver
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    self.parent=[[NSWindow alloc] initWithContentRect:NSMakeRect(60,60,860,760) styleMask:NSWindowStyleMaskTitled backing:NSBackingStoreBuffered defer:NO];
    [self.parent makeKeyAndOrderFront:nil];dispatch_async(dispatch_get_main_queue(),^{[self run];});
}
- (void)run {
    NSDictionary *catalog=self.state[@"componentCatalog"],*scene=self.state[@"scene"];NSArray *levels=self.state[@"levels"];
    check([catalog[@"version"] integerValue]>=2,"current catalog expressions supported");
    NSMutableArray *variables=[scene[@"logic"][@"variables"] mutableCopy];
    [variables addObject:@{@"id":@"target",@"name":@"대상 액터",@"scope":@"level",@"type":@"actor",@"initial":NSNull.null}];
    [variables addObjectsFromArray:@[
        @{@"id":@"array",@"name":@"배열",@"scope":@"level",@"type":@"array",@"typeSchema":@{@"version":@1,@"root":@{@"kind":@"array",@"items":@{@"kind":@"number"}}},@"initial":@[@2]},
        @{@"id":@"map",@"name":@"맵",@"scope":@"level",@"type":@"map",@"typeSchema":@{@"version":@1,@"root":@{@"kind":@"map",@"values":@{@"kind":@"number"}}},@"initial":@{@"key":@2}}
    ]];
    NSDictionary *context=@{@"catalog":catalog,@"variables":variables,@"signals":@[@{@"name":@"damage",@"type":@"number"}],@"event":@{@"type":@"change",@"variable":@"level:health"}};
    NSString *error;
    for(NSDictionary *descriptor in catalog[@"expressions"][@"operators"]) {
        NSMutableArray *args=[NSMutableArray array];for(NSString *type in descriptor[@"inputs"])[args addObject:[type isEqual:@"actor"]?ref(@"level:target"):[type isEqual:@"collection"]||[type isEqual:@"array"]?ref(@"level:array"):[type isEqual:@"map"]?ref(@"level:map"):[type isEqual:@"collectionKey"]?@0:[type isEqual:@"boolean"]?@YES:[type isEqual:@"string"]?@"a":@2];
        check([VRExpressionType(op(descriptor[@"id"],args),context,&error) isEqual:descriptor[@"result"]],"all catalog operation signatures accepted");
        if([descriptor[@"id"] isEqual:@"hypot"])check([descriptor[@"minimumVersion"] isEqual:@16],"hypot promotes behavior to version 16");
    }
    check([catalog[@"expressions"][@"operators"] count]==32,"thirty-two operations");
    check(VRExpressionType(event(@"payload"),context,&error)==nil,"unavailable event field rejected");
    id depth=@1;for(int i=0;i<8;i++)depth=op(@"negate",@[depth]);check(VRExpressionType(depth,context,&error)==nil,"depth nine rejected");
    id nodes=@1;for(int i=0;i<6;i++)nodes=op(@"add",@[nodes,nodes]);check(VRExpressionType(nodes,context,&error)==nil,"node count above 64 rejected");
    check(VRExpressionType(op(@"add",@[@1,@YES]),context,&error)==nil,"no implicit numeric boolean conversion");
    check(VRExpressionType(@{@"kind":@"literal",@"value":@3,@"extra":@1},context,&error)==nil,"unknown AST key rejected");
    NSMutableDictionary *stringContext=[context mutableCopy];stringContext[@"signals"]=@[@{@"name":@"text",@"type":@"string"}];
    VRBehaviorForm *emptyPayload=[[VRBehaviorForm alloc] initWithFields:VRBehaviorDescriptor(catalog[@"actions"],@"emit")[@"fields"] values:@{@"name":@"text",@"payload":@""} scene:scene levels:levels variables:variables expressionContext:stringContext];
    check([[[emptyPayload valuesWithError:nil] objectForKey:@"payload"] isEqual:@""],"empty string typed payload remains present");
    NSDictionary *complex=op(@"clamp",@[op(@"add",@[variable(@"level:limit"),op(@"negate",@[@3])]),@0,@100]);
    VRExpressionEditor *tree=[[VRExpressionEditor alloc] initWithValue:complex expectedType:@"number" context:context];
    [self.parent beginSheet:tree.window completionHandler:nil];pump();
    check([[[tree draftWithError:&error] objectForKey:@"value"] isEqual:complex],"nested AST survives reopen without edits");
    NSOutlineView *outline=[tree valueForKey:@"tree"];
    [outline selectRowIndexes:[NSIndexSet indexSetWithIndex:4] byExtendingSelection:NO];pump();
    VRExpressionInput *leaf=[tree valueForKey:@"input"];leaf.literalControl.stringValue=@"5";
    [outline selectRowIndexes:[NSIndexSet indexSetWithIndex:0] byExtendingSelection:NO];pump();
    [outline selectRowIndexes:[NSIndexSet indexSetWithIndex:4] byExtendingSelection:NO];pump();
    check([[(VRExpressionInput *)[tree valueForKey:@"input"] literalControl].stringValue isEqual:@"5"],"selecting away and back preserves edited leaf");
    screenshot(tree.window,[self.output stringByAppendingString:@".tree.png"]);[tree finish];pump();
    check([complex[@"args"][0][@"args"][1][@"args"][0] isEqual:@3],"cancelled subtree does not modify caller AST");
    tree=[[VRExpressionEditor alloc] initWithValue:complex[@"args"][0] expectedType:@"number" context:context];
    [self.parent beginSheet:tree.window completionHandler:nil];pump();
    reference([tree valueForKey:@"input"],@"subtract");
    check([[[tree draftWithError:nil] objectForKey:@"value"] isEqual:op(@"subtract",complex[@"args"][0][@"args"])],"operator change preserves nested inputs");
    [tree finish];pump();
    for(NSDictionary *example in @[@{@"type":@"boolean",@"value":op(@"and",@[@YES,op(@"not",@[@NO])]),@"edited":op(@"and",@[@YES,op(@"not",@[@YES])])},
                                   @{@"type":@"string",@"value":op(@"concat",@[@"a",op(@"concat",@[@"b",@"c"])]),@"edited":op(@"concat",@[@"a",op(@"concat",@[@"b",@"d"])])}]) {
        tree=[[VRExpressionEditor alloc] initWithValue:example[@"value"] expectedType:example[@"type"] context:context];
        [self.parent beginSheet:tree.window completionHandler:nil];pump();outline=[tree valueForKey:@"tree"];
        [outline selectRowIndexes:[NSIndexSet indexSetWithIndex:outline.numberOfRows-1] byExtendingSelection:NO];pump();
        NSControl *control=[(VRExpressionInput *)[tree valueForKey:@"input"] literalControl];
        if([control isKindOfClass:NSButton.class])[(NSButton *)control setState:NSControlStateValueOn];else control.stringValue=@"d";
        NSDictionary *edited=[tree draftWithError:&error];check([edited[@"value"] isEqual:example[@"edited"]],"boolean and string nested AST edited through controls");
        [tree finish];pump();tree=[[VRExpressionEditor alloc] initWithValue:edited[@"value"] expectedType:example[@"type"] context:context];
        check([[[tree draftWithError:nil] objectForKey:@"value"] isEqual:example[@"edited"]],"boolean and string AST survive reopen");
        [tree finish];
    }
    NSMutableDictionary *assignmentContext=[context mutableCopy];assignmentContext[@"stateAssignment"]=@YES;
    VRExpressionInput *enumInput=[[VRExpressionInput alloc] initWithValue:variable(@"level:state") expectedType:@"string" options:@[@"closed",@"open"] context:assignmentContext nodeMode:NO];
    check(containsLabel(enumInput,@"플레이 중 다시 검사"),"enum computed result explains runtime check");

    VRLogicEditor *logic=[[VRLogicEditor alloc] initWithScene:scene levels:levels catalog:catalog];
    [self.parent beginSheet:logic.window completionHandler:nil];pump();
    NSDictionary *legacy=[logic draftWithError:nil];check([legacy[@"version"] integerValue]==1 && !legacy[@"signals"],"literal-only logic remains version one");
    NSSegmentedControl *tabs=[logic valueForKey:@"tabs"];tabs.selectedSegment=2;[tabs sendAction:tabs.action to:tabs.target];
    [logic add:nil];pump();VRBehaviorWindow *signal=child(logic);text(form(signal),@"name",@"damage");apply(signal);
    NSDictionary *draft=[logic draftWithError:nil];check([draft[@"version"] integerValue]==2 && [draft[@"signals"] count]==1,"signal declaration promotes logic2");
    check([[(NSPopUpButton *)[logic valueForKey:@"list"] titleOfSelectedItem] containsString:@"숫자"],"signal list uses translated type label");
    check(containsLabel(logic.window.contentView,@"이벤트 값 → 신호로 받은 값"),"signal help matches catalog field label");
    screenshot(logic.window,[self.output stringByAppendingString:@".signals.png"]);
    tabs.selectedSegment=1;[tabs sendAction:tabs.action to:tabs.target];[logic add:nil];pump();
    VRBehaviorWindow *rule=child(logic);text([rule valueForKey:@"identity"],@"name",@"체력 변화 전달");
    choose([rule valueForKey:@"event"],@"change");fieldChoice([rule valueForKey:@"eventForm"],@"variable",@"level:health");
    [rule addCondition:nil];pump();VRBehaviorWindow *clause=child(rule);
    fieldChoice(form(clause),@"variable",@"level:health");fieldChoice(form(clause),@"op",@"lt");mode(input(clause,@"value"),@"variable");reference(input(clause,@"value"),@"level:limit");apply(clause);
    [rule addAction:nil];pump();clause=child(rule);choose([clause valueForKey:@"kind"],@"emit");choose([clause valueForKey:@"signal"],@"damage");
    VRExpressionInput *payload=input(clause,@"payload");check(payload!=nil,"declared signal presents typed payload");mode(payload,@"operation");[payload editExpression:nil];pump();
    tree=[payload valueForKey:@"editor"];outline=[tree valueForKey:@"tree"];
    reference([tree valueForKey:@"input"],@"subtract");
    [outline selectRowIndexes:[NSIndexSet indexSetWithIndex:1] byExtendingSelection:NO];pump();mode([tree valueForKey:@"input"],@"event");reference([tree valueForKey:@"input"],@"new");
    [outline selectRowIndexes:[NSIndexSet indexSetWithIndex:2] byExtendingSelection:NO];pump();mode([tree valueForKey:@"input"],@"event");reference([tree valueForKey:@"input"],@"old");
    check([[[tree draftWithError:nil] objectForKey:@"value"] isEqual:op(@"subtract",@[event(@"new"),event(@"old")])],"native controls create event arithmetic AST");apply(tree);
    screenshot(clause.window,[self.output stringByAppendingString:@".payload.png"]);apply(clause);
    [rule addAction:nil];pump();clause=child(rule);choose([clause valueForKey:@"kind"],@"set");fieldChoice(form(clause),@"variable",@"level:total");mode(input(clause,@"value"),@"variable");reference(input(clause,@"value"),@"level:health");apply(clause);
    [rule addAction:nil];pump();clause=child(rule);choose([clause valueForKey:@"kind"],@"add");fieldChoice(form(clause),@"variable",@"level:total");mode(input(clause,@"value"),@"variable");reference(input(clause,@"value"),@"level:limit");apply(clause);
    NSDictionary *validRule=[rule draftWithError:nil];check(validRule!=nil,"native expression rule validates");
    choose([rule valueForKey:@"event"],@"start");check([rule draftWithError:&error]==nil,"event change invalidates expressions without discarding");
    check([[[rule valueForKey:@"rule"] objectForKey:@"actions"] isEqual:validRule[@"actions"]],"invalid event preserves actions");
    choose([rule valueForKey:@"event"],@"change");fieldChoice([rule valueForKey:@"eventForm"],@"variable",@"level:health");apply(rule);

    [logic add:nil];pump();rule=child(logic);text([rule valueForKey:@"identity"],@"name",@"전달값 보관");choose([rule valueForKey:@"event"],@"signal");text([rule valueForKey:@"eventForm"],@"name",@"damage");
    [rule addAction:nil];pump();clause=child(rule);choose([clause valueForKey:@"kind"],@"set");fieldChoice(form(clause),@"variable",@"level:delta");mode(input(clause,@"value"),@"event");
    reference(input(clause,@"value"),@"payload");apply(clause);apply(rule);
    draft=[logic draftWithError:&error];check(draft!=nil,"complete authored logic is valid");
    check([draft[@"rules"][1][@"actions"][0][@"payload"] isEqual:op(@"subtract",@[event(@"new"),event(@"old")])],"nested payload preserved across all parent forms");
    NSDictionary *submitted=VRBehaviorCopy(draft);logic.submit=^NSString *(NSDictionary *value){return nil;};[logic applyDraft:nil];[logic showError:@"호스트가 변경을 거절했습니다."];
    check([[logic draftWithError:nil] isEqual:submitted],"host rejection preserves full AST and signals");
    tabs.selectedSegment=2;[tabs sendAction:tabs.action to:tabs.target];[logic remove:nil];
    check([logic draftWithError:&error]==nil,"deleting referenced signal blocks whole logic apply");
    [logic finish];pump();

    // Destination changes preserve primitive and expression values, including
    // invalid combinations that must remain visible rather than silently reset.
    NSMutableDictionary *roundScene=VRBehaviorCopy(scene);roundScene[@"logic"]=submitted;
    logic=[[VRLogicEditor alloc] initWithScene:roundScene levels:levels catalog:catalog];[self.parent beginSheet:logic.window completionHandler:nil];pump();
    tabs=[logic valueForKey:@"tabs"];tabs.selectedSegment=1;[tabs sendAction:tabs.action to:tabs.target];
    [logic edit:nil];pump();rule=child(logic);[rule addCondition:nil];pump();clause=child(rule);
    input(clause,@"value").literalControl.stringValue=@"37";fieldChoice(form(clause),@"variable",@"level:limit");
    check([[[form(clause) draftValuesWithError:nil] objectForKey:@"value"] isEqual:@37],"changing number destination preserves literal 37");
    mode(input(clause,@"value"),@"literal");check([[[form(clause) draftValuesWithError:nil] objectForKey:@"value"] isEqual:@37],"choosing same source preserves input");
    fieldChoice(form(clause),@"variable",@"level:flag");check([clause draftWithError:&error]==nil,"number literal stays invalid for boolean destination");
    check([[[form(clause) draftValuesWithError:nil] objectForKey:@"value"] isEqual:@37],"invalid primitive remains intact");
    fieldChoice(form(clause),@"variable",@"level:state");
    choose([input(clause,@"value") valueForKey:@"literalType"],@"string");
    check([input(clause,@"value").literalControl isKindOfClass:NSPopUpButton.class],"state literal comparisons retain legacy allowed options");
    check([clause draftWithError:&error]==nil,"literal state comparison outside options rejected locally");
    mode(input(clause,@"value"),@"operation");
    check([clause draftWithError:&error]!=nil,"computed state comparison permits string result outside options");
    check(!containsLabel(input(clause,@"value"),@"플레이 중 다시 검사"),"dynamic comparison does not claim assignment options check");
    NSDictionary *badAssignment=@{@"rules":@[@{@"id":@"bad",@"event":@{@"type":@"start"},@"conditions":@[],@"actions":@[@{@"type":@"set",@"variable":@"level:state",@"value":@{@"kind":@"literal",@"value":@"outside-options"}}]}],@"variables":variables,@"signals":@[]};
    check(VRBehaviorLogicError(badAssignment,catalog)!=nil,"literal state assignment outside options rejected locally");
    [clause finish];[rule finish];[logic finish];pump();
    NSData *output=[NSJSONSerialization dataWithJSONObject:@{@"logic":submitted} options:0 error:nil];[output writeToFile:self.output atomically:YES];
    puts("PASS AppKit expression tree, all operator signatures, contextual events, typed signals, legacy version, preservation, invalid edits and rejection");[NSApp terminate:nil];
}
@end
int main(int argc,const char *argv[]){@autoreleasepool{check(argc==3,"arguments");Driver *d=[Driver new];d.state=[NSJSONSerialization JSONObjectWithData:[NSData dataWithContentsOfFile:@(argv[1])] options:0 error:nil];d.output=@(argv[2]);NSApplication *app=NSApplication.sharedApplication;[app setActivationPolicy:NSApplicationActivationPolicyAccessory];app.delegate=d;[app run];}return 0;}
