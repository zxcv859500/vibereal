#import "GameUIForms.h"
#import "GameUIDraft.h"
#import "GameUIValues.h"
#import "WorkspaceChrome.h"
#import "BehaviorForms.h"
#import "GameUIActions.h"
#include <math.h>
#include <float.h>

static NSDictionary *field(NSString *key, NSString *label, NSString *kind) { return @{@"key":key,@"label":label,@"kind":kind}; }
static NSDictionary *numberField(NSString *key, NSString *label, double low, double high, NSUInteger count) {
    return @{@"key":key,@"label":label,@"kind":@"number",@"min":@(low),@"max":@(high),@"count":@(count)};
}
static NSDictionary *choiceField(NSString *key, NSString *label, NSArray *options) { return @{@"key":key,@"label":label,@"kind":@"choice",@"options":options}; }
static NSArray *choices(NSArray *objects) {
    NSMutableArray *options=[NSMutableArray array];
    for (NSDictionary *obj in objects) [options addObject:@{@"value":obj[@"id"],@"label":[NSString stringWithFormat:@"%@ · %@",obj[@"name"],obj[@"id"]]}];
    return options;
}
static NSString *jsonText(id value) {
    if (![NSJSONSerialization isValidJSONObject:value]) return @"[]";
    NSData *data=[NSJSONSerialization dataWithJSONObject:value options:0 error:nil];
    return data ? [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding] : @"[]";
}

@interface VRGameUIBindingField : NSStackView <NSTextFieldDelegate>
@property(nonatomic,copy) void (^changed)(void);
- (instancetype)initWithSlot:(NSString *)slot binding:(NSDictionary *)binding choices:(NSArray *)choices;
- (NSDictionary *)bindingWithError:(NSString **)error;
@end
@implementation VRGameUIBindingField {
    NSPopUpButton *_variable;
    NSControl *_fallback;
    NSStackView *_fallbackRow;
    NSArray *_options;
    NSString *_slot;
    NSDictionary *_original;
    BOOL _fallbackTouched;
}
- (instancetype)initWithSlot:(NSString *)slot binding:(NSDictionary *)binding choices:(NSArray *)options {
    if ((self=[super initWithFrame:NSZeroRect])) {
        self.orientation=NSUserInterfaceLayoutOrientationVertical; self.alignment=NSLayoutAttributeLeading; self.spacing=5;
        _slot=slot; _options=options; _original=binding;
        [self addArrangedSubview:VRLabel([NSString stringWithFormat:@"%@ 바인딩",slot],11,NSFontWeightMedium)];
        NSMutableArray *rows=[NSMutableArray arrayWithObject:@{@"value":@"",@"label":@"바인딩 없음"}]; BOOL hasCurrent=NO;
        for (NSDictionary *v in options) {
            [rows addObject:@{@"value":v[@"variable"],@"label":[NSString stringWithFormat:@"%@ · %@ (%@)",v[@"name"] ?: v[@"variable"],v[@"variable"],v[@"type"]]}];
            if ([v[@"variable"] isEqual:binding[@"variable"]] && [v[@"type"] isEqual:binding[@"type"]]) hasCurrent=YES;
        }
        if (binding && !hasCurrent) [rows addObject:@{@"value":binding[@"variable"],@"label":[NSString stringWithFormat:@"현재 연결 · %@ (선언 확인 필요)",binding[@"variable"]]}];
        _variable=VRBehaviorChoices(rows,binding[@"variable"] ?: @""); _variable.target=self; _variable.action=@selector(variableChanged:);
        _variable.identifier=[@"ui-binding-" stringByAppendingString:slot]; [self addArrangedSubview:_variable]; VRFullWidth(_variable,self);
        _fallbackRow=VRStack(NSUserInterfaceLayoutOrientationHorizontal,6); [self addArrangedSubview:_fallbackRow]; VRFullWidth(_fallbackRow,self);
        [self rebuildFallback:binding[@"fallback"]];
    }
    return self;
}
- (NSDictionary *)definition {
    NSString *key=_variable.selectedItem.representedObject;
    // Preserve an existing binding's type until the author deliberately changes it.
    if ([key isEqual:_original[@"variable"]]) return _original;
    for (NSDictionary *v in _options) if ([v[@"variable"] isEqual:key]) return v;
    return nil;
}
- (void)rebuildFallback:(id)value {
    for (NSView *v in [_fallbackRow.arrangedSubviews copy]) { [_fallbackRow removeArrangedSubview:v]; [v removeFromSuperview]; }
    NSDictionary *definition=[self definition]; _fallback=nil; if (!definition) return;
    [_fallbackRow addArrangedSubview:VRLabel(@"누락 시 값",11,NSFontWeightRegular)];
    NSString *type=definition[@"type"];
    if (!value) value=definition[@"initial"] ?: ([type isEqual:@"boolean"] ? @NO : [type isEqual:@"number"] ? @0 : @"");
    if ([type isEqual:@"boolean"]) { NSButton *check=[NSButton checkboxWithTitle:@"참" target:self action:@selector(valueChanged:)]; check.state=[value boolValue] ? NSControlStateValueOn : NSControlStateValueOff; _fallback=check; }
    else { NSString *shown=[type isEqual:@"number"] ? VRGameUINumberText(value) : [type isEqual:@"stringList"] ? jsonText(value) : value; NSTextField *input=[NSTextField textFieldWithString:shown]; input.delegate=self; if([type isEqual:@"stringList"])input.toolTip=@"문자열 배열 JSON · 최대 8개, 항목당 120자"; _fallback=input; }
    _fallback.identifier=[@"ui-fallback-" stringByAppendingString:_slot]; [_fallbackRow addArrangedSubview:_fallback];
    [_fallback setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
}
- (void)variableChanged:(id)sender { _original=nil; _fallbackTouched=YES; [self rebuildFallback:nil]; if(self.changed)self.changed(); }
- (void)valueChanged:(id)sender { _fallbackTouched=YES; if(self.changed)self.changed(); }
- (void)controlTextDidChange:(NSNotification *)note { _fallbackTouched=YES; if(self.changed)self.changed(); }
- (NSDictionary *)bindingWithError:(NSString **)error {
    NSString *key=_variable.selectedItem.representedObject; if (!key.length) return @{};
    if(_original && !_fallbackTouched)return VRGameUICopy(_original);
    NSDictionary *definition=[self definition]; NSString *type=definition[@"type"]; id fallback;
    if ([type isEqual:@"boolean"]) fallback=VRGameUIBoolean([(NSButton *)_fallback state]==NSControlStateValueOn);
    else if ([type isEqual:@"number"]) fallback=VRGameUIParseNumber(_fallback.stringValue,-DBL_MAX,DBL_MAX,NO);
    else if ([type isEqual:@"string"] && [_fallback.stringValue lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding]/4<=160) fallback=_fallback.stringValue;
    else if ([type isEqual:@"stringList"]) {
        NSData *data=[_fallback.stringValue dataUsingEncoding:NSUTF8StringEncoding]; id value=data ? [NSJSONSerialization JSONObjectWithData:data options:NSJSONReadingFragmentsAllowed error:nil] : nil;
        if([value isKindOfClass:NSArray.class] && [value count]<=8) {
            NSUInteger total=0; BOOL valid=YES;
            for(id item in value) { if(![item isKindOfClass:NSString.class]){valid=NO;break;} NSUInteger count=[item lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding]/4; if(count>120){valid=NO;break;} total+=count; }
            if(valid && total+([value count] ? [value count]-1 : 0)<=1024) fallback=value;
        }
    }
    if (!fallback) { if(error)*error=[NSString stringWithFormat:@"%@ 바인딩의 누락 시 값은 선언 타입에 맞아야 합니다. 문자열 목록은 최대 8개, 항목당 120자입니다.",_slot]; return nil; }
    return @{@"variable":key,@"type":type,@"fallback":fallback};
}
@end

@implementation VRGameUIForm {
    NSDictionary *_object;
    NSArray *_definitions;
    NSMutableDictionary *_controls, *_bindingFields;
    NSMutableArray *_levelChecks;
    NSMapTable *_fieldKeys;
    NSMutableSet *_touched;
    BOOL _screenForm,_levelsTouched,_bindingsTouched;
}
- (void)prepare:(NSDictionary *)object definitions:(NSArray *)definitions {
    self.orientation=NSUserInterfaceLayoutOrientationVertical; self.alignment=NSLayoutAttributeLeading; self.spacing=8;
    _object=VRGameUICopy(object); _definitions=definitions; _controls=[NSMutableDictionary dictionary]; _bindingFields=[NSMutableDictionary dictionary];
    _fieldKeys=[NSMapTable weakToStrongObjectsMapTable]; _touched=[NSMutableSet set];
    NSTextField *identity=[NSTextField wrappingLabelWithString:[NSString stringWithFormat:@"%@ · %@",object[@"type"] ?: @"화면",object[@"id"]]];
    identity.font=[NSFont systemFontOfSize:10]; identity.textColor=NSColor.secondaryLabelColor; [self addArrangedSubview:identity]; VRFullWidth(identity,self);
    for (NSDictionary *d in definitions) [self addField:d];
}
- (instancetype)initWithScreen:(NSDictionary *)screen levels:(NSArray *)levels {
    if ((self=[super initWithFrame:NSZeroRect])) {
        _screenForm=YES;
        [self prepare:screen definitions:@[field(@"name",@"화면 이름 (1~80자)",@"name"),choiceField(@"role",@"역할",@[@"title",@"hud",@"pause",@"overlay"]),field(@"modal",@"뒤쪽 게임 입력 차단 (modal)",@"boolean")]];
        [self addArrangedSubview:VRLabel(@"적용 레벨 · 모두 해제하면 모든 레벨",11,NSFontWeightSemibold)]; _levelChecks=[NSMutableArray array];
        NSMutableArray *rows=[levels mutableCopy];
        for (NSString *identifier in screen[@"levels"]) if (!VRGameUIFind(levels,identifier)) [rows addObject:@{@"id":identifier,@"name":@"없는 레벨 · 확인 필요"}];
        for (NSDictionary *level in rows) {
            NSButton *check=[NSButton checkboxWithTitle:level[@"name"] ?: level[@"id"] target:self action:@selector(fieldChanged:)];
            check.identifier=level[@"id"]; check.state=[screen[@"levels"] containsObject:level[@"id"]] ? NSControlStateValueOn : NSControlStateValueOff;
            [_levelChecks addObject:check]; [self addArrangedSubview:check];
        }
    }
    return self;
}
- (instancetype)initWithNode:(NSDictionary *)node screen:(NSDictionary *)screen images:(NSArray *)images bindingOptions:(NSDictionary *)options {
    if ((self=[super initWithFrame:NSZeroRect])) {
        BOOL root=[node[@"id"] isEqual:screen[@"root"]]; NSString *type=node[@"type"];
        NSMutableArray *fields=[NSMutableArray arrayWithObject:field(@"name",@"위젯 이름 (1~80자)",@"name")];
        if (!root) [fields addObject:choiceField(@"parent",@"부모 Container",choices(VRGameUIParentChoices(screen,node[@"id"])) )];
        if (!root) {
            [fields addObject:numberField(@"rect.anchor",@"Anchor · X / Y",0,1,2)]; [fields addObject:numberField(@"rect.pivot",@"Pivot · X / Y",0,1,2)];
            [fields addObject:numberField(@"rect.position",@"위치 · X / Y",-16384,16384,2)]; [fields addObject:numberField(@"rect.size",@"크기 · 너비 / 높이",0,8192,2)];
        }
        [fields addObjectsFromArray:@[field(@"visible",@"표시",@"boolean"),field(@"enabled",@"활성화",@"boolean"),choiceField(@"hitTest",@"입력 감지",@[@"none",@"auto"])]];
        if ([type isEqual:@"container"]) [fields addObjectsFromArray:@[choiceField(@"layout",@"자식 배치",@[@"canvas",@"row",@"column"]),numberField(@"gap",@"간격",0,1024,1),numberField(@"padding",@"여백 · 왼쪽 / 위 / 오른쪽 / 아래",0,1024,4),field(@"clip",@"자식을 내용 영역으로 자르기",@"boolean"),field(@"background",@"배경 #RRGGBBAA",@"color")]];
        if ([type isEqual:@"text"] || [type isEqual:@"button"]) [fields addObjectsFromArray:@[field(@"text",@"문구 (최대 1024자)",@"text"),numberField(@"fontSize",@"글자 크기 (정수)",8,96,1),field(@"color",@"글자색 #RRGGBBAA",@"color"),choiceField(@"align",@"글자 정렬",@[@"left",@"center",@"right"]),field(@"wrap",@"자동 줄바꿈",@"boolean")]];
        if ([type isEqual:@"button"]) [fields addObject:field(@"background",@"배경 #RRGGBBAA",@"color")];
        if ([type isEqual:@"image"]) [fields addObjectsFromArray:@[choiceField(@"imageId",@"공용 PNG 이미지",choices(images)),choiceField(@"fit",@"이미지 맞춤",@[@"contain",@"cover",@"stretch"]),field(@"tint",@"이미지색 #RRGGBBAA",@"color")]];
        [self prepare:node definitions:fields];
        if([type isEqual:@"button"]) {
            [self addArrangedSubview:VRLabel([@"버튼 동작 · " stringByAppendingString:VRGameUIConnectionSummary(node[@"onClick"])],12,NSFontWeightSemibold)];
            NSButton *edit=VRBehaviorButton(@"버튼 동작 편집…",self,@selector(editActions:));edit.identifier=@"ui-onclick-edit";
			edit.toolTip=@"동작 없음, 5가지 게임 동작, 1~16개 행동 목록, 적용 레벨이 맞는 모달 대화 페이지 이동을 편집합니다. 버튼 동작은 UI 형식 2, 대화 페이지 이동은 UI 형식 4로 명시적으로 승격하며 화면 적용 전까지 초안으로 보존합니다.";[self addArrangedSubview:edit];
        }
        if (root) { NSTextField *note=[NSTextField wrappingLabelWithString:@"Root의 위치·Anchor·Pivot은 0입니다. 크기는 창 위의 기준 해상도에서 변경합니다."]; [self addArrangedSubview:note]; VRFullWidth(note,self); }
        NSTextField *flow=[NSTextField wrappingLabelWithString:@"계층은 Root 포함 16단계까지입니다. 자식까지 한도 안에 드는 부모만 표시합니다. row/column의 자식은 Anchor·Pivot·위치가 모두 0이어야 합니다."]; flow.font=[NSFont systemFontOfSize:11]; [self addArrangedSubview:flow]; VRFullWidth(flow,self);
        [self addArrangedSubview:VRLabel(@"공개 변수 연결",12,NSFontWeightSemibold)];
        NSArray *slots=([type isEqual:@"text"] || [type isEqual:@"button"]) ? @[@"text",@"visible",@"enabled"] : @[@"visible",@"enabled"];
        __weak VRGameUIForm *weak=self;
        for (NSString *slot in slots) {
            VRGameUIBindingField *binding=[[VRGameUIBindingField alloc] initWithSlot:slot binding:node[@"bindings"][slot] choices:VRGameUIBindingChoices(options,screen[@"levels"],![slot isEqual:@"text"])];
            binding.changed=^{ VRGameUIForm *form=weak;if(form){form->_bindingsTouched=YES;if(form.changed)form.changed();} }; _bindingFields[slot]=binding; [self addArrangedSubview:binding]; VRFullWidth(binding,self);
        }
        NSTextField *note=[NSTextField wrappingLabelWithString:@"game 변수는 프로젝트 공용입니다. level 변수는 적용 레벨 모두에 같은 키·타입이 있을 때 선택할 수 있습니다. 선택 레벨을 바꾼 뒤 ‘폼 반영’을 눌러 목록을 갱신하세요."]; note.font=[NSFont systemFontOfSize:11]; [self addArrangedSubview:note]; VRFullWidth(note,self);
    }
    return self;
}
- (void)addField:(NSDictionary *)d {
    NSString *key=d[@"key"], *kind=d[@"kind"]; id value=[_object valueForKeyPath:key];
    NSStackView *group=VRStack(NSUserInterfaceLayoutOrientationVertical,4); [self addArrangedSubview:group]; VRFullWidth(group,self);
    [group addArrangedSubview:VRLabel(d[@"label"],11,NSFontWeightMedium)]; id control;
    if ([kind isEqual:@"choice"]) {
        NSMutableArray *options=[d[@"options"] mutableCopy]; BOOL found=NO;
        for (id row in options) if ([([row isKindOfClass:NSDictionary.class] ? row[@"value"] : row) isEqual:value]) found=YES;
        if (value && !found) [options addObject:@{@"value":value,@"label":[NSString stringWithFormat:@"현재 값 · %@ (확인 필요)",value]}];
        control=VRBehaviorChoices(options,value);
    } else if ([kind isEqual:@"boolean"]) { NSButton *check=[NSButton checkboxWithTitle:@"사용" target:self action:@selector(fieldChanged:)]; check.state=[value boolValue] ? NSControlStateValueOn : NSControlStateValueOff; control=check; }
    else if ([kind isEqual:@"number"]) {
        NSStackView *row=VRStack(NSUserInterfaceLayoutOrientationHorizontal,5); row.distribution=NSStackViewDistributionFillEqually;
        NSMutableArray *inputs=[NSMutableArray array]; NSUInteger count=[d[@"count"] unsignedIntegerValue];
        for (NSUInteger i=0;i<count;i++) { NSTextField *input=[NSTextField textFieldWithString:VRGameUINumberText(count>1 ? value[i] : value)]; input.delegate=self; input.identifier=[NSString stringWithFormat:@"ui-%@-%lu",key,(unsigned long)i]; [input setAccessibilityLabel:[NSString stringWithFormat:@"%@ %lu",d[@"label"],(unsigned long)i+1]]; [row addArrangedSubview:input]; [inputs addObject:input]; [_fieldKeys setObject:key forKey:input]; }
        _controls[key]=inputs; [group addArrangedSubview:row]; VRFullWidth(row,group); return;
    } else if ([kind isEqual:@"text"]) {
        NSTextView *text=[[NSTextView alloc] initWithFrame:NSMakeRect(0,0,300,88)]; text.richText=NO; text.font=[NSFont systemFontOfSize:12]; text.string=value ?: @""; text.delegate=self; text.allowsUndo=YES; text.autoresizingMask=NSViewWidthSizable;
        NSScrollView *scroll=[NSScrollView new]; scroll.hasVerticalScroller=YES; scroll.documentView=text; [scroll.heightAnchor constraintEqualToConstant:88].active=YES;
        _controls[key]=text; [_fieldKeys setObject:key forKey:text]; [text setAccessibilityLabel:d[@"label"]]; [group addArrangedSubview:scroll]; VRFullWidth(scroll,group); return;
    } else { NSTextField *input=[NSTextField textFieldWithString:value ?: @""]; input.delegate=self; control=input; }
    [control setIdentifier:[@"ui-field-" stringByAppendingString:key]]; [control setAccessibilityLabel:d[@"label"]]; [control setTarget:self]; [control setAction:@selector(fieldChanged:)];
    _controls[key]=control; [_fieldKeys setObject:key forKey:control]; [group addArrangedSubview:control]; VRFullWidth(control,group);
}
- (void)fieldChanged:(id)sender { NSString *key=[_fieldKeys objectForKey:sender];if(key)[_touched addObject:key];if([_levelChecks containsObject:sender])_levelsTouched=YES;if(self.changed)self.changed(); }
- (void)editActions:(id)sender {if(self.editButtonActions)self.editButtonActions();}
- (void)controlTextDidChange:(NSNotification *)note { [self fieldChanged:note.object]; }
- (void)textDidChange:(NSNotification *)note { [self fieldChanged:note.object]; }
- (NSDictionary *)valueWithError:(NSString **)error {
    NSMutableDictionary *result=VRGameUICopy(_object);
    for (NSDictionary *d in _definitions) {
        NSString *key=d[@"key"],*kind=d[@"kind"]; id control=_controls[key],value=nil;
        // NSControl rendering is not a lossless source of authored data. Preserve
        // untouched values (including NUL text and full-range doubles) exactly.
        if(![_touched containsObject:key])continue;
        if ([kind isEqual:@"choice"]) value=[(NSPopUpButton *)control selectedItem].representedObject;
        else if ([kind isEqual:@"boolean"]) value=VRGameUIBoolean([control state]==NSControlStateValueOn);
        else if ([kind isEqual:@"number"]) {
            NSMutableArray *numbers=[NSMutableArray array];
            for (NSTextField *input in control) { NSNumber *n=VRGameUIParseNumber(input.stringValue,[d[@"min"] doubleValue],[d[@"max"] doubleValue],[key isEqual:@"fontSize"]); if(!n)break; [numbers addObject:n]; }
            if (numbers.count==[d[@"count"] unsignedIntegerValue]) value=numbers.count==1 ? numbers[0] : numbers;
        } else {
            NSString *text=[kind isEqual:@"text"] ? [control string] : [control stringValue];
            NSUInteger length=[text lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding]/4;
            if ([kind isEqual:@"color"]) { NSRegularExpression *pattern=[NSRegularExpression regularExpressionWithPattern:@"^#[0-9a-fA-F]{8}$" options:0 error:nil]; if([pattern numberOfMatchesInString:text options:0 range:NSMakeRange(0,text.length)]==1)value=text; }
            else if ([kind isEqual:@"name"]) { if(length>=1 && length<=80)value=text; }
            else if (length<=1024) value=text;
        }
        if (!value) { if(error)*error=[NSString stringWithFormat:@"‘%@’의 값과 허용 범위를 확인하세요. 입력은 보존했습니다.",d[@"label"]]; return nil; }
        if ([key hasPrefix:@"rect."]) { NSMutableDictionary *rect=result[@"rect"]; rect[[key substringFromIndex:5]]=value; }
        else result[key]=value;
    }
    if (_screenForm && _levelsTouched) { NSMutableArray *levels=[NSMutableArray array]; for(NSButton *check in _levelChecks)if(check.state==NSControlStateValueOn)[levels addObject:check.identifier]; result[@"levels"]=levels; }
    else if(!_screenForm && _bindingsTouched) {
        NSMutableDictionary *bindings=[NSMutableDictionary dictionary];
        for (NSString *slot in _bindingFields) { NSDictionary *value=[_bindingFields[slot] bindingWithError:error]; if(!value)return nil; if(value.count)bindings[slot]=value; }
        if(bindings.count) result[@"bindings"]=bindings; else [result removeObjectForKey:@"bindings"];
    }
    return result;
}
@end
