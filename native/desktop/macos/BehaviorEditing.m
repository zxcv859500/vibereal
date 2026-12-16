#import "StudioInternal.h"
#import "ComponentEditor.h"
#import "ComponentTypesEditor.h"
#import "LogicEditor.h"

@implementation Studio (BehaviorEditing)
- (void)beginBehaviorEditor:(VRBehaviorWindow *)editor mode:(NSString *)mode target:(NSString *)target {
    _behaviorEditor=editor;_behaviorMode=mode;_behaviorTarget=target;
    _behaviorLevel=[(_editLevel ?: _activeLevel) copy];_behaviorSource=_scene;_behaviorRevision=[_projectRevision copy];
    __weak Studio *weak=self;
    editor.submit=^NSString *(NSDictionary *value) {
        Studio *self=weak;
        if(!self || self->_playing || ![(self->_editLevel ?: self->_activeLevel) isEqual:self->_behaviorLevel])
            return @"편집할 레벨이 바뀌었습니다. 초안을 닫고 레벨을 다시 확인하세요.";
        if(self->_behaviorRevision && ![self->_projectRevision isEqual:self->_behaviorRevision])
            return @"프로젝트 또는 다른 레벨이 변경되었습니다. 초안은 보존했습니다. 최신 프로젝트에서 다시 열어 주세요.";
        if(![self->_scene isEqual:self->_behaviorSource])
            return @"다른 작업이 장면을 변경했습니다. 기존 결과를 보존하기 위해 적용하지 않았습니다. 최신 장면에서 다시 열어 주세요.";
        if([mode isEqual:@"logic"]) {
            if(!self->_behaviorRevision.length)return @"프로젝트 수정 번호를 받지 못했습니다. 같은 버전의 앱을 다시 실행하세요.";
            NSArray *functions=[(VRLogicEditor *)self->_behaviorEditor projectFunctions];
            NSDictionary *request=@{@"type":@"logicSet",@"logic":value,@"projectFunctions":functions,@"baseProjectRevision":self->_behaviorRevision,@"levelId":self->_behaviorLevel};
            NSMutableDictionary *wire=[request mutableCopy];wire[@"ipc"]=@{@"session":@"SSSSSSSSSSSSSSSSSSSSSSSSSS",@"seq":@9007199254740991ULL};
            NSData *bytes=[NSJSONSerialization dataWithJSONObject:wire options:NSJSONWritingWithoutEscapingSlashes error:nil];
            if(!bytes || bytes.length>3*1024*1024)return @"적용할 행동과 공용 함수가 3 MiB 전송 한도를 넘습니다. 변경 범위를 줄여 주세요. 초안은 보존했습니다.";
            self->_behaviorSubmittedFunctions=functions;[self->_host send:request];
        }
        else if([mode isEqual:@"componentTypes"]) {
            if(!self->_behaviorRevision.length)return @"프로젝트 수정 번호를 받지 못했습니다. 같은 버전의 앱을 다시 실행하세요.";
            NSString *definitions=value[@"componentTypesJSON"];
            if(![definitions isKindOfClass:NSString.class])return @"사용자 컴포넌트 정의 JSON을 입력하세요.";
            [self->_host send:@{@"type":@"componentTypesSet",@"componentTypesJSON":definitions,@"baseProjectRevision":self->_behaviorRevision}];
        }
        else if([mode isEqual:@"components"]) {
            if(!self->_behaviorRevision.length)return @"프로젝트 수정 번호를 받지 못했습니다. 같은 버전의 앱을 다시 실행하세요.";
            NSString *components=value[@"componentsJSON"];
            if(![components isKindOfClass:NSString.class] || !self->_behaviorTarget.length)return @"컴포넌트 JSON과 엔티티 ID가 필요합니다.";
            [self->_host send:@{@"type":@"componentsSet",@"componentsJSON":components,@"selection":self->_behaviorTarget,@"baseProjectRevision":self->_behaviorRevision}];
        }
        else [self->_host send:@{@"type":@"update",@"object":value}];
        return nil;
    };
    [_window beginSheet:editor.window completionHandler:^(NSModalResponse response){
        Studio *self=weak;if(!self)return;
        self->_behaviorEditor=nil;self->_behaviorSource=nil;
        self->_behaviorMode=self->_behaviorTarget=self->_behaviorLevel=self->_behaviorRevision=nil;self->_behaviorSubmittedFunctions=nil;
    }];
}
- (void)showComponentTypes:(id)sender {
    if(_playing || _window.attachedSheet || !_projectRevision.length)return;
    VRComponentTypesEditor *editor=[[VRComponentTypesEditor alloc] initWithDefinitions:_componentTypes ?: @[] projectFormat:_projectFormat];
    [self beginBehaviorEditor:editor mode:@"componentTypes" target:nil];
}
- (void)editComponents:(id)sender {
    if(_playing || _window.attachedSheet)return;
    if(![_current[@"type"] isEqual:@"entity"])return;
    NSMutableDictionary *catalog=[_componentCatalog mutableCopy];catalog[@"projectFormat"]=@(_projectFormat);catalog[@"componentTypes"]=_componentTypes ?: @[];
    VRComponentEditor *editor=[[VRComponentEditor alloc] initWithObject:_current scene:_scene catalog:catalog];
    [self beginBehaviorEditor:editor mode:@"components" target:_current[@"id"]];
}
- (void)editLogic:(id)sender {
    if(_playing || _window.attachedSheet)return;
    NSMutableDictionary *catalog=[_componentCatalog mutableCopy];
    catalog[@"projectFormat"]=@(_projectFormat);
    catalog[@"authoringPrefabs"]=_prefabs ?: @[];catalog[@"authoringLevels"]=_levels ?: @[];catalog[@"authoringLevelId"]=_editLevel ?: _activeLevel ?: @"";
    VRLogicEditor *editor=[[VRLogicEditor alloc] initWithScene:_scene levels:_levels catalog:catalog projectFunctions:_projectFunctions usage:_projectFunctionUsage];
    [editor setPrefabOwnership:_prefabOwners];
    [self beginBehaviorEditor:editor mode:@"logic" target:nil];
}
- (void)addEntity:(id)sender {
    if(!_playing && !_window.attachedSheet)[_host send:@{@"type":@"add",@"kind":@"entity"}];
}
- (void)convertPlayer:(id)sender {
    if(!_playing && !_window.attachedSheet && _selection.length)[_host send:@{@"type":@"convertActor",@"selection":_selection}];
}
- (void)showRuntimeVariables:(id)sender {
    if(!_runtimeLogicWindow) {
        _runtimeLogicWindow=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,600,400)
            styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskResizable
            backing:NSBackingStoreBuffered defer:NO];
        _runtimeLogicWindow.title=@"실행 변수 · 실행 진단";_runtimeLogicWindow.releasedWhenClosed=NO;
        _runtimeLogicText=[[NSTextView alloc] initWithFrame:NSMakeRect(0,0,580,380)];
        _runtimeLogicText.editable=NO;_runtimeLogicText.font=[NSFont monospacedSystemFontOfSize:12 weight:NSFontWeightRegular];
        NSScrollView *scroll=[NSScrollView new];scroll.hasVerticalScroller=YES;scroll.documentView=_runtimeLogicText;
        NSStackView *root=[NSStackView new];root.orientation=NSUserInterfaceLayoutOrientationVertical;root.alignment=NSLayoutAttributeLeading;root.spacing=8;
        NSStackView *controls=[NSStackView new];controls.orientation=NSUserInterfaceLayoutOrientationHorizontal;controls.distribution=NSStackViewDistributionFillEqually;controls.spacing=6;
        for(NSArray *entry in @[@[@"일시 중단",NSStringFromSelector(@selector(pauseRuntimeBehavior:))],@[@"계속",NSStringFromSelector(@selector(resumeRuntimeBehavior:))],@[@"한 단계",NSStringFromSelector(@selector(stepRuntimeBehavior:))]]) {
            [controls addArrangedSubview:[NSButton buttonWithTitle:entry[0] target:self action:NSSelectorFromString(entry[1])]];
        }
        NSStackView *breakpointRow=[NSStackView new];breakpointRow.orientation=NSUserInterfaceLayoutOrientationHorizontal;breakpointRow.spacing=6;
        _runtimeBreakpointField=[NSTextField textFieldWithString:@""];_runtimeBreakpointField.placeholderString=@"중단점 키 (쉼표로 구분)";
        NSButton *apply=[NSButton buttonWithTitle:@"중단점 적용" target:self action:@selector(applyRuntimeBreakpoints:)];
        [breakpointRow addArrangedSubview:_runtimeBreakpointField];[breakpointRow addArrangedSubview:apply];
        if(!_runtimeBreakpoints)_runtimeBreakpoints=@[];
        _runtimeBreakpointField.stringValue=[_runtimeBreakpoints componentsJoinedByString:@", "];
        scroll.translatesAutoresizingMaskIntoConstraints=NO;[scroll.heightAnchor constraintGreaterThanOrEqualToConstant:140].active=YES;
        [root addArrangedSubview:controls];[root addArrangedSubview:breakpointRow];[root addArrangedSubview:scroll];
        root.translatesAutoresizingMaskIntoConstraints=NO;controls.translatesAutoresizingMaskIntoConstraints=NO;breakpointRow.translatesAutoresizingMaskIntoConstraints=NO;
        [controls.widthAnchor constraintEqualToAnchor:root.widthAnchor].active=YES;[breakpointRow.widthAnchor constraintEqualToAnchor:root.widthAnchor].active=YES;[scroll.widthAnchor constraintEqualToAnchor:root.widthAnchor].active=YES;
        [_runtimeBreakpointField setContentHuggingPriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
        [apply setContentHuggingPriority:NSLayoutPriorityRequired forOrientation:NSLayoutConstraintOrientationHorizontal];
        VRFill(root,_runtimeLogicWindow.contentView,NSEdgeInsetsMake(10,10,10,10));
        _runtimeLogicText.autoresizingMask=NSViewWidthSizable;
        [_runtimeLogicWindow center];
    }
    [self refreshRuntimeVariables];
    [_runtimeLogicWindow makeKeyAndOrderFront:nil];
}
- (void)sendRuntimeDebuggerCommand:(NSString *)command {
    NSMutableArray *breakpoints=[NSMutableArray array];NSMutableSet *seen=[NSMutableSet set];
    NSCharacterSet *invalid=[[NSCharacterSet characterSetWithCharactersInString:@"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_:/#.[]-"] invertedSet];
    for(NSString *part in [(_runtimeBreakpointField.stringValue ?: @"") componentsSeparatedByString:@","]) {
        NSString *key=[part stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];if(!key.length)continue;
        if(key.length>256||[key rangeOfCharacterFromSet:invalid].location!=NSNotFound||[seen containsObject:key]||breakpoints.count>=16){NSBeep();return;}
        [seen addObject:key];[breakpoints addObject:key];
    }
    if(_runtimeDebuggerSequence>=9007199254740990LL){NSBeep();return;}
    _runtimeBreakpoints=[breakpoints copy];_runtimeDebuggerSequence++;
    [_host send:@{@"type":@"input",@"keys":@[],@"jump":@0,@"interact":@0,@"paused":@NO,
        @"debugger":@{@"sequence":@(_runtimeDebuggerSequence),@"command":command,@"breakpoints":_runtimeBreakpoints}}];
}
- (void)pauseRuntimeBehavior:(id)sender {(void)sender;[self sendRuntimeDebuggerCommand:@"pause"];}
- (void)resumeRuntimeBehavior:(id)sender {(void)sender;[self sendRuntimeDebuggerCommand:@"resume"];}
- (void)stepRuntimeBehavior:(id)sender {(void)sender;[self sendRuntimeDebuggerCommand:@"step"];}
- (void)applyRuntimeBreakpoints:(id)sender {(void)sender;[self sendRuntimeDebuggerCommand:@"breakpoints"];}
- (void)refreshRuntimeVariables {
    if(!_runtimeLogicText)return;
    NSMutableString *text=[NSMutableString stringWithString:_playing?@"플레이 중 읽기 전용 값과 컴포넌트·규칙·함수 진단입니다. 제작 초기값과 분리되어 있습니다.\n속도는 월드 단위/초, 각속도·방향은 도 단위입니다. 충돌 필터 사용은 접촉을 보장하지 않습니다.\n\n":@"플레이를 시작하면 읽기 전용 실행 변수와 컴포넌트·규칙·함수 진단을 표시합니다.\n\n"];
    NSDictionary *values=_runtimeLogic[@"variables"];
    NSDictionary *debugger=_runtimeDebuggerTrace ?: @{};
    NSString *reason=debugger[@"reason"] ?: @"";
    NSString *reasonLabel=@{@"running":@"실행 중",@"manual":@"일시 중단",@"breakpoint":@"중단점",@"step":@"한 단계",@"waiting":@"대기 중"}[reason] ?: @"실행 전";
    [text appendFormat:@"디버거: %@%@\n",reasonLabel,[debugger[@"location"] isKindOfClass:NSString.class]?[NSString stringWithFormat:@" · %@",debugger[@"location"]]:@""];
    for(NSDictionary *entry in debugger[@"events"] ?: @[]) {
        [text appendFormat:@"  %@ %@ · %@%@%@\n",entry[@"sequence"] ?: @"?",entry[@"kind"] ?: @"?",entry[@"key"] ?: @"?",entry[@"detail"]?[NSString stringWithFormat:@" · %@",entry[@"detail"]]:@"",entry[@"eventType"]?[NSString stringWithFormat:@" · %@",entry[@"eventType"]]:@""];
    }
    if([debugger[@"truncated"] boolValue])[text appendFormat:@"  이전 추적 %@개 생략\n",debugger[@"omitted"] ?: @0];
    [text appendString:@"\n"];
    for(NSString *key in [[values allKeys] sortedArrayUsingSelector:@selector(compare:)])
        [text appendFormat:@"%@  =  %@\n",key,values[key]];
    [text appendString:@"\n현재 컴포넌트 상태 (최대 256개 액터)\n"];
    for(NSDictionary *entry in _runtimeComponentTrace ?: @[]) {
        [text appendFormat:@"\n%@ — %@ · %@%@\n",entry[@"id"] ?: @"?",[entry[@"active"] boolValue]?@"활성":@"비활성",[entry[@"visible"] boolValue]?@"표시":@"숨김",[entry[@"renderPresent"] boolValue]?@"":@" · 렌더 컴포넌트 없음"];
        NSDictionary *body=[entry[@"body"] isKindOfClass:NSDictionary.class]?entry[@"body"]:nil;
        if(body) {
            id linear=body[@"linearVelocity"],angular=body[@"angularVelocityDegrees"];
            [text appendFormat:@"  물리 %@ · %@ · 충돌 그룹 %@ · 마스크 %@ · 필터 %@\n",body[@"kind"] ?: @"?",[body[@"attached"] boolValue]?@"부착":@"분리",body[@"collisionGroup"] ?: @0,body[@"collisionMask"] ?: @0,[body[@"collisionEnabled"] boolValue]?@"사용":@"끔"];
            [text appendFormat:@"  선속도 = %@ · 각속도 = %@ 도/초\n",linear==NSNull.null?@"범위 밖":linear,angular==NSNull.null?@"범위 밖":angular];
        } else [text appendString:@"  물리 본체 없음\n"];
        NSDictionary *controller=[entry[@"controller"] isKindOfClass:NSDictionary.class]?entry[@"controller"]:nil;
        if(controller) {
            id grounded=controller[@"grounded"],facing=controller[@"facingDegrees"];
            [text appendFormat:@"  controller 접지 = %@ · 방향 = %@\n",grounded==NSNull.null?@"현재 없음":([grounded boolValue]?@"예":@"아니요"),facing==NSNull.null?@"현재 없음":[NSString stringWithFormat:@"%.1f°",[facing doubleValue]]];
        }
    }
    if(!_runtimeComponentTrace.count)[text appendString:@"  표시할 액터가 없습니다.\n"];
    if(_runtimeComponentTraceTruncated)[text appendFormat:@"  %@개 액터를 한도 때문에 생략했습니다.\n",@(_runtimeComponentTraceOmitted)];
    [text appendString:@"\n최근 규칙 조건 평가 (최대 16개)\n"];
    NSDictionary *operators=@{@"eq":@"==",@"ne":@"!=",@"lt":@"<",@"lte":@"<=",@"gt":@">",@"gte":@">="};
    for(NSDictionary *entry in _runtimeRuleTrace ?: @[]) {
        NSDictionary *event=[entry[@"event"] isKindOfClass:NSDictionary.class]?entry[@"event"]:@{};
        NSString *eventName=event[@"type"] ?: @"?";
        if(event[@"variable"])eventName=[eventName stringByAppendingFormat:@" %@",event[@"variable"]];
        if(event[@"name"])eventName=[eventName stringByAppendingFormat:@" %@",event[@"name"]];
        if([entry[@"result"] isEqual:@"event-mismatch"]) {
            NSDictionary *mismatch=entry[@"mismatch"] ?: @{};
            NSDictionary *labels=@{@"source":@"발생 액터",@"variable":@"변수 주소",@"name":@"신호 이름"};
            NSString *label=labels[mismatch[@"reason"]] ?: @"이벤트 필터";
            [text appendFormat:@"\n%@ · 규칙 %@%@%@ — 이벤트 필터 불일치\n  %@: %@ ≠ %@\n",eventName,entry[@"name"]?[NSString stringWithFormat:@"%@ · ",entry[@"name"]]:@"",entry[@"ruleId"] ?: @"?",entry[@"owner"]?[NSString stringWithFormat:@" · 액터 %@",entry[@"owner"]]:@"",label,mismatch[@"actual"] ?: @"?",mismatch[@"expected"] ?: @"?"];
            continue;
        }
        NSString *result=[entry[@"result"] isEqual:@"condition-pass"]?@"조건 충족":@"조건 불일치";
        [text appendFormat:@"\n%@ · 규칙 %@%@%@ — %@\n",eventName,entry[@"name"]?[NSString stringWithFormat:@"%@ · ",entry[@"name"]]:@"",entry[@"ruleId"] ?: @"?",entry[@"owner"]?[NSString stringWithFormat:@" · 액터 %@",entry[@"owner"]]:@"",result];
        for(NSDictionary *condition in entry[@"conditions"] ?: @[]) {
            NSString *op=operators[condition[@"op"]] ?: condition[@"op"] ?: @"?";
            [text appendFormat:@"  %@: %@ %@ %@  %@\n",condition[@"variable"] ?: @"?",condition[@"actual"] ?: @"?",op,condition[@"expected"] ?: @"?",[condition[@"passed"] boolValue]?@"통과":@"실패"];
        }
        if([entry[@"truncated"] boolValue])[text appendString:@"  나머지 조건은 생략했습니다.\n"];
        if([entry[@"shortCircuited"] boolValue])[text appendString:@"  실패한 조건 뒤는 평가하지 않았습니다.\n"];
    }
    if(!_runtimeRuleTrace.count)[text appendString:@"  아직 평가된 규칙이 없습니다.\n"];
    [text appendString:@"\n최근 함수 호출 (최대 16개)\n"];
    for(NSDictionary *entry in _runtimeFunctionTrace ?: @[]) {
        NSMutableArray *path=[NSMutableArray array];
        for(NSDictionary *function in entry[@"path"] ?: @[]) {
            NSString *container=function[@"container"] ?: @"?";
            NSString *owner=function[@"containerId"] ? [NSString stringWithFormat:@"%@/%@",container,function[@"containerId"]] : container;
            NSString *instance=function[@"instanceOwner"] ? [NSString stringWithFormat:@" @%@",function[@"instanceOwner"]] : @"";
            [path addObject:[NSString stringWithFormat:@"%@:%@ (%@)%@",owner,function[@"functionId"] ?: @"?",function[@"name"] ?: @"?",instance]];
        }
        NSDictionary *origin=entry[@"origin"] ?: @{};
        NSDictionary *root=origin[@"root"] ?: @{};
        NSString *rootScope=root[@"containerId"] ? [NSString stringWithFormat:@"%@/%@",root[@"container"] ?: @"?",root[@"containerId"]] : (root[@"container"] ?: @"");
        NSString *rootAddress=root.count ? [NSString stringWithFormat:@"%@ %@%@",root[@"kind"] ?: @"실행",rootScope.length?[rootScope stringByAppendingString:@"/"]:@"",root[@"id"] ?: @"?"] : @"실행";
        NSString *source=origin[@"taskName"] ? [NSString stringWithFormat:@"작업 %@ · 액터 %@ · 출처 %@",origin[@"taskName"],origin[@"owner"] ?: @"?",rootAddress] : rootAddress;
        NSString *state=[entry[@"status"] isEqual:@"running"]?([entry[@"suspended"] boolValue]?@"대기 중":@"실행 중"): @"반환";
        [text appendFormat:@"\n%@ — %@ · %@\n",source,state,[path componentsJoinedByString:@" → "]];
        for(NSDictionary *value in entry[@"parameters"] ?: @[]) [text appendFormat:@"  인자 %@ (%@) = %@\n",value[@"name"] ?: @"?",value[@"id"] ?: @"?",value[@"value"] ?: @"?"];
        for(NSDictionary *value in entry[@"locals"] ?: @[]) [text appendFormat:@"  지역 변수 %@ (%@) = %@\n",value[@"name"] ?: @"?",value[@"id"] ?: @"?",value[@"value"] ?: @"?"];
        if(entry[@"returnValue"]) [text appendFormat:@"  반환값 = %@\n",entry[@"returnValue"]];
    }
    if(!_runtimeFunctionTrace.count)[text appendString:@"  아직 호출된 함수가 없습니다.\n"];
    if(_runtimeFunctionTraceTruncated)[text appendFormat:@"  이전 호출 %@개를 한도 때문에 생략했습니다.\n",@(_runtimeFunctionTraceOmitted)];
    _runtimeLogicText.string=text;
}
- (void)receiveBehaviorPacket:(NSDictionary *)packet {
    NSString *type=packet[@"type"];
    if([type isEqual:@"state"]) {
        _editLevel=[packet[@"editLevelId"] isKindOfClass:NSString.class]?packet[@"editLevelId"]:packet[@"activeLevelId"];
        _projectFunctions=[packet[@"projectFunctions"] isKindOfClass:NSArray.class]?packet[@"projectFunctions"]:@[];
        _projectFunctionUsage=[packet[@"projectFunctionUsage"] isKindOfClass:NSArray.class]?packet[@"projectFunctionUsage"]:@[];
        _projectRevision=[packet[@"projectRevision"] isKindOfClass:NSString.class]?packet[@"projectRevision"]:nil;
        if([packet[@"componentCatalog"] isKindOfClass:NSDictionary.class])_componentCatalog=packet[@"componentCatalog"];
        if([packet[@"componentTypes"] isKindOfClass:NSArray.class])_componentTypes=packet[@"componentTypes"];
        if(![packet[@"playing"] boolValue]) {_runtimeLogic=nil;_runtimeRuleTrace=nil;_runtimeFunctionTrace=nil;_runtimeComponentTrace=nil;_runtimeFunctionTraceTruncated=NO;_runtimeFunctionTraceOmitted=0;_runtimeComponentTraceTruncated=NO;_runtimeComponentTraceOmitted=0;[self refreshRuntimeVariables];}
    } else if([type isEqual:@"frame"]) {
        _runtimeLogic=packet[@"frame"][@"logic"];
        NSDictionary *componentTrace=packet[@"frame"][@"componentTrace"];
        _runtimeComponentTrace=[componentTrace[@"entries"] isKindOfClass:NSArray.class]?componentTrace[@"entries"]:@[];
        _runtimeComponentTraceTruncated=[componentTrace[@"truncated"] boolValue];
        _runtimeComponentTraceOmitted=[componentTrace[@"omitted"] unsignedIntegerValue];
        _runtimeRuleTrace=[packet[@"frame"][@"ruleTrace"][@"entries"] isKindOfClass:NSArray.class]?packet[@"frame"][@"ruleTrace"][@"entries"]:@[];
        _runtimeFunctionTrace=[packet[@"frame"][@"functionTrace"][@"entries"] isKindOfClass:NSArray.class]?packet[@"frame"][@"functionTrace"][@"entries"]:@[];
        _runtimeFunctionTraceTruncated=[packet[@"frame"][@"functionTrace"][@"truncated"] boolValue];
        _runtimeFunctionTraceOmitted=[packet[@"frame"][@"functionTrace"][@"omitted"] unsignedIntegerValue];
        _runtimeDebuggerTrace=[packet[@"frame"][@"debuggerTrace"] isKindOfClass:NSDictionary.class]?packet[@"frame"][@"debuggerTrace"]:@{};
        if(_runtimeLogicWindow.visible)[self refreshRuntimeVariables];
    }
    if(!_behaviorEditor.pending)return;
    if([type isEqual:@"notice"] && ![packet[@"pending"] boolValue]) {
        [_behaviorEditor showError:packet[@"message"] ?: @"변경을 적용하지 못했습니다."];
    } else if([type isEqual:@"state"] && [_editLevel isEqual:_behaviorLevel]) {
        id actual=packet[@"scene"][@"logic"];
        if([_behaviorMode isEqual:@"components"]) {
            actual=nil;
            for(NSDictionary *object in packet[@"scene"][@"objects"])
                if([object[@"id"] isEqual:_behaviorTarget])actual=object[@"components"] ?: @{};
        } else if([_behaviorMode isEqual:@"componentTypes"]) {
            actual=packet[@"componentTypes"];
        }
        BOOL contentMatches=[actual isEqual:_behaviorEditor.submittedValue];
        if([_behaviorMode isEqual:@"componentTypes"]) {
            NSString *text=_behaviorEditor.submittedValue[@"componentTypesJSON"];
            NSData *data=[text dataUsingEncoding:NSUTF8StringEncoding];NSError *parseError=nil;
            id definitions=data?[NSJSONSerialization JSONObjectWithData:data options:NSJSONReadingFragmentsAllowed error:&parseError]:nil;
            contentMatches=[definitions isKindOfClass:NSArray.class] && [actual isEqual:definitions];
        }
        if([_behaviorMode isEqual:@"components"]) {
            NSString *text=_behaviorEditor.submittedValue[@"componentsJSON"];
            NSData *data=[text dataUsingEncoding:NSUTF8StringEncoding];NSError *parseError=nil;
            id components=data?[NSJSONSerialization JSONObjectWithData:data options:NSJSONReadingFragmentsAllowed error:&parseError]:nil;
            contentMatches=[components isKindOfClass:NSDictionary.class] && [actual isEqual:components];
        }
        // The untouched form represents absent authoring logic as empty logic1.
        // A shared-only/no-op save preserves that absence and the old scene format.
        if([_behaviorMode isEqual:@"logic"] && !actual && !_behaviorSource[@"logic"] &&
           [_behaviorEditor.submittedValue isEqual:@{@"version":@1,@"variables":@[],@"rules":@[]}])contentMatches=YES;
        BOOL libraryMatches=(![_behaviorMode isEqual:@"logic"] || [_projectFunctions isEqual:_behaviorSubmittedFunctions]);
        BOOL requiresProjectCommit=[_behaviorMode isEqual:@"logic"] || [_behaviorMode isEqual:@"componentTypes"] || [_behaviorMode isEqual:@"components"];
        BOOL componentTypesNoop=[_behaviorMode isEqual:@"componentTypes"] && [packet[@"message"] isKindOfClass:NSString.class] && [packet[@"message"] containsString:@"사용자 컴포넌트 변경 사항이 없습니다."];
        BOOL committed=!requiresProjectCommit || (_projectRevision.length && ![_projectRevision isEqual:_behaviorRevision]) || componentTypesNoop;
        if(contentMatches && libraryMatches && committed)[_behaviorEditor finish];
    }
}
@end
