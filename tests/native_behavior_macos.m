// Actual AppKit form regression. The Python runner supplies the current Go host
// catalog/scene, builds a temporary test binary, and validates submitted values
// through that same host. It does not replace the distributed helper.
#import "../native/desktop/macos/ComponentEditor.h"
#import "../native/desktop/macos/LogicEditor.h"
#import "../native/desktop/macos/ExpressionEditor.h"

@interface NSObject (BehaviorQA)
- (void)addComponent:(id)sender;
- (void)selectComponent:(id)sender;
- (void)removeComponent:(id)sender;
- (void)add:(id)sender;
- (void)edit:(id)sender;
- (void)eventChanged:(id)sender;
- (void)addCondition:(id)sender;
- (void)addAction:(id)sender;
- (void)actionUp:(id)sender;
@end
static VRBehaviorWindow *activeChild(id window){
    @try {id tree=[window valueForKey:@"actionTree"];VRBehaviorWindow *action=[tree valueForKey:@"child"];if(action.window.sheetParent)return action;}@catch(NSException *e){}
    return [window valueForKey:@"child"];
}
static void check(BOOL ok, const char *message) { if(!ok){fprintf(stderr,"FAIL %s\n",message);exit(2);} }
static void pump(void) { [[NSRunLoop currentRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:.08]]; }
static void choose(VRBehaviorForm *form,NSString *key,id value) {
    NSPopUpButton *menu=(NSPopUpButton *)[form controlForKey:key];
    NSInteger index=[menu indexOfItemWithRepresentedObject:value];check(index>=0,"choice exists");
    [menu selectItemAtIndex:index];[menu sendAction:menu.action to:menu.target];pump();
}
static VRBehaviorForm *form(id editor) { return [editor valueForKey:@"form"]; }
static void writeField(VRBehaviorForm *form,NSString *key,NSString *text) { [[form controlForKey:key] setStringValue:text]; }
static void capture(NSWindow *window,NSString *path) {
    [window.contentView layoutSubtreeIfNeeded];
    [window display];pump();
    NSTask *capture=[NSTask new];capture.executableURL=[NSURL fileURLWithPath:@"/usr/sbin/screencapture"];
    capture.arguments=@[@"-x",@"-l",[NSString stringWithFormat:@"%ld",(long)window.windowNumber],path];
    if([capture launchAndReturnError:nil])[capture waitUntilExit];
}
@interface Driver:NSObject<NSApplicationDelegate>
@property NSDictionary *state;
@property NSString *output;
@property NSWindow *parent;
@end
@implementation Driver
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    self.parent=[[NSWindow alloc] initWithContentRect:NSMakeRect(50,50,820,720)
        styleMask:NSWindowStyleMaskTitled backing:NSBackingStoreBuffered defer:NO];
    [self.parent makeKeyAndOrderFront:nil];
    dispatch_async(dispatch_get_main_queue(),^{[self run];});
}
- (void)run {
    NSDictionary *scene=self.state[@"scene"],*catalog=self.state[@"componentCatalog"];
    NSArray *levels=self.state[@"levels"];
    NSDictionary *actor;
    for(NSDictionary *o in scene[@"objects"])if([o[@"type"] isEqual:@"entity"] && !o[@"components"][@"controller"])actor=o;
    check(actor!=nil,"host supplies ordinary entity");
    VRComponentEditor *component=[[VRComponentEditor alloc] initWithObject:actor scene:scene catalog:catalog];
    [self.parent beginSheet:component.window completionHandler:nil];pump();
    NSPopUpButton *available=[component valueForKey:@"available"];
    [available selectItemAtIndex:[available indexOfItemWithRepresentedObject:@"trigger"]];
    [component addComponent:nil];
    VRBehaviorForm *properties=form(component);
    NSArray *size=(id)[properties controlForKey:@"size"];
    [size[0] setStringValue:@"nan"];
    NSString *error;
    check([component draftWithError:&error]==nil,"nonfinite component vector rejected");
    [size[0] setStringValue:@"4"];
    [size[1] setStringValue:@"3"];[size[2] setStringValue:@"2"];
    NSDictionary *updated=[component draftWithError:&error];
    check([updated[@"components"][@"trigger"][@"size"] isEqual:@[@4,@3,@2]],"native vector fields preserve XYZ");
    check([updated[@"components"][@"trigger"][@"offset"] isEqual:@[@0,@1,@0]],"catalog defaults serialized");
    __block NSDictionary *submitted;
    component.submit=^NSString *(NSDictionary *value){submitted=value;return nil;};
    [component applyDraft:nil];check(component.pending,"submission waits for host");
    check(!available.enabled,"pending controls disabled");
    [component showError:@"호스트가 잘못된 참조를 거부했습니다."];
    check(!component.pending && available.enabled,"host error re-enables draft");
    check([[component draftWithError:nil] isEqual:submitted],"host rejection preserves component draft");
    capture(component.window,[self.output stringByAppendingString:@".components.png"]);
    [component finish];pump();
    VRComponentEditor *empty=[[VRComponentEditor alloc] initWithObject:actor scene:scene catalog:catalog];
    while([[empty valueForKey:@"installed"] numberOfItems]) [empty removeComponent:nil];
    NSDictionary *emptyObject=[empty draftWithError:nil];
    check([emptyObject[@"components"] isEqual:@{}],"empty entity preserves required component object");

    NSMutableDictionary *updatedScene=VRBehaviorCopy(scene);
    for(NSUInteger i=0;i<[updatedScene[@"objects"] count];i++)
        if([updatedScene[@"objects"][i][@"id"] isEqual:actor[@"id"]])updatedScene[@"objects"][i]=updated;
    VRLogicEditor *logic=[[VRLogicEditor alloc] initWithScene:updatedScene levels:levels catalog:catalog];
    [self.parent beginSheet:logic.window completionHandler:nil];pump();
    [logic add:nil];pump();
    VRBehaviorWindow *variable=[logic valueForKey:@"child"];
    writeField(form(variable),@"name",@"열쇠 소유");
    choose(form(variable),@"scope",@"game");
    writeField(form(variable),@"id",@"has_key");
    [variable applyDraft:nil];pump();
    NSDictionary *draft=[logic draftWithError:nil];
    check([draft[@"variables"][0][@"scope"] isEqual:@"game"] && [draft[@"variables"][0][@"id"] isEqual:@"has_key"],"game variable reference editable");
    check(CFGetTypeID((__bridge CFTypeRef)draft[@"variables"][0][@"initial"])==CFBooleanGetTypeID(),"boolean remains boolean");

    [logic add:nil];pump();variable=[logic valueForKey:@"child"];
    choose(form(variable),@"type",@"number");
    writeField(form(variable),@"initial",@"unfinished");
    choose(form(variable),@"type",@"boolean");
    check([[form(variable) controlForKey:@"initial"] isKindOfClass:NSButton.class],"type switch escapes unfinished numeric value");
    choose(form(variable),@"type",@"number");
    writeField(form(variable),@"name",@"점수");writeField(form(variable),@"initial",@"3.5");
    [variable applyDraft:nil];pump();
    draft=[logic draftWithError:nil];
    check([draft[@"variables"][1][@"initial"] doubleValue]==3.5,"numeric initial remains decimal");

    [logic add:nil];pump();variable=[logic valueForKey:@"child"];
    choose(form(variable),@"type",@"string");writeField(form(variable),@"name",@"문 상태");
    writeField(form(variable),@"initial",@"locked");
    NSTextView *states=(id)[form(variable) controlForKey:@"states"];states.string=@"locked\nopen";
    choose(form(variable),@"scope",@"entity");
    states=(id)[form(variable) controlForKey:@"states"];
    check([states.string isEqual:@"locked\nopen"],"changing scope retains pending enum options");
    capture(variable.window,[self.output stringByAppendingString:@".variable.png"]);
    choose(form(variable),@"owner",actor[@"id"]);
    [variable applyDraft:nil];pump();draft=[logic draftWithError:nil];
    check([draft[@"variables"][2][@"options"] isEqual:@[@"locked",@"open"]],"enum options authored without JSON");
    check([draft[@"variables"][2][@"owner"] isEqual:actor[@"id"]],"entity variable selects owner by ID");

    NSSegmentedControl *tabs=[logic valueForKey:@"tabs"];tabs.selectedSegment=1;[tabs sendAction:tabs.action to:tabs.target];
    [logic add:nil];pump();VRBehaviorWindow *rule=[logic valueForKey:@"child"];
    VRBehaviorForm *identity=[rule valueForKey:@"identity"];writeField(identity,@"name",@"문 열기");
    [(NSButton *)[identity controlForKey:@"once"] setState:NSControlStateValueOn];
    NSPopUpButton *event=[rule valueForKey:@"event"];
    [event selectItemAtIndex:[event indexOfItemWithRepresentedObject:@"interact"]];[rule eventChanged:nil];
    choose([rule valueForKey:@"eventForm"],@"source",actor[@"id"]);
    [rule addCondition:nil];pump();VRBehaviorWindow *clause=activeChild(rule);
    choose(form(clause),@"variable",@"game:has_key");
    check([[form(clause) controlForKey:@"value"] isKindOfClass:NSButton.class],"boolean condition uses checkbox");
    [(NSButton *)[form(clause) controlForKey:@"value"] setState:NSControlStateValueOn];
    [clause applyDraft:nil];pump();
    [rule addAction:nil];pump();clause=activeChild(rule);
    NSPopUpButton *kind=[clause valueForKey:@"kind"];
    [kind selectItemAtIndex:[kind indexOfItemWithRepresentedObject:@"set"]];[kind sendAction:kind.action to:kind.target];pump();
    NSString *numberRef=VRVariableReference(draft[@"variables"][1]);
    choose(form(clause),@"variable",numberRef);
    VRExpressionInput *numberInput=[form(clause) expressionForKey:@"value"];
    if(numberInput && ![numberInput.literalControl isKindOfClass:NSTextField.class]) {
        NSPopUpButton *type=[numberInput valueForKey:@"literalType"];
        [type selectItemAtIndex:[type indexOfItemWithRepresentedObject:@"number"]];[type sendAction:type.action to:type.target];pump();
    }
    check([[form(clause) controlForKey:@"value"] isKindOfClass:NSTextField.class],"value control follows selected variable type");
    writeField(form(clause),@"value",@"7.25");[clause applyDraft:nil];pump();
    [rule addAction:nil];pump();clause=activeChild(rule);
    writeField(form(clause),@"text",@"문을 열었습니다.");[clause applyDraft:nil];pump();
    [rule actionUp:nil];
    capture(rule.window,[self.output stringByAppendingString:@".rule.png"]);
    [rule applyDraft:nil];pump();
    draft=[logic draftWithError:nil];
    check([draft[@"rules"] count]==1 && [draft[@"rules"][0][@"actions"] count]==2,"rule contains ordered actions");
    check([draft[@"rules"][0][@"actions"][0][@"type"] isEqual:@"message"],"action reorder preserved");
    check([draft[@"rules"][0][@"actions"][1][@"value"] doubleValue]==7.25,"typed action value preserved");
    check([draft[@"rules"][0][@"event"][@"source"] isEqual:actor[@"id"]],"event uses actor ID");
    check([draft[@"rules"][0][@"conditions"][0][@"value"] boolValue],"condition boolean preserved");
    check([draft[@"rules"][0][@"once"] boolValue],"once serialized");
    logic.submit=^NSString *(NSDictionary *value){submitted=value;return nil;};[logic applyDraft:nil];
    [logic showError:@"알 수 없는 참조입니다."];
    check([[logic draftWithError:nil] isEqual:submitted],"host rejection preserves logic draft");
    capture(logic.window,[self.output stringByAppendingString:@".logic.png"]);
    NSData *result=[NSJSONSerialization dataWithJSONObject:@{@"emptyObject":emptyObject,@"object":updated,@"logic":draft} options:0 error:nil];
    [result writeToFile:self.output atomically:YES];
    [logic finish];pump();
    fprintf(stdout,"PASS AppKit component metadata, typed variables, enum preservation, event/condition/action forms, order and rejected-draft preservation\n");
    [NSApp terminate:nil];
}
@end
int main(int argc,const char *argv[]) {
    @autoreleasepool {
        check(argc==3,"fixture and output arguments");
        Driver *driver=[Driver new];
        driver.state=[NSJSONSerialization JSONObjectWithData:[NSData dataWithContentsOfFile:@(argv[1])] options:0 error:nil];
        driver.output=@(argv[2]);
        NSApplication *app=NSApplication.sharedApplication;
        [app setActivationPolicy:NSApplicationActivationPolicyAccessory];app.delegate=driver;[app run];
    }
    return 0;
}
