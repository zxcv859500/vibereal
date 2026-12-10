#import "BehaviorForms.h"
#import "WorkspaceChrome.h"
#import "ExpressionEditor.h"
#include <math.h>

id VRBehaviorCopy(id object) {
    if (!object) return nil;
    NSData *data = [NSJSONSerialization dataWithJSONObject:object options:NSJSONWritingFragmentsAllowed error:nil];
    return [NSJSONSerialization JSONObjectWithData:data options:NSJSONReadingMutableContainers | NSJSONReadingFragmentsAllowed error:nil];
}
NSString *VRBehaviorID(NSString *prefix) {
    return [prefix stringByAppendingString:[NSUUID.UUID.UUIDString.lowercaseString stringByReplacingOccurrencesOfString:@"-" withString:@""]];
}
NSDictionary *VRBehaviorDescriptor(NSArray *catalog, NSString *identifier) {
    for (NSDictionary *entry in catalog) if ([entry[@"id"] isEqual:identifier]) return entry;
    return nil;
}
NSString *VRVariableReference(NSDictionary *v) {
    // Prefab inputs are context-only candidates, never authoring declarations.
    if(v[@"_prefabReference"])return v[@"_prefabReference"];
    return [v[@"scope"] isEqual:@"entity"] ? [NSString stringWithFormat:@"entity:%@:%@",v[@"owner"],v[@"id"]] :
        [NSString stringWithFormat:@"%@:%@",v[@"scope"],v[@"id"]];
}
NSDictionary *VRReferencedVariable(NSArray *variables, NSString *reference) {
    for (NSDictionary *v in variables) if ([VRVariableReference(v) isEqual:reference]) return v;
    return nil;
}
NSPopUpButton *VRBehaviorChoices(NSArray *options, id selected) {
    NSPopUpButton *popup = [NSPopUpButton new];
    for (id option in options) {
        id value = [option isKindOfClass:NSDictionary.class] ? option[@"value"] : option;
        NSString *label = [option isKindOfClass:NSDictionary.class] ? option[@"label"] : [option description];
        NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:label ?: [value description] action:nil keyEquivalent:@""];
        item.representedObject = value;
        [popup.menu addItem:item];
        if ([value isEqual:selected]) [popup selectItem:item];
    }
    popup.font = [NSFont systemFontOfSize:12];
    return popup;
}
NSArray *VRBehaviorActorChoices(NSDictionary *scene) {
    NSMutableArray *options = [NSMutableArray array];
    for (NSDictionary *o in scene[@"objects"])
        [options addObject:@{@"value":o[@"id"],@"label":[NSString stringWithFormat:@"%@ · %@",o[@"name"],o[@"id"]]}];
    return options;
}
NSButton *VRBehaviorButton(NSString *title,id target,SEL action) {
    NSButton *button = [NSButton buttonWithTitle:title target:target action:action];
    button.bezelStyle = NSBezelStyleRounded;
    return button;
}
@interface VRBehaviorClip : NSClipView
@end
@implementation VRBehaviorClip
- (BOOL)isFlipped { return YES; }
@end
NSScrollView *VRBehaviorScroll(NSView *document) {
    NSScrollView *scroll = [NSScrollView new];
    scroll.contentView = [VRBehaviorClip new];
    scroll.hasVerticalScroller = YES;
    scroll.drawsBackground = NO;
    scroll.documentView = document;
    document.translatesAutoresizingMaskIntoConstraints = NO;
    [document.widthAnchor constraintEqualToAnchor:scroll.contentView.widthAnchor].active = YES;
    return scroll;
}

@implementation VRBehaviorWindow {
    NSTextField *_feedback;
    NSButton *_apply, *_cancel;
}
- (void)enableControls:(NSView *)view enabled:(BOOL)enabled {
    if ([view isKindOfClass:NSControl.class]) [(NSControl *)view setEnabled:enabled];
    if ([view isKindOfClass:NSTextView.class]) [(NSTextView *)view setEditable:enabled];
    for(NSView *child in view.subviews)[self enableControls:child enabled:enabled];
}
- (instancetype)initWithTitle:(NSString *)title size:(NSSize)size {
    NSWindow *window = [[NSPanel alloc] initWithContentRect:NSMakeRect(0,0,size.width,size.height)
        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskResizable backing:NSBackingStoreBuffered defer:NO];
    if ((self = [super initWithWindow:window])) {
        window.title = title; window.minSize = size;
        _body = VRStack(NSUserInterfaceLayoutOrientationVertical,10);
        NSStackView *root = VRStack(NSUserInterfaceLayoutOrientationVertical,12);
        VRFill(root,window.contentView,NSEdgeInsetsMake(16,16,16,16));
        [root addArrangedSubview:_body]; VRFullWidth(_body,root);
        [_body setContentHuggingPriority:750 forOrientation:NSLayoutConstraintOrientationVertical];
        NSView *space=[NSView new];
        [space setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationVertical];
        [space setContentCompressionResistancePriority:1 forOrientation:NSLayoutConstraintOrientationVertical];
        [space.heightAnchor constraintGreaterThanOrEqualToConstant:0].active=YES;
        [root addArrangedSubview:space];
        _feedback = [NSTextField wrappingLabelWithString:@"변경은 적용할 때 함께 저장됩니다. 취소하면 초안을 버립니다."];
        _feedback.font = [NSFont systemFontOfSize:11];
        [root addArrangedSubview:_feedback]; VRFullWidth(_feedback,root);
        NSStackView *buttons = VRStack(NSUserInterfaceLayoutOrientationHorizontal,8);
        [buttons addArrangedSubview:VRSpacer()];
        _cancel = VRBehaviorButton(@"취소",self,@selector(cancel:));
        _apply = VRBehaviorButton(@"변경 적용",self,@selector(applyDraft:));
        _apply.identifier = @"behavior-apply";
        [buttons addArrangedSubview:_cancel]; [buttons addArrangedSubview:_apply];
        [root addArrangedSubview:buttons]; VRFullWidth(buttons,root);
    }
    return self;
}
- (NSDictionary *)draftWithError:(NSString **)error { return nil; }
- (void)applyDraft:(id)sender {
    if (_pending) return;
    [self.window makeFirstResponder:nil];
    NSString *error;
    NSDictionary *value = [self draftWithError:&error];
    if (!value) { [self showError:error ?: @"입력 내용을 확인하세요."]; return; }
    error = self.submit ? self.submit(value) : @"연결된 편집기가 없습니다.";
    if (error) { [self showError:error]; return; }
    _submittedValue = VRBehaviorCopy(value); _pending = YES;
    [self enableControls:_body enabled:NO];
    _apply.enabled = NO; _cancel.enabled = NO;
    _feedback.stringValue = @"저장 결과를 확인하고 있습니다…";
}
- (void)showError:(NSString *)message {
    _pending = NO; _apply.enabled = YES; _cancel.enabled = YES;
    [self enableControls:_body enabled:YES];
    _feedback.stringValue = message ?: @"";
}
- (void)cancel:(id)sender { if (!_pending) [self finish]; }
- (void)finish {
    // Ending a sheet can synchronously release its controller in the parent's
    // completion handler. Keep the window alive and do not access self after it.
    NSWindow *window = self.window;
    if (window.sheetParent) [window.sheetParent endSheet:window];
    [window orderOut:nil];
}
@end

@implementation VRBehaviorForm {
    NSArray *_definitions, *_variables;
    NSDictionary *_scene, *_expressionContext;
    NSArray *_levels;
    NSMutableDictionary *_controls, *_types;
    NSMutableSet *_legacyActorFields;
}
- (instancetype)initWithFields:(NSArray *)fields values:(NSDictionary *)values
                        scene:(NSDictionary *)scene levels:(NSArray *)levels variables:(NSArray *)variables {
    return [self initWithFields:fields values:values scene:scene levels:levels variables:variables expressionContext:nil];
}
- (instancetype)initWithFields:(NSArray *)fields values:(NSDictionary *)values
                        scene:(NSDictionary *)scene levels:(NSArray *)levels variables:(NSArray *)variables
            expressionContext:(NSDictionary *)context {
    if ((self = [super initWithFrame:NSZeroRect])) {
        self.orientation = NSUserInterfaceLayoutOrientationVertical;
        self.alignment = NSLayoutAttributeLeading;
        self.spacing = 9;
        _definitions = [fields isKindOfClass:NSArray.class] ? fields : @[];
        _variables = variables ?: @[]; _scene = scene; _levels = levels ?: @[]; _expressionContext=context;
        _controls = [NSMutableDictionary dictionary]; _types = [NSMutableDictionary dictionary];_legacyActorFields=[NSMutableSet set];
        NSMutableDictionary *resolved = [values ?: @{} mutableCopy];
        if (!resolved[@"variable"] && _variables.count) resolved[@"variable"] = VRVariableReference(_variables[0]);
        if (!resolved[@"levelId"] && _levels.count) resolved[@"levelId"] = _levels[0][@"id"];
        for (NSDictionary *field in _definitions) [self appendField:field values:resolved];
    }
    return self;
}
- (void)appendField:(NSDictionary *)field values:(NSDictionary *)values {
    NSString *key = field[@"key"], *type = field[@"type"];
    id value = values[key] ?: field[@"default"];
    NSArray *options = field[@"options"];
    NSString *expressionType;
    if ([type isEqual:@"value"]) {
        NSDictionary *variable = VRReferencedVariable(_variables, values[@"variable"]);
        type = variable[@"type"] ?: @"string";
        if([key isEqual:@"payload"]) {
            variable=nil;type=@"scalar";
            for(NSDictionary *signal in _expressionContext[@"signals"])
                if([signal[@"name"] isEqual:values[@"name"]]){type=signal[@"type"];break;}
            if([type isEqual:@"none"])type=@"scalar";
            if([type isEqual:@"scalar"] && !values[key]){_types[key]=@"omitted";return;}
        }
        expressionType=type;
        if (variable[@"options"]) { type = @"enum"; options = variable[@"options"]; }
        if (!value) value = variable[@"initial"];
    }
    if ([type isEqual:@"actor"]) options = VRBehaviorActorChoices(_scene);
    if ([type isEqual:@"audioAsset"]) {
        NSMutableArray *list=[NSMutableArray array];
        for(NSDictionary *asset in _scene[@"assets"])if([asset[@"kind"] isEqual:@"audio"])
            [list addObject:@{@"value":asset[@"id"],@"label":asset[@"name"] ?: asset[@"id"]}];
        options=list;
    }
    if ([type isEqual:@"level"]) {
        NSMutableArray *list = [NSMutableArray array];
        for (NSDictionary *level in _levels) [list addObject:@{@"value":level[@"id"],@"label":level[@"name"] ?: level[@"id"]}];
        options = list;
    }
    if ([type isEqual:@"variable"]) {
        NSMutableArray *list = [NSMutableArray array];
        for (NSDictionary *v in _variables) [list addObject:@{@"value":VRVariableReference(v),@"label":
            [NSString stringWithFormat:@"%@ · %@",v[@"name"],VRVariableReference(v)]}];
        options = list;
    }
    if ([key isEqual:@"actorId"] && values[@"levelId"]) {
        NSMutableArray *list = [NSMutableArray array];
        for (NSDictionary *level in _levels) if ([level[@"id"] isEqual:values[@"levelId"]])
            for (NSDictionary *gate in level[@"gates"])
                [list addObject:@{@"value":gate[@"id"],@"label":gate[@"name"] ?: gate[@"id"]}];
        options = list;
    }
    _types[key] = type;
    NSStackView *row = VRStack(NSUserInterfaceLayoutOrientationHorizontal,10);
    [self addArrangedSubview:row];
    [row.widthAnchor constraintEqualToAnchor:self.widthAnchor].active = YES;
    NSTextField *label = VRLabel(field[@"label"] ?: key,12,NSFontWeightMedium);
    [label.widthAnchor constraintEqualToConstant:120].active = YES;
    [row addArrangedSubview:label];
    if ([type isEqual:@"actorInitial"]) {
        // Authoring actor storage always begins empty; runtime handles are never
        // serialized as initial values. Keep malformed imported values visible.
        BOOL empty=value==NSNull.null;
        [row addArrangedSubview:[NSTextField wrappingLabelWithString:empty?@"없음 (null) · 플레이 중 생성 결과나 액터를 저장합니다.":@"확인 필요 · 초기값은 없음(null)이어야 합니다."]];
        _controls[key]=value ?: @""; return;
    }
    if([field[@"expression"] boolValue] && _expressionContext) {
        NSMutableDictionary *context=[_expressionContext mutableCopy];context[@"scene"]=_scene ?: @{};
        if([type isEqual:@"string"] && field[@"maxLength"])context[@"directTextMaxLength"]=field[@"maxLength"];
        if([type isEqual:@"vector"]) {
            NSStackView *axes=VRStack(NSUserInterfaceLayoutOrientationVertical,8);[row addArrangedSubview:axes];[axes.widthAnchor constraintGreaterThanOrEqualToConstant:300].active=YES;
            NSMutableArray *inputs=[NSMutableArray array];
            for(NSUInteger axis=0;axis<3;axis++) {
                [axes addArrangedSubview:VRLabel(@[@"X",@"Y",@"Z"][axis],12,NSFontWeightMedium)];
                id item=[value isKindOfClass:NSArray.class] && [value count]==3?value[axis]:@0;
                VRExpressionInput *input=[[VRExpressionInput alloc] initWithValue:item expectedType:@"number" options:nil context:context nodeMode:NO];
                input.identifier=[NSString stringWithFormat:@"%@.%@",key,@[@"x",@"y",@"z"][axis]];
                [axes addArrangedSubview:input];VRFullWidth(input,axes);[inputs addObject:input];
            }_types[key]=@"expressionVector";_controls[key]=inputs;return;
        }
        // Preserve the old string target until the author selects another source.
        if([type isEqual:@"actor"] && [value isKindOfClass:NSString.class])[_legacyActorFields addObject:key];
        id expressionValue=[type isEqual:@"actor"] && [value isKindOfClass:NSString.class]?@{@"kind":@"actor",@"actor":value}:value;
        VRExpressionInput *input=[[VRExpressionInput alloc] initWithValue:expressionValue expectedType:expressionType ?: type
            options:[type isEqual:@"actor"]?nil:options context:context nodeMode:NO];
        input.identifier=key;[row addArrangedSubview:input];
        [input.widthAnchor constraintGreaterThanOrEqualToConstant:260].active=YES;
        _types[key]=@"expression";_controls[key]=input;
        if(context[@"directTextMaxLength"])[self addArrangedSubview:[NSTextField wrappingLabelWithString:@"직접 문구는 240자, 변수·계산·수식 직접값은 160자까지입니다. 실행 문구는 공백만일 수 없습니다."]];
        return;
    }
    NSControl *control;
    if (options || [@[@"enum",@"actor",@"variable",@"level"] containsObject:type]) {
        NSMutableArray *list = [options ?: @[] mutableCopy];
        if ([field[@"optional"] boolValue]) [list insertObject:@{@"value":@"",@"label":@"지정 안 함"} atIndex:0];
        if (value && ![list filteredArrayUsingPredicate:[NSPredicate predicateWithBlock:^BOOL(id entry, NSDictionary *bindings) {
            return [([entry isKindOfClass:NSDictionary.class] ? entry[@"value"] : entry) isEqual:value];
        }]].count)
            [list addObject:@{@"value":value,@"label":[NSString stringWithFormat:@"확인 필요 · %@",value]}];
        control = VRBehaviorChoices(list,value);
    } else if ([type isEqual:@"boolean"]) {
        NSButton *check = [NSButton checkboxWithTitle:@"사용" target:self action:@selector(fieldChanged:)];
        check.state = [value boolValue] ? NSControlStateValueOn : NSControlStateValueOff;
        control = check;
    } else if ([type isEqual:@"lines"]) {
        NSTextView *text = [[NSTextView alloc] initWithFrame:NSMakeRect(0,0,300,80)];
        text.richText = NO; text.font = [NSFont systemFontOfSize:12]; text.string = value ?: @""; text.editable = ![field[@"readOnly"] boolValue];
        text.identifier = key; [text setAccessibilityLabel:label.stringValue];
        NSScrollView *scroll = [NSScrollView new]; scroll.hasVerticalScroller = YES; scroll.documentView = text;
        text.autoresizingMask = NSViewWidthSizable;
        [scroll.widthAnchor constraintGreaterThanOrEqualToConstant:240].active = YES;
        [scroll.heightAnchor constraintEqualToConstant:80].active = YES;
        [row addArrangedSubview:scroll]; _controls[key] = text;
        return;
    } else if ([type isEqual:@"vector"]) {
        NSStackView *axes = VRStack(NSUserInterfaceLayoutOrientationHorizontal,6);
        axes.distribution = NSStackViewDistributionFillEqually;
        NSMutableArray *vector = [NSMutableArray array];
        for (NSUInteger axis = 0; axis < 3; axis++) {
            id item = [value isKindOfClass:NSArray.class] && [value count] == 3 ? value[axis] : @0;
            NSTextField *input = [NSTextField textFieldWithString:[item description]];
            input.identifier = [NSString stringWithFormat:@"%@.%@",key,@[@"x",@"y",@"z"][axis]];
            [input setAccessibilityLabel:[NSString stringWithFormat:@"%@ %@",label.stringValue,@[@"X",@"Y",@"Z"][axis]]];
            [vector addObject:input]; [axes addArrangedSubview:input];
        }
        _controls[key] = vector;
        [row addArrangedSubview:axes];
        [axes.widthAnchor constraintGreaterThanOrEqualToConstant:240].active = YES;
        return;
    } else {
        NSTextField *input = [NSTextField textFieldWithString:value ? [value description] : @""];
        control = input;
    }
    control.identifier = key;
    control.target = self; control.action = @selector(fieldChanged:);
    if ([field[@"readOnly"] boolValue]) control.enabled=NO;
    [control setAccessibilityLabel:label.stringValue];
    _controls[key] = control;
    [row addArrangedSubview:control];
    [control.widthAnchor constraintGreaterThanOrEqualToConstant:240].active = YES;
    [control setContentHuggingPriority:100 forOrientation:NSLayoutConstraintOrientationHorizontal];
}
- (NSControl *)controlForKey:(NSString *)key {
    id control=_controls[key];
    return [control isKindOfClass:VRExpressionInput.class] ? [control literalControl] : control;
}
- (VRExpressionInput *)expressionForKey:(NSString *)key {
    id control=_controls[key];return [control isKindOfClass:VRExpressionInput.class]?control:nil;
}
- (void)fieldChanged:(NSControl *)sender { if (self.changed) self.changed(sender.identifier); }
- (NSNumber *)number:(NSString *)text field:(NSDictionary *)field error:(NSString **)error {
    NSScanner *scanner = [NSScanner scannerWithString:text];
    scanner.locale = [NSLocale localeWithLocaleIdentifier:@"en_US_POSIX"];
    double number;
    if (![scanner scanDouble:&number] || !scanner.isAtEnd || !isfinite(number) ||
        ([field[@"integer"] boolValue] && trunc(number) != number) ||
        (field[@"min"] && number < [field[@"min"] doubleValue]) ||
        (field[@"max"] && number > [field[@"max"] doubleValue])) {
        if (error) *error = [NSString stringWithFormat:@"%@에 허용 범위의 숫자를 입력하세요.",field[@"label"] ?: field[@"key"]];
        return nil;
    }
    return @(number);
}
- (NSDictionary *)valuesWithError:(NSString **)error {return [self valuesWithError:error validateExpressions:YES];}
- (NSDictionary *)draftValuesWithError:(NSString **)error {return [self valuesWithError:error validateExpressions:NO];}
- (NSDictionary *)valuesWithError:(NSString **)error validateExpressions:(BOOL)validate {
    NSMutableDictionary *out = [NSMutableDictionary dictionary];
    for (NSDictionary *field in _definitions) {
        NSString *key = field[@"key"], *type = _types[key]; id control = _controls[key], value;
        if([type isEqual:@"omitted"])continue;
        if([type isEqual:@"actorInitial"]) {
            if(control!=NSNull.null){if(error)*error=@"액터 변수의 초기값은 없음(null)이어야 합니다.";return nil;}
            out[key]=NSNull.null;continue;
        }
        if([type isEqual:@"expression"]) {
            value=validate?[(VRExpressionInput *)control valueWithError:error]:[(VRExpressionInput *)control draftValueWithError:error];
            if(!value)return nil;
            if([_legacyActorFields containsObject:key] && [value isKindOfClass:NSDictionary.class] && [value[@"kind"] isEqual:@"actor"])value=value[@"actor"];
        } else if([type isEqual:@"expressionVector"]) {
            NSMutableArray *vector=[NSMutableArray array];for(VRExpressionInput *input in control) {id v=validate?[input valueWithError:error]:[input draftValueWithError:error];if(!v)return nil;[vector addObject:v];}value=vector;
        } else if ([type isEqual:@"vector"]) {
            NSMutableArray *vector = [NSMutableArray array];
            for (NSTextField *input in control) {
                NSNumber *number = [self number:input.stringValue field:field error:error];
                if (!number) return nil;
                [vector addObject:number];
            }
            value = vector;
        } else if ([type isEqual:@"lines"]) value = [control string];
        else if ([control isKindOfClass:NSPopUpButton.class]) {
            value = [(NSPopUpButton *)control selectedItem].representedObject;
        } else if ([type isEqual:@"boolean"]) value = [control state] == NSControlStateValueOn ? @YES : @NO;
        else {
            NSString *text = [control stringValue];
            if ([field[@"optional"] boolValue] && !text.length) continue;
            if ([type isEqual:@"number"]) { value = [self number:text field:field error:error]; if (!value) return nil; }
            else {
                if (field[@"maxLength"] && [text lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding]/4 > [field[@"maxLength"] unsignedIntegerValue]) {
                    if (error) *error = [NSString stringWithFormat:@"%@의 글자 수를 줄이세요.",field[@"label"] ?: key];
                    return nil;
                }
                value = text;
            }
        }
        // Empty string is a valid typed signal payload, not an omitted field.
        if ([field[@"optional"] boolValue] && ![type isEqual:@"expression"] && [value isEqual:@""]) continue;
        if (!value) { if (error) *error = [NSString stringWithFormat:@"%@을 선택하세요.",field[@"label"] ?: key]; return nil; }
        out[key] = value;
    }
    return out;
}
@end
