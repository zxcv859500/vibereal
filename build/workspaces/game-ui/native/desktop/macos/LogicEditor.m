#import "LogicEditor.h"
#import "WorkspaceChrome.h"
#import "ExpressionEditor.h"
#import "FunctionEditor.h"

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
static NSString *variableTypeLabel(NSDictionary *catalog, NSString *type) {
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
    NSMutableArray *fields=[NSMutableArray arrayWithObjects:field(@"name",@"이름",@"string"),
        choiceField(@"scope",@"범위",_catalog[@"variableScopes"]),choiceField(@"type",@"자료형",_catalog[@"variableTypes"]),nil];
    if ([_variable[@"scope"] isEqual:@"game"])
        [fields addObject:@{@"key":@"id",@"label":@"공유 식별자 (ID)",@"type":@"string",@"maxLength":@64}];
    if ([_variable[@"scope"] isEqual:@"entity"]) [fields addObject:field(@"owner",@"소유 액터",@"actor")];
    NSString *type=_variable[@"type"];
    NSMutableDictionary *initial=[field(@"initial",@"초기값",[type isEqual:@"actor"]?@"actorInitial":type) mutableCopy];
    if ([type isEqual:@"number"]) { initial[@"min"]=@(-1e6);initial[@"max"]=@(1e6); }
    if ([type isEqual:@"string"]) initial[@"maxLength"]=@160;
    [fields addObject:initial];
    NSMutableDictionary *values=[_variable mutableCopy];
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
        _variable[@"initial"]=[_variable[@"type"] isEqual:@"actor"] ? NSNull.null : [_variable[@"type"] isEqual:@"boolean"] ? @NO : [_variable[@"type"] isEqual:@"number"] ? @0 : @"";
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
}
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
    if(![_rule[@"actions"] count]){if(error)*error=@"행동을 하나 이상 추가하세요.";return nil;}
    NSMutableDictionary *value=VRBehaviorCopy(_rule);[value addEntriesFromDictionary:identity];
    NSMutableDictionary *trigger=[event mutableCopy];trigger[@"type"]=_event.selectedItem.representedObject;value[@"event"]=trigger;
    NSMutableDictionary *logic=VRBehaviorCopy(self.logicContext ?: @{@"variables":_variables,@"signals":_signals});logic[@"rules"]=@[value];
    NSString *issue=VRBehaviorProjectError(logic,_catalog,_scene,self.projectFunctions ?: @[]);
    if(issue){if(error)*error=issue;return nil;}return value;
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
        NSArray *tabs=[catalog[@"version"] integerValue]>=3?@[@"변수",@"규칙",@"신호",@"함수"]:catalog[@"expressions"]?@[@"변수",@"규칙",@"신호"]:@[@"변수",@"규칙"];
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
- (NSString *)key{return _tabs.selectedSegment==0?@"variables":_tabs.selectedSegment==1?@"rules":_tabs.selectedSegment==2?@"signals":@"functions";}
- (NSArray *)projectFunctions{return VRBehaviorCopy(_projectFunctions);}
- (void)configurePrefabSource {_prefabSource=YES;_functionScope.selectedSegment=0;self.window.title=@"프리팹 원본 · 동작";_intro.stringValue=@"원본 소유 상태·규칙·신호·함수입니다. 각 인스턴스는 독립 상태로 실행합니다. 외부 상태·액터·신호는 입력으로 연결하세요. 프로젝트 공용 함수는 호출만 가능하며 공용 원본은 레벨 행동 창에서 편집합니다.";[self refresh:nil];}
- (void)setPrefabOwnership:(NSDictionary *)owners {_prefabOwners=owners;[self select:nil];}
- (BOOL)projectScope{return !_prefabSource && _tabs.selectedSegment==3 && _functionScope.selectedSegment==1;}
- (NSMutableArray *)rows{return self.projectScope?_projectFunctions:_logic[self.key];}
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
    if(_tabs.selectedSegment==3){_detail.stringValue=[NSString stringWithFormat:@"현재 레벨의 재사용 함수 · 인자 %lu개 · 지역 변수 %lu개\n함수 이름·순서를 바꿔도 ID 연결을 유지합니다. 삭제·자료형 변경 시 호출 연결을 확인하세요.",(unsigned long)[row[@"parameters"] count],(unsigned long)[row[@"locals"] count]];return;}
    if(_tabs.selectedSegment==2){_detail.stringValue=[NSString stringWithFormat:@"신호: %@ · 자료형: %@\n수신 규칙의 ‘이벤트 값 → 신호로 받은 값’에서 발생 시점의 값을 읽습니다. 이름과 자료형은 이 레벨에서 공유합니다.",row[@"name"],variableTypeLabel(_catalog,row[@"type"])];return;}
    _detail.stringValue=_tabs.selectedSegment==0?[NSString stringWithFormat:@"참조: %@\n자료형: %@ · 초기값: %@\n게임 변수 ID와 초기값·상태 목록은 다른 레벨에서도 동일해야 합니다.",VRVariableReference(row),variableTypeLabel(_catalog,row[@"type"]),row[@"initial"]]:
        [NSString stringWithFormat:@"이벤트: %@ · 조건 %lu개 · 행동 %lu개\n규칙은 목록 순서대로 실행됩니다.",VRBehaviorDescriptor(_catalog[@"events"],row[@"event"][@"type"])[@"label"] ?: row[@"event"][@"type"],(unsigned long)[row[@"conditions"] count],(unsigned long)[row[@"actions"] count]];
}
- (void)openItem:(BOOL)add {
    NSString *key=self.key;BOOL signal=[key isEqual:@"signals"],function=[key isEqual:@"functions"];
    if(!_logic[key])_logic[key]=[NSMutableArray array];
    NSMutableArray *rows=self.projectScope?_projectFunctions:_logic[key];NSInteger index=add?(NSInteger)rows.count:_list.indexOfSelectedItem;
    if(index<0 || (!add && index>=rows.count))return;
    if(add && rows.count>=((signal||function)?32:128)){[self showError:(signal||function)?@"신호와 함수는 각각 최대 32개입니다.":@"변수와 규칙은 각각 최대 128개입니다."];return;}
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
