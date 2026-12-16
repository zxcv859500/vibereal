#import "ActionTree.h"
#import "WorkspaceChrome.h"
#import "SpawnForm.h"
static id emptyValue(NSString *type) {return [type isEqual:@"boolean"]?@NO:[type isEqual:@"string"]?@"":[type isEqual:@"actor"]?@{@"kind":@"actor",@"actor":@""}:@0;}
static NSArray *choices(NSArray *descriptors) {NSMutableArray *out=[NSMutableArray array];for(NSDictionary *d in descriptors)[out addObject:@{@"value":d[@"id"],@"label":d[@"label"] ?: d[@"name"] ?: d[@"id"]}];return out;}
static NSPopUpButton *preservedChoices(NSArray *options,id selected) {NSMutableArray *all=[options mutableCopy];if(selected && ![all filteredArrayUsingPredicate:[NSPredicate predicateWithFormat:@"value == %@",selected]].count)[all addObject:@{@"value":selected,@"label":[@"확인 필요 · " stringByAppendingString:[selected description]]}];return VRBehaviorChoices(all,selected);}
static BOOL invalidTimelineVector(NSDictionary *action) {
    id value=action[@"value"];
    return [@[@"tweenMove",@"tweenRotate"] containsObject:action[@"type"]] && value &&
        (![value isKindOfClass:NSArray.class] || [value count]!=3);
}
static NSDictionary *collectionElement(NSDictionary *variable) {
    NSString *type=variable[@"type"];id rawSchema=variable[@"typeSchema"];if(![rawSchema isKindOfClass:NSDictionary.class])return nil;
    NSDictionary *schema=rawSchema;id rawRoot=schema[@"root"];if(![rawRoot isKindOfClass:NSDictionary.class])return nil;NSDictionary *root=rawRoot;
    if(![@[@"array",@"map"] containsObject:type] || ![schema[@"version"] isEqual:@1] || ![root[@"kind"] isEqual:type])return nil;
    NSDictionary *element=root[[type isEqual:@"array"]?@"items":@"values"];
    return [element isKindOfClass:NSDictionary.class]?element:nil;
}
static BOOL descriptorMatchesVariable(NSDictionary *descriptor,NSDictionary *variable) {
    NSString *kind=descriptor[@"kind"];
    if(![kind isKindOfClass:NSString.class])return NO;
    if([@[@"boolean",@"number",@"string"] containsObject:kind])return [variable[@"type"] isEqual:kind] && !variable[@"typeSchema"];
    id rawSchema=variable[@"typeSchema"];if(![rawSchema isKindOfClass:NSDictionary.class])return NO;NSDictionary *schema=rawSchema;
    return [variable[@"type"] isEqual:kind] && [schema[@"version"] isEqual:@1] && [schema[@"root"] isEqual:descriptor];
}
static NSDictionary *choiceField(NSString *key,NSString *label,NSArray *options,BOOL optional) {
    NSMutableDictionary *field=[@{@"key":key,@"label":label,@"type":@"enum",@"options":options ?: @[]} mutableCopy];
    if(optional)field[@"optional"]=@YES;return field;
}
static NSArray *variableChoices(NSArray *variables,BOOL(^matches)(NSDictionary *),NSString *selected) {
    NSMutableArray *out=[NSMutableArray array];
    for(NSDictionary *variable in variables)if(matches(variable)) {
        NSString *reference=VRVariableReference(variable);
        [out addObject:@{@"value":reference,@"label":[NSString stringWithFormat:@"%@ · %@",variable[@"name"] ?: reference,reference]}];
    }
    if(selected.length && ![out filteredArrayUsingPredicate:[NSPredicate predicateWithFormat:@"value == %@",selected]].count)
        [out addObject:@{@"value":selected,@"label":[@"확인 필요 · " stringByAppendingString:selected]}];
    return out;
}

@implementation VRActionProperties {
    NSMutableDictionary *_value;NSDictionary *_context;NSArray *_levels;
    NSPopUpButton *_kind,*_function,*_result,*_signal,*_scope;NSStackView *_fields;
    VRBehaviorForm *_form,*_taskForm;VRSpawnForm *_spawnForm;VRExpressionInput *_input;NSMutableArray *_arguments,*_argumentInputs;NSMutableIndexSet *_removed;BOOL _scopeEdited;
}
- (instancetype)initWithAction:(NSDictionary *)action context:(NSDictionary *)context levels:(NSArray *)levels {
    if((self=[super initWithTitle:@"행동 속성" size:NSMakeSize(720,650)])) {
        _value=VRBehaviorCopy(action);_context=context;_levels=levels;
        NSMutableArray *types=[NSMutableArray array];for(NSDictionary *d in context[@"catalog"][@"actions"])if((![d[@"functionOnly"] boolValue] || context[@"function"]) && !([context[@"projectFunction"] boolValue] && [@[@"emit",@"portal",@"impulse",@"applyForce",@"setVelocity",@"setAngularVelocity",@"respawn",@"setRespawnPoint",@"playAudio",@"stopAudio",@"navigate"] containsObject:d[@"id"]]) && !([context[@"uiAction"] boolValue] && [@[@"playAudio",@"stopAudio",@"navigate"] containsObject:d[@"id"]]))[types addObject:d];
        _kind=preservedChoices(choices(types),action[@"type"]);_kind.target=self;_kind.action=@selector(kindChanged:);_kind.identifier=@"action-type";
        [self.body addArrangedSubview:_kind];VRFullWidth(_kind,self.body);
        _fields=VRStack(NSUserInterfaceLayoutOrientationVertical,10);NSScrollView *scroll=VRBehaviorScroll(_fields);[scroll.heightAnchor constraintEqualToConstant:470].active=YES;[self.body addArrangedSubview:scroll];VRFullWidth(scroll,self.body);[self rebuild];
    }return self;
}
- (void)rebuild {
    for(NSView *v in _fields.arrangedSubviews.copy)[v removeFromSuperview];_form=nil;_taskForm=nil;_spawnForm=nil;_input=nil;_function=nil;_result=nil;_signal=nil;_scope=nil;_scopeEdited=NO;
    NSString *type=_value[@"type"];NSMutableArray *fields=nil;
    if([type isEqual:@"spawn"]) {
        _spawnForm=[[VRSpawnForm alloc] initWithAction:_value context:_context levels:_levels];__weak VRActionProperties *weak=self;
        _spawnForm.reportError=^(NSString *message){[weak showError:message];};[_fields addArrangedSubview:_spawnForm];VRFullWidth(_spawnForm,_fields);return;
    }
    if([type isEqual:@"forEach"]) {
        NSArray *variables=_context[@"variables"] ?: @[];NSString *sourceRef=_value[@"variable"] ?: @"";
        if(!_value[@"variable"])_value[@"variable"]=@"";
        NSArray *sources=variableChoices(variables,^BOOL(NSDictionary *v){return collectionElement(v)!=nil;},sourceRef);
        if(!sourceRef.length && sources.count){sourceRef=sources[0][@"value"];_value[@"variable"]=sourceRef;}
        fields=[NSMutableArray arrayWithObject:choiceField(@"variable",@"순회 배열·맵 변수",sources,NO)];
        NSDictionary *source=VRReferencedVariable(variables,sourceRef),*element=collectionElement(source);
        NSArray *items=variableChoices(variables,^BOOL(NSDictionary *v){return element && descriptorMatchesVariable(element,v);},_value[@"itemVariable"] ?: @"");
        NSArray *indices=variableChoices(variables,^BOOL(NSDictionary *v){return [v[@"type"] isEqual:@"number"] && !v[@"typeSchema"];},_value[@"indexVariable"] ?: @"");
        NSMutableDictionary *itemField=[choiceField(@"itemVariable",@"원소 값 저장 변수",items,NO) mutableCopy];
        NSMutableDictionary *indexField=[choiceField(@"indexVariable",@"0 기반 인덱스 저장 변수",indices,NO) mutableCopy];
        if(!_value[@"itemVariable"] && items.count)itemField[@"default"]=items[0][@"value"];
        if(!_value[@"indexVariable"] && indices.count)indexField[@"default"]=indices[0][@"value"];
        [fields addObjectsFromArray:@[itemField,indexField]];
        if([source[@"type"] isEqual:@"map"] || _value[@"keyVariable"]) {
            NSArray *keys=variableChoices(variables,^BOOL(NSDictionary *v){return [v[@"type"] isEqual:@"string"] && !v[@"typeSchema"];},_value[@"keyVariable"] ?: @"");
            NSMutableArray *keyOptions=[NSMutableArray arrayWithObject:@{@"value":@"",@"label":@"지정 안 함"}];[keyOptions addObjectsFromArray:keys];
            NSMutableDictionary *keyField=[choiceField(@"keyVariable",@"맵 키 저장 변수",keyOptions,YES) mutableCopy];
            if([source[@"type"] isEqual:@"map"] && !_value[@"keyVariable"] && keys.count)keyField[@"default"]=keys[0][@"value"];
            [fields addObject:keyField];
        }
        if(!source)[_fields addArrangedSubview:[NSTextField wrappingLabelWithString:@"먼저 descriptor가 있는 배열·맵 변수를 선택하세요."]];
        [_fields addArrangedSubview:[NSTextField wrappingLabelWithString:[source[@"type"] isEqual:@"map"]?@"맵은 문자열 키 순으로 snapshot 순회합니다. 본문은 기다림·작업 제어·함수 호출·액터 수명 변경 없이 실행합니다.":@"배열은 최대 128개를 snapshot 순회합니다. 인덱스는 0부터 시작하며 본문은 동기 실행합니다."]];
    }
    if([type isEqual:@"destroy"])[_fields addArrangedSubview:[NSTextField wrappingLabelWithString:@"대상과 자식 계층을 삭제합니다. 없음(null)이나 이미 삭제된 대상은 아무 작업도 하지 않습니다. 삭제 후 액터 참조는 사라진 대상을 계속 나타내며 다른 액터를 가리키지 않습니다."]];
    if([type isEqual:@"active"])[_fields addArrangedSubview:[NSTextField wrappingLabelWithString:@"살아 있는 대상의 활성 상태를 바꿉니다. 부모가 비활성이면 자식도 실행·표시되지 않습니다. 이미 같은 상태이면 변경하지 않습니다. 없음(null)이나 삭제된 대상은 사용할 수 없습니다."]];
    BOOL task=[type isEqual:@"startTask"];
    if(task || [type isEqual:@"call"]) {
        if(task) {
            [_fields addArrangedSubview:[NSTextField wrappingLabelWithString:@"반환값 없는 함수를 독립 작업으로 예약하고 다음 행동을 계속합니다. 이름과 소유자가 같으면 이전 흐름 전체를 취소합니다. 이름의 공백·대소문자는 구분하며, 소유자는 취소 범위이고 함수 인자는 따로 연결합니다. 레벨 이탈·승패·중지 시 작업을 모두 취소합니다."]];
            NSArray *fields=[VRBehaviorDescriptor(_context[@"catalog"][@"actions"],type)[@"fields"] filteredArrayUsingPredicate:[NSPredicate predicateWithFormat:@"key IN %@",@[@"name",@"target"]]];
            _taskForm=[[VRBehaviorForm alloc] initWithFields:fields values:_value scene:_context[@"scene"] levels:_levels variables:_context[@"variables"] expressionContext:_context];[_fields addArrangedSubview:_taskForm];VRFullWidth(_taskForm,_fields);
            if(_value[@"result"])[_fields addArrangedSubview:VRBehaviorButton(@"기존 결과 저장 명시적으로 제거",self,@selector(removeTaskResult:))];
        }
        NSArray *scopeChoices=[_context[@"projectFunction"] boolValue]?@[@{@"value":@"project",@"label":@"프로젝트 공용"}]:@[@{@"value":@"level",@"label":@"현재 레벨"},@{@"value":@"project",@"label":@"프로젝트 공용"}];
        _scope=preservedChoices(scopeChoices,_value[@"scope"] ?: @"level");_scope.identifier=@"call-scope";_scope.target=self;_scope.action=@selector(functionChanged:);[_fields addArrangedSubview:_scope];VRFullWidth(_scope,_fields);
        NSString *scope=_value[@"scope"] ?: @"level";
        NSArray *functions=[scope isEqual:@"project"]?_context[@"projectFunctions"]:_context[@"functions"];
        if(task)functions=[functions filteredArrayUsingPredicate:[NSPredicate predicateWithFormat:@"returnType == 'void'"]];
        _function=preservedChoices(choices(functions),_value[@"function"] ?: @"");_function.identifier=@"call-function";_function.target=self;_function.action=@selector(functionChanged:);[_fields addArrangedSubview:_function];VRFullWidth(_function,_fields);
        NSDictionary *f=VRBehaviorCalledFunction(_value,_context);
        _arguments=VRBehaviorCopy(_value[@"arguments"] ?: @[]);_argumentInputs=[NSMutableArray array];_removed=[NSMutableIndexSet indexSet];
        // Existing mappings retain array order and IDs, including obsolete or duplicate bindings.
        for(NSUInteger pi=0;pi<[f[@"parameters"] count];pi++) {NSDictionary *p=f[@"parameters"][pi];if(![_arguments filteredArrayUsingPredicate:[NSPredicate predicateWithFormat:@"parameter == %@",p[@"id"]]].count) {NSButton *add=VRBehaviorButton([NSString stringWithFormat:@"빠진 인자 연결 추가 · %@",p[@"name"]],self,@selector(addArgument:));add.tag=pi;[_fields addArrangedSubview:add];}}
        for(NSUInteger i=0;i<_arguments.count;i++) {
            NSDictionary *arg=_arguments[i],*p=VRBehaviorDescriptor(f[@"parameters"],arg[@"parameter"]);
            [_fields addArrangedSubview:[NSTextField wrappingLabelWithString:[NSString stringWithFormat:@"%@ · %@%@",p[@"name"] ?: @"확인 필요 · 사라진 인자",arg[@"parameter"] ?: @"없음",[p[@"requiresCollision"] boolValue]?@" · 충돌체 필요":@""]]];
            NSString *expected=p[@"type"] ?: VRExpressionType(arg[@"value"],_context,nil) ?: @"scalar";
            VRExpressionInput *input=[[VRExpressionInput alloc] initWithValue:arg[@"value"] expectedType:expected options:nil context:_context nodeMode:NO];input.identifier=[@"call-argument:" stringByAppendingString:arg[@"parameter"] ?: @""];
            [_fields addArrangedSubview:input];VRFullWidth(input,_fields);[_argumentInputs addObject:input];
            NSButton *remove=VRBehaviorButton(@"이 인자 연결 제거",self,@selector(removeArgument:));remove.tag=i;[_fields addArrangedSubview:remove];
        }
        if(!task) {
            NSMutableArray *destinations=[NSMutableArray arrayWithObject:@{@"value":@"",@"label":@"반환값 버리기"}];
            for(NSDictionary *v in _context[@"variables"])if([v[@"type"] isEqual:f[@"returnType"]])[destinations addObject:@{@"value":VRVariableReference(v),@"label":v[@"name"]}];
            _result=preservedChoices(destinations,_value[@"result"] ?: @"");_result.identifier=@"call-result";[_fields addArrangedSubview:VRLabel(@"반환값",12,NSFontWeightMedium)];[_fields addArrangedSubview:_result];VRFullWidth(_result,_fields);
        }
        [_fields addArrangedSubview:[NSTextField wrappingLabelWithString:task?@"인자 값은 시작할 때 한 번 계산해 복사합니다. 호출자의 이벤트·지역값을 공유하지 않습니다. 사라진 인자 연결은 명시적으로 제거하세요.":@"인자 값은 호출 시 한 번 계산해 복사합니다. 함수가 기다리거나 보간하면 호출자도 그 자리에서 기다립니다. 결과는 반환할 때 한 번 저장하며 취소된 흐름의 결과는 저장하지 않습니다. 사라진 인자 연결은 명시적으로 제거하세요."]];return;
    }
    if([type isEqual:@"if"] || [type isEqual:@"return"]) {
        NSString *expected=[type isEqual:@"if"]?@"boolean":_context[@"function"][@"returnType"];
        if([expected isEqual:@"void"]) {
            if(_value[@"value"])[_fields addArrangedSubview:VRBehaviorButton(@"기존 반환값 명시적으로 제거",self,@selector(removeReturnValue:))];
            [_fields addArrangedSubview:[NSTextField wrappingLabelWithString:@"현재 함수만 끝내고 호출한 곳으로 돌아갑니다."]];return;
        }
        _input=[[VRExpressionInput alloc] initWithValue:_value[[type isEqual:@"if"]?@"condition":@"value"] expectedType:expected ?: @"scalar" options:nil context:_context nodeMode:NO];[_fields addArrangedSubview:_input];VRFullWidth(_input,_fields);
        [_fields addArrangedSubview:[NSTextField wrappingLabelWithString:[type isEqual:@"if"]?@"참·거짓 갈래의 행동은 공용 행동 트리에서 추가·편집합니다.":@"이 값으로 현재 함수만 끝냅니다."]];return;
    }
    if(![type isEqual:@"forEach"])fields=[VRBehaviorDescriptor(_context[@"catalog"][@"actions"],type)[@"fields"] mutableCopy];
    if(invalidTimelineVector(_value)) {
        [_fields addArrangedSubview:[NSTextField wrappingLabelWithString:@"기존 XYZ 값의 형식이 잘못되어 그대로 보존했습니다. 세 축을 새로 입력하려면 명시적으로 초기화하세요."]];
        [_fields addArrangedSubview:VRBehaviorButton(@"잘못된 XYZ 값 명시적으로 초기화",self,@selector(resetTimelineVector:))];
        fields=[[fields filteredArrayUsingPredicate:[NSPredicate predicateWithFormat:@"key != 'value'"]] mutableCopy];
    }
    if([type isEqual:@"wait"])[_fields addArrangedSubview:[NSTextField wrappingLabelWithString:@"현재 호출자까지 포함한 실행 흐름을 기다립니다. 다른 규칙·작업·게임은 계속됩니다. 0초도 다음 행동 틱에 재개하며 일시 정지 중 시간은 흐르지 않습니다. 익명 흐름은 이름으로 취소할 수 없으므로 개별 취소가 필요하면 작업 시작을 사용하세요. 레벨 이탈·승패·중지 시 취소합니다."]];
    if([type isEqual:@"cancelTask"])[_fields addArrangedSubview:[NSTextField wrappingLabelWithString:@"현재 레벨에서 같은 소유자와 정확히 같은 이름의 작업 흐름 전체를 취소합니다. 아직 없는 이름도 사용할 수 있으며 없으면 아무 일도 하지 않습니다. 적용한 상태는 유지하고 뒤 행동·반환값 저장은 버립니다. 자기 작업 취소는 즉시 현재 흐름도 끝냅니다."]];
    if([@[@"tweenMove",@"tweenRotate"] containsObject:type])[_fields addArrangedSubview:[NSTextField wrappingLabelWithString:@"현재 로컬 변환에서 목표로 보간하고 호출자도 완료까지 기다립니다. 0초는 즉시 적용합니다. 나무·바위·등불·발판·관문·일반 엔티티 중 조작 컴포넌트와 동적 강체가 없는 대상만 지원합니다. 함수 액터 인자는 ‘변환 보간 가능’을 요구하세요. 같은 축 종류의 새 이동/회전은 이전 보간의 흐름 전체를 취소하고 현재 값은 유지합니다. 회전은 XYZ 각도 수치 보간이며 최단 경로가 아닙니다. 레벨 이탈·승패·중지 시 모두 취소합니다."]];
    if([type isEqual:@"emit"]) {
        BOOL ui=[_context[@"uiAction"] boolValue];
        NSMutableArray *signals=[NSMutableArray arrayWithObject:@{@"value":@"",@"label":ui?@"공개 신호 선택":@"선언하지 않은 신호 · 이름 직접 입력"}];NSString *selected=@"";
        for(NSDictionary *s in _context[@"signals"]) {[signals addObject:@{@"value":s[@"name"],@"label":s[@"_prefabLabel"] ?: s[@"name"]}];if([s[@"name"] isEqual:_value[@"name"]])selected=s[@"name"];}
        if(ui && _value[@"name"] && !selected.length){[signals addObject:@{@"value":_value[@"name"],@"label":[@"확인 필요 · " stringByAppendingString:_value[@"name"]]}];selected=_value[@"name"];}
        _signal=VRBehaviorChoices(signals,selected);_signal.target=self;_signal.action=@selector(signalChanged:);[_fields addArrangedSubview:_signal];
        if(ui || selected.length)fields=[[fields filteredArrayUsingPredicate:[NSPredicate predicateWithFormat:@"key != 'name'"]] mutableCopy];
        if(_value[@"payload"])[_fields addArrangedSubview:VRBehaviorButton(@"기존 전달값 제거",self,@selector(removePayload:))];
    }
    NSMutableDictionary *context=[_context mutableCopy];context[@"stateAssignment"]=@([type isEqual:@"set"]);
    _form=[[VRBehaviorForm alloc] initWithFields:fields values:_value scene:_context[@"scene"] levels:_levels variables:_context[@"variables"] expressionContext:context];
    __weak VRActionProperties *weak=self;_form.changed=^(NSString *key){if([@[@"variable",@"levelId"] containsObject:key])[weak formChanged:key];};
    [_fields addArrangedSubview:_form];VRFullWidth(_form,_fields);
}
- (NSDictionary *)capture:(NSString **)error validate:(BOOL)validate {
    NSMutableDictionary *out=VRBehaviorCopy(_value);NSString *type=out[@"type"];
    if(_signal && [_context[@"uiAction"] boolValue])out[@"name"]=_signal.selectedItem.representedObject ?: @"";
    if(_spawnForm) {NSDictionary *draft=[_spawnForm draftWithError:error];if(!draft)return nil;out=VRBehaviorCopy(draft);}
    else if([type isEqual:@"call"] || [type isEqual:@"startTask"]) {
        if(_taskForm){NSDictionary *values=validate?[_taskForm valuesWithError:error]:[_taskForm draftValuesWithError:error];if(!values)return nil;[out addEntriesFromDictionary:values];}
        NSMutableArray *args=[NSMutableArray array];for(NSUInteger i=0;i<_arguments.count;i++) {if([_removed containsIndex:i])continue;VRExpressionInput *input=_argumentInputs[i];id value=[input draftValueWithError:error];if(!value)return nil;NSMutableDictionary *a=[_arguments[i] mutableCopy];a[@"value"]=value;[args addObject:a];}
        if(_scopeEdited){NSString *scope=_scope.selectedItem.representedObject;if([scope isEqual:@"level"])[out removeObjectForKey:@"scope"];else if(scope)out[@"scope"]=scope;}
        out[@"arguments"]=args;out[@"function"]=_function.selectedItem.representedObject ?: @"";
        if(_result){NSString *result=_result.selectedItem.representedObject;if(result.length)out[@"result"]=result;else[out removeObjectForKey:@"result"];}
    } else if(_input) {id value=[_input draftValueWithError:error];if(!value)return nil;out[[type isEqual:@"if"]?@"condition":@"value"]=value;}
    else if(_form) {NSDictionary *values=validate?[_form valuesWithError:error]:[_form draftValuesWithError:error];if(!values)return nil;[out addEntriesFromDictionary:values];if([type isEqual:@"forEach"]&&!values[@"keyVariable"])[out removeObjectForKey:@"keyVariable"];}
    // A malformed name is shown for repair but must not silently become its
    // description string merely by reopening or changing another field.
    if([@[@"startTask",@"cancelTask"] containsObject:type] && _value[@"name"] && ![_value[@"name"] isKindOfClass:NSString.class] &&
       [out[@"name"] isEqual:[_value[@"name"] description]])out[@"name"]=_value[@"name"];
    if(validate) {NSString *issue=VRBehaviorActionError(out,_context);if(issue){if(error)*error=issue;return nil;}}
    return out;
}
- (void)kindChanged:(id)sender {
    NSString *type=_kind.selectedItem.representedObject;if([type isEqual:_value[@"type"]])return;
    _value=[@{@"type":type} mutableCopy];if([type isEqual:@"if"]){_value[@"condition"]=@YES;_value[@"then"]=@[];_value[@"else"]=@[];}if([type isEqual:@"forEach"])_value[@"actions"]=@[];if([@[@"call",@"startTask"] containsObject:type]){_value[@"arguments"]=@[];if([_context[@"projectFunction"] boolValue])_value[@"scope"]=@"project";}if([type isEqual:@"spawn"]){_value[@"prefabId"]=@"";_value[@"bindings"]=@{@"actors":@{},@"variables":@{},@"signals":@{},@"portals":@{}};}[self rebuild];
}
- (void)functionChanged:(id)sender {
    if(sender==_scope)_scopeEdited=YES;
    NSString *error;NSDictionary *draft=[self capture:&error validate:NO];if(!draft){[self showError:error];[_function selectItemAtIndex:[_function indexOfItemWithRepresentedObject:_value[@"function"]]];[_scope selectItemAtIndex:[_scope indexOfItemWithRepresentedObject:_value[@"scope"] ?: @"level"]];_scopeEdited=NO;return;}
    _value=VRBehaviorCopy(draft);[self rebuild];[self showError:@"기존 인자 연결은 보존했습니다. 새 함수의 인자·반환 타입과 맞지 않는 항목을 수정하세요."];
}
- (void)formChanged:(NSString *)key {NSString *error;NSDictionary *draft=[self capture:&error validate:NO];if(!draft){[self showError:error];return;}_value=VRBehaviorCopy(draft);if([key isEqual:@"levelId"])[_value removeObjectForKey:@"actorId"];[self rebuild];}
- (void)signalChanged:(id)sender {NSString *error;NSDictionary *draft=[self capture:&error validate:NO];if(!draft){[self showError:error];return;}_value=VRBehaviorCopy(draft);_value[@"name"]=[_signal.selectedItem.representedObject length]?_signal.selectedItem.representedObject:@"새 신호";[self rebuild];}
- (void)removePayload:(id)sender {[_value removeObjectForKey:@"payload"];[self rebuild];}
- (void)removeReturnValue:(id)sender {[_value removeObjectForKey:@"value"];[self rebuild];}
- (void)removeTaskResult:(id)sender {NSString *error;NSDictionary *draft=[self capture:&error validate:NO];if(!draft){[self showError:error];return;}_value=VRBehaviorCopy(draft);[_value removeObjectForKey:@"result"];[self rebuild];}
- (void)resetTimelineVector:(id)sender {NSString *error;NSDictionary *draft=[self capture:&error validate:NO];if(!draft){[self showError:error];return;}_value=VRBehaviorCopy(draft);_value[@"value"]=@[@0,@0,@0];[self rebuild];}
- (void)addArgument:(NSButton *)sender {NSString *error;NSDictionary *draft=[self capture:&error validate:NO];if(!draft){[self showError:error];return;}_value=VRBehaviorCopy(draft);NSDictionary *f=VRBehaviorCalledFunction(_value,_context);if(sender.tag>=[f[@"parameters"] count])return;NSDictionary *p=f[@"parameters"][sender.tag];[_value[@"arguments"] addObject:[@{@"parameter":p[@"id"],@"value":([p[@"type"] isEqual:@"actor"] && [_context[@"projectFunction"] boolValue])?@{@"kind":@"parameter",@"parameter":@""}:emptyValue(p[@"type"])} mutableCopy]];[self rebuild];}
- (void)removeArgument:(NSButton *)sender {[_removed addIndex:sender.tag];NSString *error;NSDictionary *draft=[self capture:&error validate:NO];if(!draft){[_removed removeIndex:sender.tag];[self showError:error];return;}_value=VRBehaviorCopy(draft);[self rebuild];}
- (NSDictionary *)draftWithError:(NSString **)error {return [self capture:error validate:YES];}
@end

@interface VRActionNode:NSObject
@property NSMutableArray *block;
@property NSInteger index;
@property NSString *label;
@property NSArray *children;
@property BOOL container;
@end
@implementation VRActionNode
@end
@implementation VRActionTree {
    NSMutableArray *_rows;NSArray *_levels;NSOutlineView *_tree;VRActionNode *_root;
    VRActionProperties *_child;NSDictionary *_renderContext;
}
- (instancetype)initWithActions:(NSArray *)actions levels:(NSArray *)levels {
    if((self=[super initWithFrame:NSZeroRect])) {
        self.orientation=NSUserInterfaceLayoutOrientationVertical;self.alignment=NSLayoutAttributeLeading;self.spacing=6;_rows=VRBehaviorCopy(actions ?: @[]);_levels=levels;
        _tree=[[NSOutlineView alloc] initWithFrame:NSMakeRect(0,0,630,220)];NSTableColumn *column=[[NSTableColumn alloc] initWithIdentifier:@"action-tree"];column.width=630;[_tree addTableColumn:column];_tree.outlineTableColumn=column;_tree.headerView=nil;_tree.rowHeight=24;_tree.delegate=(id)self;_tree.dataSource=(id)self;_tree.identifier=@"action-tree";
        NSScrollView *scroll=[NSScrollView new];scroll.documentView=_tree;scroll.hasVerticalScroller=YES;scroll.hasHorizontalScroller=YES;[scroll.heightAnchor constraintEqualToConstant:220].active=YES;[self addArrangedSubview:scroll];VRFullWidth(scroll,self);
        NSStackView *buttons=VRStack(NSUserInterfaceLayoutOrientationHorizontal,6);NSArray *names=@[@"행동 추가",@"행동 편집",@"삭제",@"위로",@"아래로"],*selectors=@[@"addAction:",@"editAction:",@"remove:",@"up:",@"down:"];
        for(NSUInteger i=0;i<names.count;i++)[buttons addArrangedSubview:VRBehaviorButton(names[i],self,NSSelectorFromString(selectors[i]))];[self addArrangedSubview:buttons];[self reload];
    }return self;
}
- (NSArray *)actions{return VRBehaviorCopy(_rows);}
- (void)setContextProvider:(NSDictionary *(^)(NSString **))provider {_contextProvider=[provider copy];[self reloadContext];}
- (void)reloadContext {[self reload];}
- (VRActionNode *)container:(NSMutableArray *)block label:(NSString *)label {
    VRActionNode *node=[VRActionNode new];node.container=YES;node.block=block;node.label=label;NSMutableArray *children=[NSMutableArray array];
    for(NSUInteger i=0;i<block.count;i++) {
        NSDictionary *a=block[i];VRActionNode *item=[VRActionNode new];item.block=block;item.index=i;
        NSString *kind=a[@"type"];NSDictionary *c=_renderContext ?: @{};
        NSString *summary=[@[@"call",@"startTask"] containsObject:kind]?[NSString stringWithFormat:@"%@ · %@",[a[@"scope"] isEqual:@"project"]?@"프로젝트 공용":@"현재 레벨",VRBehaviorCalledFunction(a,c)[@"name"] ?: a[@"function"] ?: @"확인 필요"]:[kind isEqual:@"if"]?VRExpressionSummary(a[@"condition"],c):[kind isEqual:@"return"]?(a[@"value"]?VRExpressionSummary(a[@"value"],c):@"값 없음"):nil;
        if([kind isEqual:@"forEach"]) {
            NSString *reference=a[@"variable"];
            NSDictionary *source=VRReferencedVariable(c[@"variables"],reference);
            summary=[NSString stringWithFormat:@"%@%@",source[@"name"] ?: @"배열·맵 변수 확인 필요",reference.length?[NSString stringWithFormat:@" · %@",reference]:@""];
        }
        if([kind isEqual:@"wait"] || [@[@"tweenMove",@"tweenRotate"] containsObject:kind])summary=[NSString stringWithFormat:@"%@초%@",VRExpressionSummary(a[@"seconds"],c),[kind isEqual:@"wait"]?@"":[@" · " stringByAppendingString:VRExpressionSummary(a[@"target"],c)]];
        if([@[@"startTask",@"cancelTask"] containsObject:kind])summary=[NSString stringWithFormat:@"%@ · %@%@%@",[a[@"name"] description] ?: @"이름 없음",VRExpressionSummary(a[@"target"],c),summary?@" · ":@"",summary ?: @""];
        if([kind isEqual:@"spawn"])summary=VRBehaviorDescriptor(c[@"prefabs"],a[@"prefabId"])[@"name"] ?: a[@"prefabId"] ?: @"원본 선택 필요";
        if([@[@"destroy",@"active"] containsObject:kind])summary=VRExpressionSummary(a[@"target"],c);
        item.label=[NSString stringWithFormat:@"%lu. %@%@%@",(unsigned long)i+1,VRBehaviorDescriptor(c[@"catalog"][@"actions"],kind)[@"label"] ?: kind,summary?@" · ":@"",summary ?: @""];
        if([kind isEqual:@"if"])item.children=@[[self container:block[i][@"then"] label:@"참일 때"],[self container:block[i][@"else"] label:@"거짓일 때"]];
        else if([kind isEqual:@"forEach"] && [block[i][@"actions"] isKindOfClass:NSMutableArray.class])item.children=@[[self container:block[i][@"actions"] label:@"각 원소에 대해"]];
        else item.children=@[];[children addObject:item];
    }node.children=children;return node;
}
- (void)reload {_renderContext=self.contextProvider?self.contextProvider(nil):@{};NSInteger selected=_tree.selectedRow;_root=[self container:_rows label:@"행동 목록"];[_tree reloadData];[_tree expandItem:nil expandChildren:YES];if(_tree.numberOfRows)[_tree selectRowIndexes:[NSIndexSet indexSetWithIndex:MIN(MAX(0,selected),_tree.numberOfRows-1)] byExtendingSelection:NO];}
- (void)selectBlock:(NSMutableArray *)block index:(NSInteger)index {
    for(NSInteger row=0;row<_tree.numberOfRows;row++){VRActionNode *node=[_tree itemAtRow:row];if(!node.container && node.block==block && node.index==index){[_tree selectRowIndexes:[NSIndexSet indexSetWithIndex:row] byExtendingSelection:NO];[_tree scrollRowToVisible:row];break;}}
}
- (void)open:(BOOL)add {
    NSString *error;NSDictionary *context=self.contextProvider?self.contextProvider(&error):nil;if(!context){if(self.reportError)self.reportError(error ?: @"본문 문맥을 확인하세요.");return;}
    VRActionNode *node=[_tree itemAtRow:_tree.selectedRow] ?: _root;NSMutableArray *block=node.block;NSInteger index=node.container?block.count:node.index+(add?1:0);
    NSUInteger limit=([context[@"uiAction"] boolValue] && block==_rows)?16:32;
    if(!add && node.container)return;if(add && block.count>=limit){if(self.reportError)self.reportError([NSString stringWithFormat:@"이 블록에는 최대 %lu개 행동을 넣을 수 있습니다.",(unsigned long)limit]);return;}
    NSDictionary *value=add?@{@"type":@"message",@"text":@"상호작용했습니다."}:block[index];
    _child=[[VRActionProperties alloc] initWithAction:value context:context levels:_levels];__weak VRActionTree *weak=self;
    _child.submit=^NSString *(NSDictionary *value){VRActionTree *self=weak;if(!self)return @"편집기가 닫혔습니다.";
        if([context[@"uiAction"] boolValue]){NSString *issue=nil;NSDictionary *current=self.contextProvider?self.contextProvider(&issue):nil;if(!current || ![context isEqual:current])return issue ?: @"버튼의 적용 레벨 또는 프로젝트 문맥이 바뀌었습니다. 기존 초안을 보존했습니다.";}
        if(add)[block insertObject:VRBehaviorCopy(value) atIndex:index];else block[index]=VRBehaviorCopy(value);[self reload];[self selectBlock:block index:index];[self->_child finish];if(self.changed)self.changed();return nil;};
    [self.window beginSheet:_child.window completionHandler:nil];
}
- (void)addAction:(id)sender{[self open:YES];}
- (void)editAction:(id)sender{[self open:NO];}
- (void)remove:(id)sender{VRActionNode *n=[_tree itemAtRow:_tree.selectedRow];if(!n || n.container)return;[n.block removeObjectAtIndex:n.index];[self reload];if(self.changed)self.changed();}
- (void)move:(NSInteger)delta {VRActionNode *n=[_tree itemAtRow:_tree.selectedRow];NSInteger to=n.index+delta;if(!n || n.container || to<0 || to>=n.block.count)return;[n.block exchangeObjectAtIndex:n.index withObjectAtIndex:to];[self reload];[self selectBlock:n.block index:to];if(self.changed)self.changed();}
- (void)up:(id)sender{[self move:-1];}- (void)down:(id)sender{[self move:1];}
- (NSInteger)outlineView:(NSOutlineView *)view numberOfChildrenOfItem:(id)item{return item?[(VRActionNode *)item children].count:1;}
- (id)outlineView:(NSOutlineView *)view child:(NSInteger)index ofItem:(id)item{return item?[(VRActionNode *)item children][index]:_root;}
- (BOOL)outlineView:(NSOutlineView *)view isItemExpandable:(id)item{return [(VRActionNode *)item children].count>0;}
- (NSView *)outlineView:(NSOutlineView *)view viewForTableColumn:(NSTableColumn *)column item:(id)item{return [NSTextField labelWithString:[item label] ?: @""];}
@end
