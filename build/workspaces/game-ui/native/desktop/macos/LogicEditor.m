#import "LogicEditor.h"
#import "WorkspaceChrome.h"
#import "ExpressionEditor.h"
#import "FunctionEditor.h"
#import "BehaviorValidation.h"
#import "ActionTree.h"

static NSDictionary *field(NSString *key, NSString *label, NSString *type) {
    return @{@"key":key,@"label":label,@"type":type};
}
static NSDictionary *choiceField(NSString *key, NSString *label, NSArray *options) {
    return @{@"key":key,@"label":label,@"type":@"enum",@"options":options ?: @[]};
}
static NSArray *catalogChoices(NSArray *catalog) {
    NSMutableArray *out = [NSMutableArray array];
    for (NSDictionary *item in catalog) [out addObject:@{@"value":item[@"id"],@"label":item[@"label"] ?: item[@"id"]}];
    return out;
}
static BOOL isCompositeType(NSString *type) { return [@[@"array", @"map", @"record"] containsObject:type]; }
static NSString *jsonText(id value) {
    if (![NSJSONSerialization isValidJSONObject:value]) return @"";
    NSData *data=[NSJSONSerialization dataWithJSONObject:value options:NSJSONWritingPrettyPrinted error:nil];
    return data ? [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding] : @"";
}
static NSDictionary *collectionDescriptor(NSString *type, NSString *leaf) {
    NSDictionary *child=@{@"kind":leaf};
    NSDictionary *root=[type isEqual:@"array"]?@{@"kind":type,@"items":child}:
        [type isEqual:@"map"]?@{@"kind":type,@"values":child}:
        @{@"kind":@"record",@"fields":@[@{@"name":@"value",@"type":@{@"kind":@"string"}}]};
    return @{@"version":@1,@"root":root};
}
static NSString *collectionLeaf(NSDictionary *descriptor, NSString *type) {
    if(![@[@"array",@"map"] containsObject:type])return nil;
    NSDictionary *root=[descriptor[@"root"] isKindOfClass:NSDictionary.class]?descriptor[@"root"]:@{};
    NSDictionary *child=[root[[type isEqual:@"array"]?@"items":@"values"] isKindOfClass:NSDictionary.class]?root[[type isEqual:@"array"]?@"items":@"values"]:@{};
    NSString *kind=child[@"kind"];
    return [@[@"boolean",@"number",@"string"] containsObject:kind]?kind:nil;
}
static NSString *variableTypeLabel(NSDictionary *catalog, NSString *type) {
    if([type isEqual:@"array"])return @"배열";
    if([type isEqual:@"map"])return @"맵";
    if([type isEqual:@"record"])return @"레코드";
    for(NSDictionary *option in catalog[@"variableTypes"])
        if([option[@"value"] isEqual:type])return option[@"label"] ?: type;
    return type ?: @"확인 필요";
}
static NSStackView *buttonRow(id target, NSArray *titles, NSArray *actions) {
    NSStackView *row = VRStack(NSUserInterfaceLayoutOrientationHorizontal,6);
    for (NSUInteger i=0;i<titles.count;i++) [row addArrangedSubview:VRBehaviorButton(titles[i],target,NSSelectorFromString(actions[i]))];
    return row;
}

@interface VRVariableEditor : VRBehaviorWindow
- (instancetype)initWithVariable:(NSDictionary *)variable scene:(NSDictionary *)scene catalog:(NSDictionary *)catalog;
@end
@implementation VRVariableEditor {
    NSDictionary *_scene, *_catalog;
    NSMutableDictionary *_variable;
    VRBehaviorForm *_form;
}
- (instancetype)initWithVariable:(NSDictionary *)variable scene:(NSDictionary *)scene catalog:(NSDictionary *)catalog {
    if ((self=[super initWithTitle:@"변수 편집" size:NSMakeSize(570,490)])) {
        _scene=scene; _catalog=catalog; _variable=VRBehaviorCopy(variable);
        [self.body addArrangedSubview:[NSTextField wrappingLabelWithString:
            @"게임 변수 정의는 해당 변수를 선언한 모든 레벨에 함께 적용됩니다. 다른 레벨에서도 같은 공유 식별자를 사용하면 연결됩니다. 레벨·엔티티 변수도 재방문까지 유지되며 게임 재시작 시 초기화됩니다. 앱 종료 후 세이브는 아직 지원하지 않습니다."]];
        [self rebuild];
    }
    return self;
}
- (void)rebuild {
    [_form removeFromSuperview];
    NSMutableArray *typeOptions=[_catalog[@"variableTypes"] mutableCopy] ?: [NSMutableArray array];
    if (![typeOptions filteredArrayUsingPredicate:[NSPredicate predicateWithBlock:^BOOL(NSDictionary *item, NSDictionary *bindings){return [item[@"value"] isEqual:@"array"];}]].count)
        [typeOptions addObject:@{@"value":@"array",@"label":@"배열"}];
    if (![typeOptions filteredArrayUsingPredicate:[NSPredicate predicateWithBlock:^BOOL(NSDictionary *item, NSDictionary *bindings){return [item[@"value"] isEqual:@"map"];}]].count)
        [typeOptions addObject:@{@"value":@"map",@"label":@"맵"}];
    if (![typeOptions filteredArrayUsingPredicate:[NSPredicate predicateWithBlock:^BOOL(NSDictionary *item, NSDictionary *bindings){return [item[@"value"] isEqual:@"record"];}]].count)
        [typeOptions addObject:@{@"value":@"record",@"label":@"레코드"}];
    NSMutableArray *fields=[NSMutableArray arrayWithObjects:field(@"name",@"이름",@"string"),
        choiceField(@"scope",@"범위",_catalog[@"variableScopes"]),choiceField(@"type",@"자료형",typeOptions),nil];
    if ([_variable[@"scope"] isEqual:@"game"])
        [fields addObject:@{@"key":@"id",@"label":@"공유 식별자 (ID)",@"type":@"string",@"maxLength":@64}];
    if ([_variable[@"scope"] isEqual:@"entity"]) [fields addObject:field(@"owner",@"소유 액터",@"actor")];
    NSString *type=_variable[@"type"];
    NSMutableDictionary *values=[_variable mutableCopy];
    if (isCompositeType(type)) {
        NSDictionary *descriptor=[_variable[@"typeSchema"] isKindOfClass:NSDictionary.class]?_variable[@"typeSchema"]:collectionDescriptor(type,@"number");
        NSString *leaf=collectionLeaf(descriptor,type);
        if (leaf) {
            NSArray *leafOptions=@[@{@"value":@"boolean",@"label":@"참/거짓"},@{@"value":@"number",@"label":@"숫자"},@{@"value":@"string",@"label":@"문자열"}];
            [fields addObject:choiceField(@"leafType",@"원소·값 자료형",leafOptions)];
            values[@"leafType"]=leaf;
        }
        NSMutableDictionary *descriptorField=[field(@"typeSchemaText",@"타입 구조(JSON · 중첩/레코드)",@"lines") mutableCopy];
        descriptorField[@"maxLength"]=@(16*1024);
        [fields addObject:descriptorField];
        values[@"typeSchemaText"]=jsonText(descriptor);
        NSMutableDictionary *initialJSON=[field(@"initialJSON",@"초기값(JSON)",@"lines") mutableCopy];
        initialJSON[@"maxLength"]=@(256*1024);
        [fields addObject:initialJSON];
        id defaultInitial=[type isEqual:@"array"]?@[]:@{};
        if([type isEqual:@"record"])defaultInitial=@{@"value":@""};
        values[@"initialJSON"]=jsonText(_variable[@"initial"] ?: defaultInitial);
    } else {
        NSMutableDictionary *initial=[field(@"initial",@"초기값",[type isEqual:@"actor"]?@"actorInitial":type) mutableCopy];
        if ([type isEqual:@"number"]) { initial[@"min"]=@(-1e6);initial[@"max"]=@1e6; }
        if ([type isEqual:@"string"]) initial[@"maxLength"]=@160;
        [fields addObject:initial];
    }
    if ([type isEqual:@"string"]) {
        [fields addObject:field(@"states",@"허용 상태 · 한 줄씩",@"lines")];
        values[@"states"]=_variable[@"states"] ?: [_variable[@"options"] componentsJoinedByString:@"\n"] ?: @"";
    }
    NSDictionary *ownerScene=_scene;if(_scene[@"prefabActorRequirements"]){NSMutableDictionary *local=[_scene mutableCopy];NSMutableArray *actors=[NSMutableArray array];for(NSDictionary *object in _scene[@"objects"])if(!_scene[@"prefabActorRequirements"][object[@"id"]])[actors addObject:object];local[@"objects"]=actors;ownerScene=local;}
    _form=[[VRBehaviorForm alloc] initWithFields:fields values:values scene:ownerScene levels:nil variables:nil];
    __weak VRVariableEditor *weak=self;
    _form.changed=^(NSString *key) { [weak changed:key]; };
    [self.body addArrangedSubview:_form]; VRFullWidth(_form,self.body);
}
- (void)changed:(NSString *)key {
    if (![@[@"type",@"scope"] containsObject:key]) return;
    NSString *error; NSDictionary *values=[_form valuesWithError:&error];
    if (!values) {
        if ([key isEqual:@"type"]) {
            // Switching type replaces the previous initial value, including an
            // unfinished numeric input. Do not trap the user in the old type.
            values=@{@"name":[_form controlForKey:@"name"].stringValue,
                     @"scope":[(NSPopUpButton *)[_form controlForKey:@"scope"] selectedItem].representedObject,
                     @"type":[(NSPopUpButton *)[_form controlForKey:@"type"] selectedItem].representedObject};
        } else {
            NSPopUpButton *scope=(id)[_form controlForKey:@"scope"];
            [scope selectItemAtIndex:[scope indexOfItemWithRepresentedObject:_variable[@"scope"]]];
            [self showError:error]; return;
        }
    }
    NSString *oldType=_variable[@"type"];
    [_variable addEntriesFromDictionary:values];
    if (![oldType isEqual:_variable[@"type"]]) {
        NSString *nextType=_variable[@"type"];
        if (isCompositeType(nextType)) {
            NSString *leaf=values[@"leafType"] ?: @"number";
            _variable[@"typeSchema"]=collectionDescriptor(nextType,leaf);
            _variable[@"initial"]=[nextType isEqual:@"array"]?@[]:[nextType isEqual:@"record"]?@{@"value":@""}:@{};
        } else {
            _variable[@"initial"]=[nextType isEqual:@"actor"] ? NSNull.null : [nextType isEqual:@"boolean"] ? @NO : [nextType isEqual:@"number"] ? @0 : @"";
            [_variable removeObjectForKey:@"typeSchema"];
        }
        [_variable removeObjectForKey:@"options"];
        [_variable removeObjectForKey:@"states"];
    }
    [self rebuild];
}
- (NSDictionary *)draftWithError:(NSString **)error {
    NSDictionary *values=[_form valuesWithError:error]; if (!values) return nil;
    NSMutableDictionary *value=[_variable mutableCopy]; [value addEntriesFromDictionary:values];
    NSString *name=[value[@"name"] stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
    if (!name.length) { if (error) *error=@"변수 이름을 입력하세요.";return nil; }
    value[@"name"]=name;
    if (![value[@"scope"] isEqual:@"entity"]) [value removeObjectForKey:@"owner"];
    [value removeObjectForKey:@"options"];
    if (isCompositeType(value[@"type"])) {
        NSDictionary *descriptor=[value[@"typeSchema"] isKindOfClass:NSDictionary.class]?value[@"typeSchema"]:collectionDescriptor(value[@"type"],@"number");
        NSString *schemaText=values[@"typeSchemaText"];
        BOOL descriptorEdited=[schemaText isKindOfClass:NSString.class] && ![schemaText isEqual:jsonText(descriptor)];
        if(descriptorEdited) {
            NSData *schemaData=[schemaText dataUsingEncoding:NSUTF8StringEncoding];
            id parsed=schemaData?[NSJSONSerialization JSONObjectWithData:schemaData options:NSJSONReadingFragmentsAllowed error:nil]:nil;
            if(![parsed isKindOfClass:NSDictionary.class]){if(error)*error=@"타입 구조 JSON을 확인하세요.";return nil;}
            descriptor=parsed;
        } else if(values[@"leafType"] && ![values[@"leafType"] isEqual:collectionLeaf(descriptor,value[@"type"])]) {
            descriptor=collectionDescriptor(value[@"type"],values[@"leafType"]);
        }
        NSDictionary *root=[descriptor[@"root"] isKindOfClass:NSDictionary.class]?descriptor[@"root"]:@{};
        if (![root[@"kind"] isEqual:value[@"type"]] || ![descriptor[@"version"] isEqual:@1]) { if(error)*error=@"복합 타입 구조의 version과 root.kind를 확인하세요.";return nil; }
        NSData *initialData=[values[@"initialJSON"] dataUsingEncoding:NSUTF8StringEncoding];
        id initial=initialData?[NSJSONSerialization JSONObjectWithData:initialData options:NSJSONReadingFragmentsAllowed error:nil]:nil;
        if (([value[@"type"] isEqual:@"array"] && ![initial isKindOfClass:NSArray.class]) || (![value[@"type"] isEqual:@"array"] && ![initial isKindOfClass:NSDictionary.class])) { if(error)*error=@"배열 초기값은 JSON 배열, 맵·레코드 초기값은 JSON 객체로 입력하세요.";return nil; }
        value[@"typeSchema"]=descriptor; value[@"initial"]=initial;
        NSString *compositeError=VRBehaviorCompositeVariableError(value);
        if(compositeError){if(error)*error=compositeError;return nil;}
    } else {
        [value removeObjectForKey:@"typeSchema"];
    }
    [value removeObjectForKey:@"leafType"]; [value removeObjectForKey:@"typeSchemaText"]; [value removeObjectForKey:@"initialJSON"];
    if ([value[@"type"] isEqual:@"string"] && [values[@"states"] length]) {
        NSArray *options=[values[@"states"] componentsSeparatedByCharactersInSet:NSCharacterSet.newlineCharacterSet];
        options=[options filteredArrayUsingPredicate:[NSPredicate predicateWithBlock:^BOOL(NSString *s,NSDictionary *bindings){return s.length>0;}]];
        if (options.count>32 || [NSSet setWithArray:options].count!=options.count || ![options containsObject:value[@"initial"]]) {
            if (error) *error=@"허용 상태는 중복 없이 1~32개이며 초기값을 포함해야 합니다.";return nil;
        }
        if (options.count) value[@"options"]=options;
    }
    [value removeObjectForKey:@"states"];
    return value;
}
@end

@interface VRClauseEditor : VRBehaviorWindow
- (instancetype)initWithValue:(NSDictionary *)value condition:(BOOL)condition scene:(NSDictionary *)scene
                      levels:(NSArray *)levels variables:(NSArray *)variables signals:(NSArray *)signals
                       event:(NSDictionary *)event catalog:(NSDictionary *)catalog;
@end
@implementation VRClauseEditor {
    BOOL _condition;
    NSDictionary *_scene, *_catalog, *_event;
    NSArray *_levels, *_variables, *_signals;
    NSMutableDictionary *_value;
    NSPopUpButton *_kind,*_signal;
    NSStackView *_signalBox;
    VRBehaviorForm *_form;
}
- (instancetype)initWithValue:(NSDictionary *)value condition:(BOOL)condition scene:(NSDictionary *)scene
                      levels:(NSArray *)levels variables:(NSArray *)variables signals:(NSArray *)signals
                       event:(NSDictionary *)event catalog:(NSDictionary *)catalog {
    if ((self=[super initWithTitle:condition ? @"조건 편집" : @"행동 편집" size:NSMakeSize(650,520)])) {
        _condition=condition;_scene=scene;_levels=levels;_variables=variables;_signals=signals ?: @[];_event=event ?: @{};_catalog=catalog;_value=VRBehaviorCopy(value);
        if (!condition) {
            _kind=VRBehaviorChoices(catalogChoices(catalog[@"actions"]),value[@"type"]);
            _kind.identifier=@"action-type";_kind.target=self;_kind.action=@selector(changeKind:);
            [self.body addArrangedSubview:_kind]; VRFullWidth(_kind,self.body);
        }
        _signalBox=VRStack(NSUserInterfaceLayoutOrientationVertical,6);[self.body addArrangedSubview:_signalBox];VRFullWidth(_signalBox,self.body);
        [self rebuild];
    }
    return self;
}
- (void)rebuild {
    [_form removeFromSuperview];
    for(NSView *view in _signalBox.arrangedSubviews.copy)[view removeFromSuperview];_signal=nil;
    NSArray *fields;
    if (_condition) {
        if (!_value[@"variable"] && _variables.count) _value[@"variable"]=VRVariableReference(_variables[0]);
        NSDictionary *variable=VRReferencedVariable(_variables,_value[@"variable"]);
        NSArray *operators=_catalog[@"operators"];
        if (![variable[@"type"] isEqual:@"number"]) {
            operators=[operators filteredArrayUsingPredicate:[NSPredicate predicateWithBlock:^BOOL(NSDictionary *o,NSDictionary *bindings){
                return [@[@"eq",@"ne"] containsObject:o[@"value"]];
            }]];
            // Preserve a now-invalid comparison so changing a variable cannot
            // silently alter the author's condition.
            if(_value[@"op"] && ![@[@"eq",@"ne"] containsObject:_value[@"op"]]) {
                NSMutableArray *retained=[operators mutableCopy];
                [retained addObject:@{@"value":_value[@"op"],@"label":[@"확인 필요 · " stringByAppendingString:_value[@"op"]]}];operators=retained;
            }
        }
        fields=@[field(@"variable",@"변수",@"variable"),choiceField(@"op",@"비교",operators),@{@"key":@"value",@"label":@"비교값",@"type":@"value",@"expression":@YES}];
    } else {
        NSString *type=_kind.selectedItem.representedObject;_value[@"type"]=type;
        fields=VRBehaviorDescriptor(_catalog[@"actions"],type)[@"fields"];
        if([type isEqual:@"emit"] && _catalog[@"expressions"]) {
            NSMutableArray *choices=[NSMutableArray arrayWithObject:@{@"value":NSNull.null,@"label":@"선언하지 않은 신호 · 이름 직접 입력"}];id selected=NSNull.null;
            for(NSDictionary *signal in _signals) {
                [choices addObject:@{@"value":signal[@"name"],@"label":[NSString stringWithFormat:@"%@ · %@",signal[@"_prefabLabel"] ?: signal[@"name"],variableTypeLabel(_catalog,signal[@"type"])]}];
                if([signal[@"name"] isEqual:_value[@"name"]])selected=signal[@"name"];
            }
            _signal=VRBehaviorChoices(choices,selected);_signal.identifier=@"emit-signal";_signal.target=self;_signal.action=@selector(changeSignal:);[_signalBox addArrangedSubview:_signal];VRFullWidth(_signal,_signalBox);
            if(selected!=NSNull.null)fields=[fields filteredArrayUsingPredicate:[NSPredicate predicateWithBlock:^BOOL(NSDictionary *f,NSDictionary *b){return ![f[@"key"] isEqual:@"name"];}]];
            else if(_value[@"payload"])[_signalBox addArrangedSubview:VRBehaviorButton(@"선언하지 않은 신호의 전달값 제거",self,@selector(removePayload:))];
        }
    }
    NSDictionary *context=_catalog[@"expressions"]?@{@"catalog":_catalog,@"variables":_variables ?: @[],@"signals":_signals,@"event":_event,@"stateAssignment":@(!_condition && [_value[@"type"] isEqual:@"set"])}:nil;
    _form=[[VRBehaviorForm alloc] initWithFields:fields values:_value scene:_scene levels:_levels variables:_variables expressionContext:context];
    __weak VRClauseEditor *weak=self;_form.changed=^(NSString *key){[weak changed:key];};
    [self.body addArrangedSubview:_form];VRFullWidth(_form,self.body);
}
- (void)changeSignal:(id)sender {
    NSString *error;NSDictionary *values=[_form draftValuesWithError:&error];
    if(!values){[self showError:error];[self rebuild];return;}[_value addEntriesFromDictionary:values];
    id selected=_signal.selectedItem.representedObject;
    _value[@"name"]=selected==NSNull.null?@"새 신호":selected;[self rebuild];
}
- (void)removePayload:(id)sender {[_value removeObjectForKey:@"payload"];[self rebuild];}
- (void)changeKind:(id)sender {
    _value=[NSMutableDictionary dictionaryWithObject:_kind.selectedItem.representedObject forKey:@"type"];
    [self rebuild];
}
- (void)changed:(NSString *)key {
    if (![@[@"variable",@"levelId"] containsObject:key]) return;
    NSString *error;NSDictionary *values=[_form draftValuesWithError:&error];
    if (!values) {
        NSPopUpButton *choice=(id)[_form controlForKey:key];
        [choice selectItemAtIndex:[choice indexOfItemWithRepresentedObject:_value[key]]];
        [self showError:error]; return;
    }
    [_value addEntriesFromDictionary:values];
    // Literals and expression nodes both survive destination changes. A type
    // mismatch remains editable and blocks apply instead of replacing the value.
    if (![key isEqual:@"variable"]) [_value removeObjectForKey:@"actorId"];
    [self rebuild];
}
- (NSDictionary *)draftWithError:(NSString **)error {
    NSDictionary *values=[_form valuesWithError:error];if (!values)return nil;
    NSMutableDictionary *value=[values mutableCopy];
    if (!_condition) value[@"type"]=_kind.selectedItem.representedObject;
    if([value[@"type"] isEqual:@"emit"] && !value[@"name"] && _value[@"name"])value[@"name"]=_value[@"name"];
    if (_condition || [@[@"set",@"add",@"toggle"] containsObject:value[@"type"]]) {
        NSDictionary *variable=VRReferencedVariable(_variables,value[@"variable"]);
        if (!variable) {if(error)*error=@"먼저 참조할 변수를 만드세요.";return nil;}
        if(_condition && ![variable[@"type"] isEqual:@"number"] && ![@[@"eq",@"ne"] containsObject:value[@"op"]]){if(error)*error=@"순서 비교는 숫자 변수에만 사용할 수 있습니다.";return nil;}
        if ([value[@"type"] isEqual:@"add"] && ![variable[@"type"] isEqual:@"number"]) {
            if(error)*error=@"더하기 행동은 숫자 변수를 선택하세요.";return nil;
        }
        if ([value[@"type"] isEqual:@"toggle"] && ![variable[@"type"] isEqual:@"boolean"]) {
            if(error)*error=@"반전 행동은 참/거짓 변수를 선택하세요.";return nil;
        }
    }
    NSDictionary *rule=@{@"id":@"draft",@"name":@"편집 중",@"event":_event,@"conditions":_condition?@[value]:@[],@"actions":_condition?@[]:@[value]};
    NSDictionary *context=VRBehaviorContext(@{@"variables":_variables ?: @[],@"signals":_signals},_scene,_catalog,nil,_event);
    NSString *issue=_condition?VRBehaviorConditionError(value,context):VRBehaviorActionError(value,context);
    if(issue){if(error)*error=issue;return nil;}
    return value;
}
@end

@interface VRRuleEditor : VRBehaviorWindow
@property(nonatomic) NSDictionary *logicContext;
@property(nonatomic) NSArray *projectFunctions;
@property(nonatomic) BOOL allowEmptyActions;
@property(nonatomic) BOOL deferValidation;
- (instancetype)initWithRule:(NSDictionary *)rule scene:(NSDictionary *)scene levels:(NSArray *)levels
                  variables:(NSArray *)variables signals:(NSArray *)signals catalog:(NSDictionary *)catalog;
@end
@implementation VRRuleEditor {
    NSDictionary *_scene,*_catalog;
    NSArray *_levels,*_variables,*_signals;
    NSMutableDictionary *_rule;
    VRBehaviorForm *_identity,*_eventForm;
    NSStackView *_eventBox;
    NSPopUpButton *_event,*_conditions,*_actions;
    VRClauseEditor *_child;
    VRActionTree *_actionTree;
    BOOL _allowEmptyActions,_deferValidation;
}
- (void)setAllowEmptyActions:(BOOL)value {_allowEmptyActions=value;}
- (void)setDeferValidation:(BOOL)value {_deferValidation=value;}
- (instancetype)initWithRule:(NSDictionary *)rule scene:(NSDictionary *)scene levels:(NSArray *)levels
                  variables:(NSArray *)variables signals:(NSArray *)signals catalog:(NSDictionary *)catalog {
    if((self=[super initWithTitle:@"규칙 편집" size:NSMakeSize(760,800)])) {
        _scene=scene;_levels=levels;_variables=variables;_signals=signals ?: @[];_catalog=catalog;_rule=VRBehaviorCopy(rule);
        _identity=[[VRBehaviorForm alloc] initWithFields:@[field(@"name",@"규칙 이름",@"string"),field(@"once",@"한 게임에 한 번",@"boolean")]
            values:rule scene:scene levels:levels variables:variables];
        [self.body addArrangedSubview:_identity];VRFullWidth(_identity,self.body);
        _event=VRBehaviorChoices(catalogChoices(catalog[@"events"]),rule[@"event"][@"type"]);
        _event.identifier=@"rule-event";_event.target=self;_event.action=@selector(eventChanged:);
        [self.body addArrangedSubview:_event];VRFullWidth(_event,self.body);
        _eventBox=VRStack(NSUserInterfaceLayoutOrientationVertical,8);
        [self.body addArrangedSubview:_eventBox];VRFullWidth(_eventBox,self.body);[self showEvent];
        [self.body addArrangedSubview:VRLabel(@"모든 조건을 만족하면 아래 행동을 순서대로 실행합니다.",12,NSFontWeightMedium)];
        _conditions=[NSPopUpButton new];_conditions.identifier=@"rule-conditions";
        [self.body addArrangedSubview:_conditions];VRFullWidth(_conditions,self.body);
        [self.body addArrangedSubview:buttonRow(self,@[@"조건 추가",@"조건 편집",@"조건 삭제"],@[@"addCondition:",@"editCondition:",@"deleteCondition:"])];
        if([catalog[@"version"] integerValue]>=3) {
            [self.body addArrangedSubview:[NSTextField wrappingLabelWithString:@"대기·보간은 현재 호출 흐름만 멈추며 다른 규칙은 계속됩니다. 개별 취소는 이름 작업으로 시작하세요. 레벨 이탈·승패·중지는 모든 대기/작업을 취소하며 한 번 실행한 규칙은 취소해도 소비 상태를 유지합니다. 기존 행동 1·2는 실행 순서를 유지합니다."]];
            _actionTree=[[VRActionTree alloc] initWithActions:rule[@"actions"] levels:levels];__weak VRRuleEditor *weak=self;
            _actionTree.contextProvider=^NSDictionary *(NSString **error){return [weak actionContext:error];};_actionTree.reportError=^(NSString *error){[weak showError:error];};
            [self.body addArrangedSubview:_actionTree];VRFullWidth(_actionTree,self.body);
        } else {
        _actions=[NSPopUpButton new];_actions.identifier=@"rule-actions";
        [self.body addArrangedSubview:_actions];VRFullWidth(_actions,self.body);
        [self.body addArrangedSubview:buttonRow(self,@[@"행동 추가",@"행동 편집",@"행동 삭제",@"위로",@"아래로"],
            @[@"addAction:",@"editAction:",@"deleteAction:",@"actionUp:",@"actionDown:"])];
        }
        [self refreshLists];
    }return self;
}
- (void)setLogicContext:(NSDictionary *)logicContext {_logicContext=logicContext;[_actionTree reloadContext];}
- (NSDictionary *)actionContext:(NSString **)error {
    NSDictionary *values=[_eventForm valuesWithError:error];if(!values)return nil;NSMutableDictionary *event=[values mutableCopy];event[@"type"]=_event.selectedItem.representedObject;
    return VRBehaviorProjectContext(self.logicContext ?: @{@"variables":_variables,@"signals":_signals},_scene,_catalog,nil,event,self.projectFunctions,NO);
}
- (void)showEvent {
    [_eventForm removeFromSuperview];
    NSArray *fields=VRBehaviorDescriptor(_catalog[@"events"],_event.selectedItem.representedObject)[@"fields"];
    if(_scene[@"prefabExternalSignals"] && [_event.selectedItem.representedObject isEqual:@"signal"]){NSMutableArray *options=[NSMutableArray array];NSMutableSet *names=[NSMutableSet set];for(NSDictionary *s in _signals){[options addObject:@{@"value":s[@"name"],@"label":s[@"_prefabLabel"] ?: s[@"name"]}];[names addObject:s[@"name"]];}for(NSDictionary *r in self.logicContext[@"rules"]){NSString *name=r[@"event"][@"name"];if([r[@"event"][@"type"] isEqual:@"signal"] && ![names containsObject:name]){[options addObject:@{@"value":name,@"label":name}];[names addObject:name];}}NSMutableArray *updated=[NSMutableArray array];for(NSDictionary *f in fields)[updated addObject:[f[@"key"] isEqual:@"name"]?choiceField(@"name",@"신호 · 원본 선언 또는 입력",options):f];fields=updated;}
    _eventForm=[[VRBehaviorForm alloc] initWithFields:fields
        values:_rule[@"event"] scene:_scene levels:_levels variables:_variables];
    [_eventBox addArrangedSubview:_eventForm];VRFullWidth(_eventForm,_eventBox);
}
- (void)eventChanged:(id)sender {
    _rule[@"event"]=[@{@"type":_event.selectedItem.representedObject} mutableCopy];[self showEvent];
    [self showError:@"이벤트를 바꿨습니다. 기존 조건·행동의 이벤트 값은 보존되며 적용할 때 다시 검사합니다."];
}
- (void)refreshLists {
    for (NSString *key in @[@"conditions",@"actions"]) {
        NSPopUpButton *menu=[key isEqual:@"conditions"]?_conditions:_actions;
        NSInteger selected=menu.indexOfSelectedItem;[menu removeAllItems];
        NSArray *rows=_rule[key];
        for(NSUInteger i=0;i<rows.count;i++) {
            NSDictionary *row=rows[i];NSString *summary;
            if ([key isEqual:@"conditions"]) summary=[NSString stringWithFormat:@"%@ %@ %@",row[@"variable"],row[@"op"],VRExpressionSummary(row[@"value"],@{@"catalog":_catalog,@"variables":_variables,@"signals":_signals,@"event":_rule[@"event"]})];
            else summary=[NSString stringWithFormat:@"%@ · %@",VRBehaviorDescriptor(_catalog[@"actions"],row[@"type"])[@"label"] ?: row[@"type"],
                row[@"target"] ?: row[@"variable"] ?: row[@"text"] ?: row[@"name"] ?: row[@"levelId"] ?: @""];
            [menu addItemWithTitle:[NSString stringWithFormat:@"%lu. %@",(unsigned long)i+1,summary]];
        }
        if(rows.count) [menu selectItemAtIndex:MIN(MAX(selected,0),(NSInteger)rows.count-1)];
    }
}
- (void)editClause:(NSString *)key add:(BOOL)add {
    BOOL condition=[key isEqual:@"conditions"];
    NSMutableArray *rows=_rule[key];NSPopUpButton *menu=condition?_conditions:_actions;
    NSInteger index=add?(NSInteger)rows.count:menu.indexOfSelectedItem;
    if(index<0 || (!add && index>=rows.count))return;
    if(add && rows.count>=(condition?16:32)){[self showError:condition?@"조건은 최대 16개입니다.":@"행동은 최대 32개입니다."];return;}
    if(condition && !_variables.count){[self showError:@"변수를 먼저 만든 뒤 조건을 추가하세요."];return;}
    NSDictionary *value=add ? condition ? @{@"variable":VRVariableReference(_variables[0]),@"op":@"eq",@"value":_variables[0][@"initial"]} :
        @{@"type":@"message",@"text":@"상호작용했습니다."} : rows[index];
    NSString *eventError;NSDictionary *eventValues=[_eventForm valuesWithError:&eventError];
    if(!eventValues){[self showError:eventError];return;}
    NSMutableDictionary *event=[eventValues mutableCopy];event[@"type"]=_event.selectedItem.representedObject;
    _rule[@"event"]=event;
    _child=[[VRClauseEditor alloc] initWithValue:value condition:condition scene:_scene levels:_levels variables:_variables signals:_signals event:event catalog:_catalog];
    __weak VRRuleEditor *weak=self;
    _child.submit=^NSString *(NSDictionary *value){
        VRRuleEditor *self=weak;if(!self)return @"편집기가 닫혔습니다.";
        if(add)[rows addObject:VRBehaviorCopy(value)];else rows[index]=VRBehaviorCopy(value);
        [self refreshLists];[menu selectItemAtIndex:index];[self->_child finish];return nil;
    };
    [self.window beginSheet:_child.window completionHandler:nil];
}
- (void)addCondition:(id)s{[self editClause:@"conditions" add:YES];}
- (void)editCondition:(id)s{[self editClause:@"conditions" add:NO];}
- (void)addAction:(id)s{if(_actionTree){[_actionTree addAction:s];return;}[self editClause:@"actions" add:YES];}
- (void)editAction:(id)s{if(_actionTree){[_actionTree editAction:s];return;}[self editClause:@"actions" add:NO];}
- (void)deleteRow:(NSString *)key {
    NSInteger index=([key isEqual:@"conditions"]?_conditions:_actions).indexOfSelectedItem;
    NSMutableArray *rows=_rule[key];if(index>=0 && index<rows.count)[rows removeObjectAtIndex:index];[self refreshLists];
}
- (void)deleteCondition:(id)s{[self deleteRow:@"conditions"];}
- (void)deleteAction:(id)s{[self deleteRow:@"actions"];}
- (void)moveAction:(NSInteger)delta {
    NSInteger from=_actions.indexOfSelectedItem,to=from+delta;NSMutableArray *rows=_rule[@"actions"];
    if(from<0 || to<0 || to>=rows.count)return;[rows exchangeObjectAtIndex:from withObjectAtIndex:to];[self refreshLists];[_actions selectItemAtIndex:to];
}
- (void)actionUp:(id)s{if(_actionTree){[_actionTree up:s];return;}[self moveAction:-1];}
- (void)actionDown:(id)s{if(_actionTree){[_actionTree down:s];return;}[self moveAction:1];}
- (NSDictionary *)draftWithError:(NSString **)error {
    NSDictionary *identity=[_identity valuesWithError:error],*event=[_eventForm valuesWithError:error];
    if(!identity || !event)return nil;
    if(![identity[@"name"] length]){if(error)*error=@"규칙 이름을 입력하세요.";return nil;}
    if(_actionTree)_rule[@"actions"]=VRBehaviorCopy(_actionTree.actions);
    if(!_allowEmptyActions && ![_rule[@"actions"] count]){if(error)*error=@"행동을 하나 이상 추가하세요.";return nil;}
    NSMutableDictionary *value=VRBehaviorCopy(_rule);[value addEntriesFromDictionary:identity];
    NSMutableDictionary *trigger=[event mutableCopy];trigger[@"type"]=_event.selectedItem.representedObject;value[@"event"]=trigger;
    NSMutableDictionary *logic=VRBehaviorCopy(self.logicContext ?: @{@"variables":_variables,@"signals":_signals});logic[@"rules"]=@[value];
    if(!_deferValidation){NSString *issue=VRBehaviorProjectError(logic,_catalog,_scene,self.projectFunctions ?: @[]);if(issue){if(error)*error=issue;return nil;}}
    return value;
}
@end

@interface VRSignalEditor:VRBehaviorWindow
- (instancetype)initWithSignal:(NSDictionary *)signal catalog:(NSDictionary *)catalog;
@end
@implementation VRSignalEditor {
    VRBehaviorForm *_form;
}
- (instancetype)initWithSignal:(NSDictionary *)signal catalog:(NSDictionary *)catalog {
    if((self=[super initWithTitle:@"신호 선언 편집" size:NSMakeSize(570,300)])) {
        [self.body addArrangedSubview:[NSTextField wrappingLabelWithString:@"이 레벨에서 전달할 값의 자료형을 선언합니다. 선언한 신호는 보낼 때 전달값이 필요합니다. 이름·자료형 변경과 삭제는 관련 규칙 전체를 확인한 뒤 함께 저장됩니다."]];
        _form=[[VRBehaviorForm alloc] initWithFields:@[@{@"key":@"name",@"label":@"신호 이름",@"type":@"string",@"maxLength":@80},choiceField(@"type",@"자료형",catalog[@"signalTypes"] ?: catalog[@"variableTypes"])] values:signal scene:nil levels:nil variables:nil];
        [self.body addArrangedSubview:_form];VRFullWidth(_form,self.body);
    }return self;
}
- (NSDictionary *)draftWithError:(NSString **)error {
    NSDictionary *value=[_form valuesWithError:error];if(!value)return nil;
    if(![value[@"name"] length]){if(error)*error=@"신호 이름을 입력하세요.";return nil;}return value;
}
@end

static NSString *graphID(NSArray *items,NSString *prefix) {
    NSMutableSet *used=[NSMutableSet set];for(NSDictionary *item in items)if([item[@"id"] isKindOfClass:NSString.class])[used addObject:item[@"id"]];
    for(NSUInteger n=1;n<100000;n++){NSString *value=[NSString stringWithFormat:@"%@-%lu",prefix,(unsigned long)n];if(value.length<=16 && ![used containsObject:value])return value;}
    return [NSString stringWithFormat:@"%@-%@",prefix,[[NSUUID.UUID.UUIDString stringByReplacingOccurrencesOfString:@"-" withString:@""] substringToIndex:8]];
}
static NSArray *graphLeaves(NSDictionary *machine,NSString **error) {
    NSArray *states=[machine[@"states"] isKindOfClass:NSArray.class]?machine[@"states"]:@[];
    if(states.count<2 || states.count>64){if(error)*error=@"상태는 2~64개여야 합니다.";return nil;}
    NSMutableDictionary *byID=[NSMutableDictionary dictionary];NSMutableSet *parents=[NSMutableSet set];
    for(NSDictionary *state in states){NSString *identifier=state[@"id"];if(![identifier isKindOfClass:NSString.class]||!identifier.length||identifier.length>16||[byID objectForKey:identifier]){if(error)*error=@"상태 ID는 고유한 영문·숫자·밑줄·하이픈 1~16자여야 합니다.";return nil;}byID[identifier]=state;}
    for(NSDictionary *state in states){NSString *parent=state[@"parentId"] ?: @"";if(parent.length && !byID[parent]){if(error)*error=@"상태 부모를 찾을 수 없습니다.";return nil;}if(parent.length)[parents addObject:parent];}
    for(NSDictionary *state in states){NSMutableSet *seen=[NSMutableSet set];NSString *identifier=state[@"id"];NSUInteger depth=0;while(identifier.length){if([seen containsObject:identifier]){if(error)*error=@"상태 계층에 순환이 있습니다.";return nil;}[seen addObject:identifier];if(++depth>8){if(error)*error=@"상태 계층은 8단계까지입니다.";return nil;}NSDictionary *entry=byID[identifier];if(!entry){if(error)*error=@"상태 부모를 찾을 수 없습니다.";return nil;}identifier=entry[@"parentId"] ?: @"";}}
    NSMutableArray *leaves=[NSMutableArray array];for(NSDictionary *state in states)if(![parents containsObject:state[@"id"]])[leaves addObject:state[@"id"]];
    if(leaves.count<2){if(error)*error=@"상태 머신에는 leaf 상태가 2개 이상 필요합니다.";return nil;}return leaves;
}
static BOOL syncGraphVariable(NSMutableDictionary *logic,NSMutableDictionary *machine,NSString **error) {
    NSArray *leaves=graphLeaves(machine,error);if(!leaves)return NO;NSMutableDictionary *variable=nil;
    for(NSMutableDictionary *candidate in logic[@"variables"])if([VRVariableReference(candidate) isEqual:machine[@"variable"]]){variable=candidate;break;}
    if(!variable || ![variable[@"type"] isEqual:@"string"]){if(error)*error=@"상태 머신의 문자열 변수를 선택하세요.";return NO;}
    NSString *initial=machine[@"initial"];if(![leaves containsObject:initial])initial=leaves.firstObject;
    machine[@"initial"]=initial;variable[@"initial"]=initial;variable[@"options"]=leaves;return YES;
}

@interface VRStateDefinitionEditor : VRBehaviorWindow
- (instancetype)initWithState:(NSDictionary *)state machine:(NSDictionary *)machine logic:(NSDictionary *)logic scene:(NSDictionary *)scene levels:(NSArray *)levels catalog:(NSDictionary *)catalog projectFunctions:(NSArray *)projectFunctions;
@end
@implementation VRStateDefinitionEditor {
    NSDictionary *_machine,*_logic,*_scene,*_catalog;NSArray *_levels,*_projectFunctions;NSMutableDictionary *_state;
    VRBehaviorForm *_form;VRActionTree *_enter,*_exit;
}
- (instancetype)initWithState:(NSDictionary *)state machine:(NSDictionary *)machine logic:(NSDictionary *)logic scene:(NSDictionary *)scene levels:(NSArray *)levels catalog:(NSDictionary *)catalog projectFunctions:(NSArray *)projectFunctions {
    if((self=[super initWithTitle:@"상태 · 이름과 진입/종료 행동" size:NSMakeSize(820,880)])){
        _state=VRBehaviorCopy(state);if(!_state[@"onEnter"])_state[@"onEnter"]=[NSMutableArray array];if(!_state[@"onExit"])_state[@"onExit"]=[NSMutableArray array];
        _machine=machine;_logic=logic;_scene=scene;_levels=levels;_catalog=catalog;_projectFunctions=projectFunctions ?: @[];
        NSMutableSet *descendants=[NSMutableSet setWithObject:state[@"id"] ?: @""];BOOL changed=YES;while(changed){changed=NO;for(NSDictionary *candidate in machine[@"states"])if([descendants containsObject:candidate[@"parentId"] ?: @""]&&![descendants containsObject:candidate[@"id"]]){[descendants addObject:candidate[@"id"]];changed=YES;}}
        NSMutableArray *parents=[NSMutableArray arrayWithObject:@{@"value":@"",@"label":@"최상위"}];for(NSDictionary *candidate in machine[@"states"])if(![descendants containsObject:candidate[@"id"]])[parents addObject:@{@"value":candidate[@"id"],@"label":candidate[@"name"] ?: candidate[@"id"]}];
        NSMutableDictionary *idField=[field(@"id",@"상태 ID",@"string") mutableCopy];idField[@"maxLength"]=@16;idField[@"readOnly"]=@([machine[@"states"] containsObject:state]);
        NSMutableDictionary *nameField=[field(@"name",@"상태 이름",@"string") mutableCopy];nameField[@"maxLength"]=@80;
        _form=[[VRBehaviorForm alloc] initWithFields:@[idField,nameField,choiceField(@"parentId",@"부모 상태",parents)] values:state scene:scene levels:levels variables:logic[@"variables"]];[self.body addArrangedSubview:_form];VRFullWidth(_form,self.body);
        [self.body addArrangedSubview:[NSTextField wrappingLabelWithString:@"진입·종료 행동은 전이 이벤트 값을 사용할 수 있습니다. 전체 그래프를 저장할 때 실제 이벤트 문맥으로 검사합니다."]];
        _enter=[[VRActionTree alloc] initWithActions:_state[@"onEnter"] levels:levels];_exit=[[VRActionTree alloc] initWithActions:_state[@"onExit"] levels:levels];
        NSDictionary *(^provider)(NSString **)=^NSDictionary *(NSString **error){return VRBehaviorProjectContext(logic,scene,catalog,nil,@{@"type":@"start"},projectFunctions ?: @[],NO);};_enter.contextProvider=provider;_exit.contextProvider=provider;
        [self.body addArrangedSubview:[NSTextField labelWithString:@"진입 행동"]];[self.body addArrangedSubview:_enter];VRFullWidth(_enter,self.body);
        [self.body addArrangedSubview:[NSTextField labelWithString:@"종료 행동"]];[self.body addArrangedSubview:_exit];VRFullWidth(_exit,self.body);
    }return self;
}
- (NSDictionary *)draftWithError:(NSString **)error {
    NSDictionary *values=[_form valuesWithError:error];if(!values)return nil;NSString *identifier=values[@"id"],*name=values[@"name"];
    NSCharacterSet *allowed=[[NSCharacterSet characterSetWithCharactersInString:@"abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-"] invertedSet];
    if(!identifier.length||identifier.length>16||[identifier rangeOfCharacterFromSet:allowed].location!=NSNotFound){if(error)*error=@"상태 ID는 영문·숫자·밑줄·하이픈 1~16자여야 합니다.";return nil;}
    if(![name isKindOfClass:NSString.class]||!name.length){if(error)*error=@"상태 이름을 입력하세요.";return nil;}
    NSMutableDictionary *out=VRBehaviorCopy(_state);[out addEntriesFromDictionary:values];out[@"onEnter"]=_enter.actions;out[@"onExit"]=_exit.actions;return out;
}
@end

@interface VRTransitionDefinitionEditor : VRBehaviorWindow
- (instancetype)initWithTransition:(NSDictionary *)transition machine:(NSDictionary *)machine logic:(NSDictionary *)logic scene:(NSDictionary *)scene levels:(NSArray *)levels catalog:(NSDictionary *)catalog projectFunctions:(NSArray *)projectFunctions;
@end
@implementation VRTransitionDefinitionEditor {
    NSDictionary *_machine,*_logic,*_scene,*_catalog;NSArray *_levels,*_projectFunctions;NSMutableDictionary *_transition;VRBehaviorForm *_form;VRRuleEditor *_behaviorEditor;
}
- (instancetype)initWithTransition:(NSDictionary *)transition machine:(NSDictionary *)machine logic:(NSDictionary *)logic scene:(NSDictionary *)scene levels:(NSArray *)levels catalog:(NSDictionary *)catalog projectFunctions:(NSArray *)projectFunctions {
    if((self=[super initWithTitle:@"상태 전이 · 방향과 동작" size:NSMakeSize(690,450)])){
        _transition=VRBehaviorCopy(transition);_machine=machine;_logic=logic;_scene=scene;_levels=levels;_catalog=catalog;_projectFunctions=projectFunctions ?: @[];
        NSMutableArray *from=[NSMutableArray array],*to=[NSMutableArray array];NSString *issue=nil;NSArray *leaves=graphLeaves(machine,&issue) ?: @[];
        for(NSDictionary *state in machine[@"states"]){NSDictionary *option=@{@"value":state[@"id"],@"label":state[@"name"] ?: state[@"id"]};[from addObject:option];if([leaves containsObject:state[@"id"]])[to addObject:option];}
        if(!from.count)[from addObject:@{@"value":@"",@"label":@"상태를 추가하세요"}];if(!to.count)[to addObject:@{@"value":@"",@"label":@"leaf 상태를 추가하세요"}];
        if(_transition[@"from"]&&![from filteredArrayUsingPredicate:[NSPredicate predicateWithFormat:@"value == %@",_transition[@"from"]]].count)[from addObject:@{@"value":_transition[@"from"],@"label":[@"확인 필요 · " stringByAppendingString:_transition[@"from"]]}];
        if(_transition[@"to"]&&![to filteredArrayUsingPredicate:[NSPredicate predicateWithFormat:@"value == %@",_transition[@"to"]]].count)[to addObject:@{@"value":_transition[@"to"],@"label":[@"확인 필요 · " stringByAppendingString:_transition[@"to"]]}];
        NSMutableDictionary *idField=[field(@"id",@"전이 ID",@"string") mutableCopy];idField[@"maxLength"]=@16;idField[@"readOnly"]=@YES;
        NSMutableDictionary *nameField=[field(@"name",@"전이 이름",@"string") mutableCopy];nameField[@"maxLength"]=@80;
        NSMutableArray *fields=[NSMutableArray arrayWithObjects:idField,nameField,choiceField(@"from",@"시작 상태",from),choiceField(@"to",@"도착 leaf 상태",to),field(@"priority",@"우선순위",@"number"),nil];
        _form=[[VRBehaviorForm alloc] initWithFields:fields values:transition scene:scene levels:levels variables:logic[@"variables"]];[self.body addArrangedSubview:_form];VRFullWidth(_form,self.body);
        [self.body addArrangedSubview:[NSTextField wrappingLabelWithString:@"조건·이벤트·행동은 별도 편집 창에서 구성합니다. 우선순위가 높은 전이를 먼저 평가하고 동점은 작성 순서입니다."]];
        [self.body addArrangedSubview:VRBehaviorButton(@"이벤트 · 조건 · 행동 편집…",self,@selector(editBehavior:))];
    }return self;
}
- (void)editBehavior:(id)sender {
    NSString *error;NSDictionary *current=[_form draftValuesWithError:&error];if(!current){[self showError:error];return;}
    NSMutableDictionary *rule=[@{@"id":_transition[@"id"],@"name":current[@"name"] ?: _transition[@"name"] ?: @"새 전이",@"once":@NO,@"event":_transition[@"event"] ?: @{@"type":@"start"},@"conditions":_transition[@"conditions"] ?: @[],@"actions":_transition[@"actions"] ?: @[]} mutableCopy];
    NSArray *variables=[(_logic[@"variables"] ?: @[]) arrayByAddingObjectsFromArray:_scene[@"prefabExternalVariables"] ?: @[]];NSArray *signals=[(_logic[@"signals"] ?: @[]) arrayByAddingObjectsFromArray:_scene[@"prefabExternalSignals"] ?: @[]];
    _behaviorEditor=[[VRRuleEditor alloc] initWithRule:rule scene:_scene levels:_levels variables:variables signals:signals catalog:_catalog];_behaviorEditor.window.title=@"전이 이벤트 · 조건 · 행동";_behaviorEditor.allowEmptyActions=YES;_behaviorEditor.deferValidation=YES;_behaviorEditor.projectFunctions=_projectFunctions;_behaviorEditor.logicContext=_logic;
    __weak VRTransitionDefinitionEditor *weak=self;_behaviorEditor.submit=^NSString *(NSDictionary *value){VRTransitionDefinitionEditor *self=weak;if(!self)return @"전이 편집기가 닫혔습니다.";for(NSString *key in @[@"event",@"conditions",@"actions"] )self->_transition[key]=VRBehaviorCopy(value[key] ?: @[]);self->_transition[@"name"]=value[@"name"];[self->_behaviorEditor finish];return nil;};
    [self.window beginSheet:_behaviorEditor.window completionHandler:nil];
}
- (NSDictionary *)draftWithError:(NSString **)error {
    NSDictionary *values=[_form valuesWithError:error];if(!values)return nil;id priority=values[@"priority"];
    if(![priority isKindOfClass:NSNumber.class]||floor([priority doubleValue])!=[priority doubleValue]||[priority integerValue]<0||[priority integerValue]>32767){if(error)*error=@"우선순위는 0~32767 정수여야 합니다.";return nil;}
    NSMutableDictionary *out=VRBehaviorCopy(_transition);[out addEntriesFromDictionary:values];out[@"priority"]=@([priority integerValue]);
    if(![out[@"name"] isKindOfClass:NSString.class]||![out[@"name"] length]){if(error)*error=@"전이 이름을 입력하세요.";return nil;}
    if(!out[@"event"])out[@"event"]=@{@"type":@"start"};if(!out[@"conditions"])out[@"conditions"]=@[];if(!out[@"actions"])out[@"actions"]=@[];return out;
}
@end

@interface VRStateMachineEditor : VRBehaviorWindow
- (instancetype)initWithMachine:(NSDictionary *)machine logic:(NSDictionary *)logic adding:(BOOL)adding scene:(NSDictionary *)scene levels:(NSArray *)levels catalog:(NSDictionary *)catalog projectFunctions:(NSArray *)projectFunctions;
@end
@implementation VRStateMachineEditor {
    NSMutableDictionary *_logic,*_machine;BOOL _adding;NSDictionary *_scene,*_catalog;NSArray *_levels,*_projectFunctions;
    NSSegmentedControl *_tabs;NSPopUpButton *_list;NSTextField *_detail;VRBehaviorForm *_form;VRBehaviorWindow *_child;
}
- (instancetype)initWithMachine:(NSDictionary *)machine logic:(NSDictionary *)logic adding:(BOOL)adding scene:(NSDictionary *)scene levels:(NSArray *)levels catalog:(NSDictionary *)catalog projectFunctions:(NSArray *)projectFunctions {
    if((self=[super initWithTitle:@"상태 머신 · 계층 그래프" size:NSMakeSize(780,720)])){
        _machine=VRBehaviorCopy(machine);_logic=VRBehaviorCopy(logic);_adding=adding;_scene=scene;_levels=levels;_catalog=catalog;_projectFunctions=projectFunctions ?: @[];
        _tabs=[NSSegmentedControl segmentedControlWithLabels:@[@"상태",@"전이"] trackingMode:NSSegmentSwitchTrackingSelectOne target:self action:@selector(refresh:)];_tabs.selectedSegment=0;_tabs.identifier=@"state-machine-graph-tabs";[self.body addArrangedSubview:_tabs];
        [self rebuildMachineForm];_list=[NSPopUpButton new];_list.identifier=@"state-machine-graph-list";_list.target=self;_list.action=@selector(select:);[self.body addArrangedSubview:_list];VRFullWidth(_list,self.body);
        [self.body addArrangedSubview:buttonRow(self,@[@"추가",@"편집",@"삭제"],@[@"add:",@"edit:",@"remove:"])];
        _detail=[NSTextField wrappingLabelWithString:@""];_detail.font=[NSFont systemFontOfSize:12];[self.body addArrangedSubview:_detail];VRFullWidth(_detail,self.body);[self refresh:nil];
    }return self;
}
- (NSArray *)rows {NSString *key=_tabs.selectedSegment==0?@"states":@"transitions";if(!_machine[key])_machine[key]=[NSMutableArray array];return _machine[key];}
- (void)rebuildMachineForm {
    [_form removeFromSuperview];NSMutableArray *variables=[NSMutableArray array];
    for(NSDictionary *variable in _logic[@"variables"])if([variable[@"type"] isEqual:@"string"]&&!variable[@"typeSchema"]){BOOL used=NO;for(NSDictionary *other in _logic[@"stateMachines"] ?: @[])if(![other[@"id"] isEqual:_machine[@"id"]]&&[other[@"variable"] isEqual:VRVariableReference(variable)])used=YES;if(!used||[VRVariableReference(variable) isEqual:_machine[@"variable"]])[variables addObject:@{@"value":VRVariableReference(variable),@"label":[NSString stringWithFormat:@"%@ · %@",variable[@"name"] ?: variable[@"id"],VRVariableReference(variable)]}];}
        NSArray *leaves=graphLeaves(_machine,nil);NSMutableArray *initialIDs=[NSMutableArray array];if(leaves)[initialIDs addObjectsFromArray:leaves];else for(NSDictionary *state in _machine[@"states"])[initialIDs addObject:state[@"id"] ?: @""];
    NSMutableArray *initials=[NSMutableArray array];for(NSString *leaf in initialIDs){NSDictionary *state=nil;for(NSDictionary *candidate in _machine[@"states"])if([candidate[@"id"] isEqual:leaf]){state=candidate;break;}[initials addObject:@{@"value":leaf,@"label":state[@"name"] ?: leaf}];}
    if(![initialIDs containsObject:_machine[@"initial"]])_machine[@"initial"]=initialIDs.firstObject ?: @"";
    NSMutableDictionary *idField=[field(@"id",@"상태 머신 ID",@"string") mutableCopy];idField[@"maxLength"]=@16;idField[@"readOnly"]=@(!_adding);
    NSMutableDictionary *nameField=[field(@"name",@"이름",@"string") mutableCopy];nameField[@"maxLength"]=@80;
    _form=[[VRBehaviorForm alloc] initWithFields:@[idField,nameField,choiceField(@"variable",@"문자열 상태 변수",variables),choiceField(@"initial",@"초기 leaf 상태",initials)] values:_machine scene:_scene levels:_levels variables:_logic[@"variables"]];
    [self.body insertArrangedSubview:_form atIndex:0];VRFullWidth(_form,self.body);
}
- (void)refresh:(id)sender {
    NSInteger selected=_list.indexOfSelectedItem;[_list removeAllItems];NSUInteger index=0;
    for(NSDictionary *row in self.rows){NSString *title;
        if(_tabs.selectedSegment==0){NSUInteger depth=0;NSString *parent=row[@"parentId"];while(parent.length&&depth<8){depth++;NSDictionary *found=nil;for(NSDictionary *candidate in _machine[@"states"])if([candidate[@"id"] isEqual:parent]){found=candidate;break;}parent=found[@"parentId"];}title=[NSString stringWithFormat:@"%@%@ · %@",[ @"        " substringToIndex:MIN(depth*2,8)],row[@"name"] ?: row[@"id"],row[@"id"]];}
        else title=[NSString stringWithFormat:@"%@ · %@ → %@ · 우선순위 %@",row[@"name"] ?: row[@"id"],row[@"from"] ?: @"?",row[@"to"] ?: @"?",row[@"priority"] ?: @0];
        [_list addItemWithTitle:title];if(index++==(NSUInteger)MAX(0,selected))[_list selectItemAtIndex:(NSInteger)index-1];
    }
    [self select:nil];
}
- (void)select:(id)sender {
    NSInteger index=_list.indexOfSelectedItem;NSArray *rows=self.rows;if(index<0||index>=rows.count){_detail.stringValue=_tabs.selectedSegment==0?@"상태는 최대 64개입니다. 부모 상태를 선택해 깊이 8까지 계층을 작성합니다.":@"전이는 최대 128개입니다. 이벤트·조건·행동과 우선순위를 구성합니다.";return;}
    NSDictionary *row=rows[index];if(_tabs.selectedSegment==0)_detail.stringValue=[NSString stringWithFormat:@"parentId: %@\n진입 행동 %lu개 · 종료 행동 %lu개",row[@"parentId"] ?: @"",(unsigned long)[row[@"onEnter"] count],(unsigned long)[row[@"onExit"] count]];
    else _detail.stringValue=[NSString stringWithFormat:@"이벤트: %@\n조건 %lu개 · 행동 %lu개 · 우선순위 %@",row[@"event"][@"type"] ?: @"확인 필요",(unsigned long)[row[@"conditions"] count],(unsigned long)[row[@"actions"] count],row[@"priority"] ?: @0];
}
- (void)openRow:(BOOL)add {
    NSMutableArray *rows=(NSMutableArray *)self.rows;NSInteger index=add?(NSInteger)rows.count:_list.indexOfSelectedItem;if(index<0||(!add&&index>=rows.count))return;
    BOOL state=_tabs.selectedSegment==0;if(add&&rows.count>=(state?64:128)){[self showError:state?@"상태는 64개까지입니다.":@"전이는 128개까지입니다."];return;}
    NSMutableDictionary *value;
    if(state)value=add?[@{@"id":graphID(rows,@"state"),@"name":@"새 상태",@"parentId":@"",@"onEnter":@[],@"onExit":@[]} mutableCopy]:VRBehaviorCopy(rows[index]);
    else {NSArray *leaves=graphLeaves(_machine,nil);NSString *initial=_machine[@"initial"] ?: leaves.firstObject ?: @"";value=add?[@{@"id":graphID(rows,@"transition"),@"name":@"새 전이",@"from":initial,@"to":initial,@"priority":@0,@"event":@{@"type":@"start"},@"conditions":@[],@"actions":@[]} mutableCopy]:VRBehaviorCopy(rows[index]);}
    if(state)_child=[[VRStateDefinitionEditor alloc] initWithState:value machine:_machine logic:_logic scene:_scene levels:_levels catalog:_catalog projectFunctions:_projectFunctions];
    else _child=[[VRTransitionDefinitionEditor alloc] initWithTransition:value machine:_machine logic:_logic scene:_scene levels:_levels catalog:_catalog projectFunctions:_projectFunctions];
    __weak VRStateMachineEditor *weak=self;_child.submit=^NSString *(NSDictionary *out){VRStateMachineEditor *self=weak;if(!self)return @"상태 그래프 편집기가 닫혔습니다.";
        if(state){for(NSUInteger i=0;i<rows.count;i++)if((add||i!=(NSUInteger)index)&&[rows[i][@"id"] isEqual:out[@"id"]])return @"상태 ID가 이미 있습니다.";}
        if(add)[rows addObject:VRBehaviorCopy(out)];else rows[index]=VRBehaviorCopy(out);[self rebuildMachineForm];[self refresh:nil];[self->_child finish];return nil;};
    [self.window beginSheet:_child.window completionHandler:nil];
}
- (void)add:(id)sender {[self openRow:YES];}
- (void)edit:(id)sender {[self openRow:NO];}
- (void)remove:(id)sender {
    NSInteger index=_list.indexOfSelectedItem;NSMutableArray *rows=(NSMutableArray *)self.rows;if(index<0||index>=rows.count)return;NSDictionary *row=rows[index];
    if(_tabs.selectedSegment==0){NSString *identifier=row[@"id"];for(NSDictionary *state in _machine[@"states"])if([state[@"parentId"] isEqual:identifier]){[self showError:@"자식 상태를 먼저 이동하거나 삭제하세요."];return;}for(NSDictionary *edge in _machine[@"transitions"])if([edge[@"from"] isEqual:identifier]||[edge[@"to"] isEqual:identifier]){[self showError:@"이 상태를 참조하는 전이를 먼저 삭제하거나 수정하세요."];return;}}
    [rows removeObjectAtIndex:index];[self rebuildMachineForm];[self refresh:nil];
}
- (NSDictionary *)draftWithError:(NSString **)error {
    NSDictionary *values=[_form valuesWithError:error];if(!values)return nil;[_machine addEntriesFromDictionary:values];
    NSCharacterSet *allowed=[[NSCharacterSet characterSetWithCharactersInString:@"abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-"] invertedSet];NSString *identifier=_machine[@"id"];
    if(!identifier.length||identifier.length>16||[identifier rangeOfCharacterFromSet:allowed].location!=NSNotFound){if(error)*error=@"상태 머신 ID는 영문·숫자·밑줄·하이픈 1~16자여야 합니다.";return nil;}
    if(!syncGraphVariable(_logic,_machine,error))return nil;
    NSMutableArray *charts=[_logic[@"stateMachines"] mutableCopy] ?: [NSMutableArray array];BOOL found=NO;for(NSUInteger i=0;i<charts.count;i++)if([charts[i][@"id"] isEqual:_machine[@"id"]]){charts[i]=VRBehaviorCopy(_machine);found=YES;}if(!found)[charts addObject:VRBehaviorCopy(_machine)];
    _logic[@"version"]=@(MAX(9,[_logic[@"version"] integerValue]));_logic[@"stateMachines"]=charts;if(!_logic[@"signals"])_logic[@"signals"]=[NSMutableArray array];if(!_logic[@"functions"])_logic[@"functions"]=[NSMutableArray array];if(!_logic[@"rules"])_logic[@"rules"]=[NSMutableArray array];
    NSString *issue=VRBehaviorProjectError(_logic,_catalog,_scene,_projectFunctions);if(issue){if(error)*error=issue;return nil;}
    return @{@"logic":_logic,@"machine":_machine};
}
@end

@interface VRFunctionUsageText : NSTextView
@end
@implementation VRFunctionUsageText
- (void)setEditable:(BOOL)editable {[super setEditable:NO];}
@end

@implementation VRLogicEditor {
    NSDictionary *_scene,*_catalog;
    NSArray *_levels;
    NSMutableDictionary *_logic;
    NSMutableArray *_projectFunctions;NSArray *_usage;
    NSSegmentedControl *_tabs,*_functionScope;NSButton *_duplicate;
    NSTextView *_usageText;NSScrollView *_usageScroll;
    NSPopUpButton *_list;
    NSTextField *_detail,*_intro,*_ownership;BOOL _prefabSource;NSDictionary *_prefabOwners;
    VRBehaviorWindow *_child;
}
- (instancetype)initWithScene:(NSDictionary *)scene levels:(NSArray *)levels catalog:(NSDictionary *)catalog {
    return [self initWithScene:scene levels:levels catalog:catalog projectFunctions:@[] usage:@[]];
}
- (instancetype)initWithScene:(NSDictionary *)scene levels:(NSArray *)levels catalog:(NSDictionary *)catalog projectFunctions:(NSArray *)projectFunctions usage:(NSArray *)usage {
    if((self=[super initWithTitle:@"레벨 행동 · 변수와 규칙" size:NSMakeSize(740,650)])) {
        _projectFunctions=VRBehaviorCopy(projectFunctions ?: @[]);_usage=usage ?: @[];
        _scene=scene;_levels=levels;_catalog=catalog;
        _logic=VRBehaviorCopy(scene[@"logic"] ?: @{@"version":@1,@"variables":@[],@"rules":@[]});
        _intro=[NSTextField wrappingLabelWithString:
            @"변수와 규칙을 코드 없이 구성합니다. 이 창은 현재 레벨의 행동을 편집합니다. 게임 변수 정의는 해당 변수를 선언한 모든 레벨에 함께 적용됩니다. 사용자 행동 모드는 기존 수정·가시·관문의 자동 동작을 끕니다. 레벨 이동과 승패도 행동으로 지정하세요. 변경은 호스트가 검증한 뒤 적용합니다."];[self.body addArrangedSubview:_intro];
        NSMutableArray *tabs=[([catalog[@"version"] integerValue]>=3?@[@"변수",@"규칙",@"신호",@"함수"]:catalog[@"expressions"]?@[@"변수",@"규칙",@"신호"]:@[@"변수",@"규칙"]) mutableCopy];
        if([catalog[@"projectFormat"] integerValue]>=13)[tabs addObject:@"상태 머신"];
        _tabs=[NSSegmentedControl segmentedControlWithLabels:tabs trackingMode:NSSegmentSwitchTrackingSelectOne target:self action:@selector(refresh:)];
        _tabs.selectedSegment=0;_tabs.identifier=@"logic-tabs";[self.body addArrangedSubview:_tabs];
        _functionScope=[NSSegmentedControl segmentedControlWithLabels:@[@"현재 레벨",@"프로젝트 공용"] trackingMode:NSSegmentSwitchTrackingSelectOne target:self action:@selector(refresh:)];_functionScope.selectedSegment=0;_functionScope.identifier=@"function-scope";[self.body addArrangedSubview:_functionScope];
        _list=[NSPopUpButton new];_list.identifier=@"logic-list";_list.target=self;_list.action=@selector(select:);
        [self.body addArrangedSubview:_list];VRFullWidth(_list,self.body);
        [self.body addArrangedSubview:buttonRow(self,@[@"추가",@"편집",@"삭제",@"위로",@"아래로"],@[@"add:",@"edit:",@"remove:",@"up:",@"down:"])];
        _duplicate=VRBehaviorButton(@"함수 복제 · 같은 범위에 새 ID",self,@selector(duplicateFunction:));_duplicate.identifier=@"function-duplicate";[self.body addArrangedSubview:_duplicate];
        _usageText=[VRFunctionUsageText new];_usageText.editable=NO;_usageText.font=[NSFont systemFontOfSize:12];_usageText.autoresizingMask=NSViewWidthSizable;_usageScroll=[NSScrollView new];_usageScroll.documentView=_usageText;_usageScroll.hasVerticalScroller=YES;[_usageScroll.heightAnchor constraintEqualToConstant:110].active=YES;[self.body addArrangedSubview:_usageScroll];VRFullWidth(_usageScroll,self.body);
        _detail=[NSTextField wrappingLabelWithString:@""];_detail.font=[NSFont systemFontOfSize:12];
        [self.body addArrangedSubview:_detail];VRFullWidth(_detail,self.body);_ownership=[NSTextField wrappingLabelWithString:@""];_ownership.identifier=@"logic-prefab-owner";[self.body addArrangedSubview:_ownership];VRFullWidth(_ownership,self.body);[self refresh:nil];
    }return self;
}
- (NSString *)key{return _tabs.selectedSegment==0?@"variables":_tabs.selectedSegment==1?@"rules":_tabs.selectedSegment==2?@"signals":_tabs.selectedSegment==3?@"functions":@"stateMachines";}
- (NSArray *)projectFunctions{return VRBehaviorCopy(_projectFunctions);}
- (void)configurePrefabSource {_prefabSource=YES;_functionScope.selectedSegment=0;self.window.title=@"프리팹 원본 · 동작";_intro.stringValue=@"원본 소유 상태·규칙·신호·함수입니다. 각 인스턴스는 독립 상태로 실행합니다. 외부 상태·액터·신호는 입력으로 연결하세요. 프로젝트 공용 함수는 호출만 가능하며 공용 원본은 레벨 행동 창에서 편집합니다.";[self refresh:nil];}
- (void)setPrefabOwnership:(NSDictionary *)owners {_prefabOwners=owners;[self select:nil];}
- (BOOL)projectScope{return !_prefabSource && _tabs.selectedSegment==3 && _functionScope.selectedSegment==1;}
- (NSMutableArray *)rows{NSString *key=self.key;if(!_logic[key])_logic[key]=[NSMutableArray array];return self.projectScope?_projectFunctions:_logic[key];}
- (void)refresh:(id)sender {
    BOOL function=_tabs.selectedSegment==3;_functionScope.hidden=_prefabSource || !function || [_catalog[@"version"] integerValue]<4;_duplicate.hidden=!function;_usageScroll.hidden=!self.projectScope;

    NSInteger selected=_list.indexOfSelectedItem;[_list removeAllItems];
    NSArray *rows=[self rows];
    for(NSUInteger i=0;i<rows.count;i++)[_list addItemWithTitle:[NSString stringWithFormat:@"%lu. %@ · %@",(unsigned long)i+1,rows[i][@"name"],rows[i][@"id"] ?: variableTypeLabel(_catalog,rows[i][@"type"])]];
    if(rows.count)[_list selectItemAtIndex:MIN(MAX(selected,0),(NSInteger)rows.count-1)];[self select:nil];
}
- (void)select:(id)sender {
    NSInteger index=_list.indexOfSelectedItem;NSArray *rows=[self rows];
    _ownership.stringValue=@"";if(!self.projectScope && index>=0 && index<rows.count){NSDictionary *entry=rows[index];NSString *identifier=_tabs.selectedSegment==0?VRVariableReference(entry):_tabs.selectedSegment==2?entry[@"name"]:entry[@"id"];NSDictionary *owner=_prefabOwners[self.key][identifier];if(owner)_ownership.stringValue=[NSString stringWithFormat:@"프리팹 인스턴스 소유 · %@\n여기서 바꾸는 속성은 이 인스턴스의 재정의입니다. 원본 편집·재정의 복원·연결 해제는 해당 액터의 디테일에서 진행하세요. 행동 배열을 바꾸면 그 배열 전체가 재정의됩니다.",owner[@"instanceId"]];else if(_prefabSource)_ownership.stringValue=@"프로젝트 공용 프리팹 원본 소유 · 적용 시 모든 사용처를 함께 검증합니다.";}
    if(index<0 || index>=rows.count){_usageText.string=@"저장된 프로젝트 기준 사용처 · 선택한 함수가 없습니다.";_detail.stringValue=self.projectScope?@"프로젝트 공용 함수를 추가하면 모든 레벨에서 호출할 수 있습니다. 공용 함수 32개·512 KiB 한도이며 인자·지역값만 직접 사용합니다. 적용 시 현재 행동과 모든 레벨의 참조를 함께 검사합니다.":@"추가 버튼으로 새 항목을 만드세요.";return;}
    NSDictionary *row=rows[index];
    if(self.projectScope){
        NSMutableString *usage=[NSMutableString stringWithString:@"저장된 프로젝트 기준 사용처 · 적용 전 초안과 다를 수 있습니다.\n"];
        for(NSDictionary *u in _usage)if([u[@"functionId"] isEqual:row[@"id"]]){
            for(NSDictionary *level in u[@"levels"])[usage appendFormat:@"사용 레벨: %@\n",level[@"name"]];
            for(NSDictionary *ref in u[@"references"])[usage appendFormat:@"%@ · %@ · %@\n",[ref[@"scope"] isEqual:@"project"]?@"프로젝트 공용":[ref[@"scope"] isEqual:@"prefab"]?[NSString stringWithFormat:@"프리팹 · %@",ref[@"prefabName"] ?: ref[@"prefabId"]]:ref[@"levelName"],ref[@"ownerName"],ref[@"path"]];
        }_usageText.string=usage;
        _detail.stringValue=@"모든 사용 레벨에 함께 적용합니다. 공용 함수 32개·512 KiB 한도입니다. 다른 레벨의 호출이 깨지면 전체 변경을 거부하고 초안을 유지합니다. 호환되지 않는 변경은 복제 → 레벨별 호출 교체 → 이전 함수 삭제 순서로 진행하세요.";return;
    }
    if(_tabs.selectedSegment==4){_detail.stringValue=[NSString stringWithFormat:@"상태 변수: %@ · 초기 leaf: %@\n상태 %lu개 · 전이 %lu개. 상태 탭에서 parentId 계층과 진입/종료 행동을 편집하고, 전이 탭에서 이벤트·조건·행동·우선순위를 구성합니다.",row[@"variable"] ?: @"",row[@"initial"] ?: @"",(unsigned long)[row[@"states"] count],(unsigned long)[row[@"transitions"] count]];return;}
    if(_tabs.selectedSegment==3){_detail.stringValue=[NSString stringWithFormat:@"현재 레벨의 재사용 함수 · 인자 %lu개 · 지역 변수 %lu개\n함수 이름·순서를 바꿔도 ID 연결을 유지합니다. 삭제·자료형 변경 시 호출 연결을 확인하세요.",(unsigned long)[row[@"parameters"] count],(unsigned long)[row[@"locals"] count]];return;}
    if(_tabs.selectedSegment==2){_detail.stringValue=[NSString stringWithFormat:@"신호: %@ · 자료형: %@\n수신 규칙의 ‘이벤트 값 → 신호로 받은 값’에서 발생 시점의 값을 읽습니다. 이름과 자료형은 이 레벨에서 공유합니다.",row[@"name"],variableTypeLabel(_catalog,row[@"type"])];return;}
    _detail.stringValue=_tabs.selectedSegment==0?[NSString stringWithFormat:@"참조: %@\n자료형: %@ · 초기값: %@\n게임 변수 ID와 초기값·상태 목록은 다른 레벨에서도 동일해야 합니다.",VRVariableReference(row),variableTypeLabel(_catalog,row[@"type"]),row[@"initial"]]:
        [NSString stringWithFormat:@"이벤트: %@ · 조건 %lu개 · 행동 %lu개\n규칙은 목록 순서대로 실행됩니다.",VRBehaviorDescriptor(_catalog[@"events"],row[@"event"][@"type"])[@"label"] ?: row[@"event"][@"type"],(unsigned long)[row[@"conditions"] count],(unsigned long)[row[@"actions"] count]];
}
- (void)openItem:(BOOL)add {
    NSString *key=self.key;BOOL signal=[key isEqual:@"signals"],function=[key isEqual:@"functions"],stateMachine=[key isEqual:@"stateMachines"];
    if(!_logic[key])_logic[key]=[NSMutableArray array];
    NSMutableArray *rows=self.projectScope?_projectFunctions:_logic[key];NSInteger index=add?(NSInteger)rows.count:_list.indexOfSelectedItem;
    if(index<0 || (!add && index>=rows.count))return;
    if(add && rows.count>=(stateMachine?16:(signal||function)?32:128)){[self showError:stateMachine?@"상태 머신은 16개까지입니다.":(signal||function)?@"신호와 함수는 각각 최대 32개입니다.":@"변수와 규칙은 각각 최대 128개입니다."];return;}
    if(stateMachine){
        NSMutableDictionary *candidate=VRBehaviorCopy(_logic);if(!candidate[@"stateMachines"])candidate[@"stateMachines"]=[NSMutableArray array];
        NSDictionary *machine;
        if(add){NSString *machineID=graphID(candidate[@"stateMachines"],@"fsm"),*variableID=graphID(candidate[@"variables"],@"fsm-state");
            NSArray *stateIDs=@[@"idle",@"active"];[candidate[@"variables"] addObject:[@{@"id":variableID,@"name":@"새 상태 머신 상태",@"scope":@"level",@"type":@"string",@"initial":@"idle",@"options":stateIDs} mutableCopy]];
            machine=@{@"id":machineID,@"name":@"새 상태 머신",@"variable":[@"level:" stringByAppendingString:variableID],@"initial":@"idle",@"states":@[
                @{@"id":@"idle",@"name":@"대기",@"parentId":@"",@"onEnter":@[],@"onExit":@[]},@{@"id":@"active",@"name":@"활성",@"parentId":@"",@"onEnter":@[],@"onExit":@[]}],@"transitions":@[]};
        }else machine=rows[index];
        _child=[[VRStateMachineEditor alloc] initWithMachine:machine logic:candidate adding:add scene:_scene levels:_levels catalog:_catalog projectFunctions:_projectFunctions];
        __weak VRLogicEditor *weak=self;_child.submit=^NSString *(NSDictionary *value){VRLogicEditor *self=weak;if(!self)return @"상태 머신 편집기가 닫혔습니다.";self->_logic=VRBehaviorCopy(value[@"logic"]);[self refresh:nil];[self->_list selectItemAtIndex:index];[self select:nil];[self->_child finish];return nil;};
        [self.window beginSheet:_child.window completionHandler:nil];return;
    }
    BOOL variable=[key isEqual:@"variables"];
    NSDictionary *value=add ? variable ? @{@"id":VRBehaviorID(@"var_"),@"name":@"새 변수",@"scope":@"level",@"type":@"boolean",@"initial":@NO} : signal ? @{@"name":@"새 신호",@"type":@"number"} : function ? @{@"id":VRBehaviorID(@"function_"),@"name":@"새 함수",@"parameters":@[],@"locals":@[],@"returnType":@"void",@"actions":@[]} :
        @{@"id":VRBehaviorID(@"rule_"),@"name":@"새 규칙",@"event":@{@"type":@"start"},@"conditions":@[],@"actions":@[],@"once":@NO} : rows[index];
    _child=function?[[VRFunctionEditor alloc] initWithFunction:value logic:_logic scene:_scene levels:_levels catalog:_catalog projectFunctions:_projectFunctions projectScope:self.projectScope]:variable?[[VRVariableEditor alloc] initWithVariable:value scene:_scene catalog:_catalog]:signal?[[VRSignalEditor alloc] initWithSignal:value catalog:_catalog]:
        [[VRRuleEditor alloc] initWithRule:value scene:_scene levels:_levels variables:[(_logic[@"variables"] ?: @[]) arrayByAddingObjectsFromArray:_scene[@"prefabExternalVariables"] ?: @[]] signals:[(_logic[@"signals"] ?: @[]) arrayByAddingObjectsFromArray:_scene[@"prefabExternalSignals"] ?: @[]] catalog:_catalog];
    if([_child isKindOfClass:VRRuleEditor.class]){[(VRRuleEditor *)_child setProjectFunctions:_projectFunctions];[(VRRuleEditor *)_child setLogicContext:_logic];}
    __weak VRLogicEditor *weak=self;
    _child.submit=^NSString *(NSDictionary *value){
        VRLogicEditor *self=weak;if(!self)return @"편집기가 닫혔습니다.";
        if(!add && signal && ![value[@"name"] isEqual:rows[index][@"name"]] && (self->_prefabSource || self->_prefabOwners[@"signals"][rows[index][@"name"]]))return @"프리팹 신호 이름은 식별자입니다. 새 신호를 만들고 참조를 옮긴 뒤 이전 항목을 삭제하세요.";
        if(!add && variable && (self->_prefabSource || self->_prefabOwners[@"variables"][VRVariableReference(rows[index])]) && ![VRVariableReference(value) isEqual:VRVariableReference(rows[index])])return @"프리팹 변수의 범위·소유자·ID는 재정의로 바꿀 수 없습니다. 원본에서 편집하세요.";
        if(signal)for(NSUInteger i=0;i<rows.count;i++)if((add || i!=index) && [rows[i][@"name"] isEqual:value[@"name"]])return @"이미 선언한 신호 이름입니다.";
        if(add)[rows addObject:VRBehaviorCopy(value)];else rows[index]=VRBehaviorCopy(value);
        [self refresh:nil];[self->_list selectItemAtIndex:index];[self select:nil];[self->_child finish];return nil;
    };
    [self.window beginSheet:_child.window completionHandler:nil];
}
- (void)duplicateFunction:(id)sender {
    if(_tabs.selectedSegment!=3)return;NSMutableArray *rows=[self rows];NSInteger index=_list.indexOfSelectedItem;
    if(index<0 || index>=rows.count)return;if(rows.count>=32){[self showError:@"이 범위의 함수는 최대 32개입니다."];return;}
    [rows addObject:VRBehaviorCopy(VRBehaviorDuplicateFunction(rows[index],self.projectScope))];[self refresh:nil];[_list selectItemAtIndex:rows.count-1];[self select:nil];
}
- (void)add:(id)s{[self openItem:YES];}
- (void)edit:(id)s{[self openItem:NO];}
- (void)remove:(id)s {
    NSInteger index=_list.indexOfSelectedItem;NSMutableArray *rows=[self rows];
    if(index>=0 && index<rows.count)[rows removeObjectAtIndex:index];[self refresh:nil];
}
- (void)move:(NSInteger)delta {
    NSInteger from=_list.indexOfSelectedItem,to=from+delta;NSMutableArray *rows=[self rows];
    if(from<0 || to<0 || to>=rows.count)return;[rows exchangeObjectAtIndex:from withObjectAtIndex:to];[self refresh:nil];[_list selectItemAtIndex:to];[self select:nil];
}
- (void)up:(id)s{[self move:-1];}
- (void)down:(id)s{[self move:1];}
- (NSDictionary *)draftWithError:(NSString **)error {
    NSString *issue=VRBehaviorProjectError(_logic,_catalog,_scene,_projectFunctions);if(issue){if(error)*error=issue;return nil;}
    return VRBehaviorPromoteLogicInScene(_logic,_scene);
}
@end
