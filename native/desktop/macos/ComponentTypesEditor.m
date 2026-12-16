#import "ComponentTypesEditor.h"
#import "WorkspaceChrome.h"
#import <CoreFoundation/CoreFoundation.h>

static NSArray *VRComponentFieldKinds(void) {
    return @[@{ @"value":@"boolean", @"label":@"참/거짓" },@{ @"value":@"number", @"label":@"숫자" },@{ @"value":@"string", @"label":@"문자열" },
        @{ @"value":@"array:boolean", @"label":@"참/거짓 배열" },@{ @"value":@"array:number", @"label":@"숫자 배열" },@{ @"value":@"array:string", @"label":@"문자열 배열" },
        @{ @"value":@"map:boolean", @"label":@"참/거짓 맵" },@{ @"value":@"map:number", @"label":@"숫자 맵" },@{ @"value":@"map:string", @"label":@"문자열 맵" }];
}
static NSString *VRComponentFieldKind(NSDictionary *type) {
    if(![type isKindOfClass:NSDictionary.class])return @"";
    NSString *kind=type[@"kind"];
    if([kind isEqual:@"array"]||[kind isEqual:@"map"]) {
        NSDictionary *child=type[[kind isEqual:@"array"]?@"items":@"values"];
        if(![child isKindOfClass:NSDictionary.class])return @"";
        NSString *leaf=child[@"kind"];
        return [@[@"boolean",@"number",@"string"] containsObject:leaf]?[NSString stringWithFormat:@"%@:%@",kind,leaf]:@"";
    }
    return [@[@"boolean",@"number",@"string"] containsObject:kind]?kind:@"";
}
static NSDictionary *VRComponentFieldType(NSString *kind) {
    NSRange split=[kind rangeOfString:@":"];
    if(split.location==NSNotFound)return @{ @"kind":kind };
    NSString *container=[kind substringToIndex:split.location],*leaf=[kind substringFromIndex:split.location+1];
    return @{ @"kind":container,([container isEqual:@"array"]?@"items":@"values"):@{ @"kind":leaf } };
}
static id VRComponentDefault(NSString *kind) {
    if([kind isEqual:@"boolean"])return @NO;
    if([kind isEqual:@"number"])return @0;
    if([kind isEqual:@"string"])return @"";
    return [kind hasPrefix:@"array:"]?@[]:@{};
}
static NSString *VRComponentJSON(id value) {
    NSData *data=value?[NSJSONSerialization dataWithJSONObject:value options:NSJSONWritingFragmentsAllowed error:nil]:nil;
    return data?[[NSString alloc]initWithData:data encoding:NSUTF8StringEncoding]:@"";
}
static BOOL VRComponentValueMatches(NSString *kind,id value) {
    if([kind isEqual:@"boolean"])return [value isKindOfClass:NSNumber.class]&&CFGetTypeID((__bridge CFTypeRef)value)==CFBooleanGetTypeID();
    if([kind isEqual:@"number"])return [value isKindOfClass:NSNumber.class]&&CFGetTypeID((__bridge CFTypeRef)value)!=CFBooleanGetTypeID();
    if([kind isEqual:@"string"])return [value isKindOfClass:NSString.class];
    NSArray *parts=[kind componentsSeparatedByString:@":"];if(parts.count!=2)return NO;
    BOOL (^matches)(id)=^BOOL(id item){return [parts[1] isEqual:@"boolean"]?([item isKindOfClass:NSNumber.class]&&CFGetTypeID((__bridge CFTypeRef)item)==CFBooleanGetTypeID()):[parts[1] isEqual:@"number"]?([item isKindOfClass:NSNumber.class]&&CFGetTypeID((__bridge CFTypeRef)item)!=CFBooleanGetTypeID()):[item isKindOfClass:NSString.class];};
    if([parts[0] isEqual:@"array"]) { if(![value isKindOfClass:NSArray.class]||[value count]>128)return NO;for(id item in value)if(!matches(item))return NO;return YES; }
    if(![value isKindOfClass:NSDictionary.class]||[value count]>128)return NO;for(id item in [value allValues])if(!matches(item))return NO;return YES;
}
static BOOL VRComponentSimpleDefinition(NSDictionary *definition) {
    if(![definition isKindOfClass:NSDictionary.class])return NO;
    NSDictionary *schema=[definition[@"typeSchema"] isKindOfClass:NSDictionary.class]?definition[@"typeSchema"]:@{};
    NSDictionary *root=[schema[@"root"] isKindOfClass:NSDictionary.class]?schema[@"root"]:@{};NSArray *fields=root[@"fields"];
    if(![schema[@"version"] isEqual:@1]||![root[@"kind"] isEqual:@"record"]||![fields isKindOfClass:NSArray.class]||!fields.count)return NO;
    for(NSDictionary *field in fields)if(![field isKindOfClass:NSDictionary.class]||![field[@"name"] isKindOfClass:NSString.class]||![field[@"type"] isKindOfClass:NSDictionary.class]||![VRComponentFieldKind(field[@"type"]) length])return NO;
    return YES;
}

@implementation VRComponentTypesEditor {
    NSMutableArray *_definitions,*_fieldRows;
    NSPopUpButton *_typePopup;
    NSTextField *_typeID,*_typeName,*_fieldNote;
    NSButton *_authoringHelpButton;
    NSStackView *_fieldsStack;
    NSInteger _selectedIndex,_projectFormat;
}
- (instancetype)initWithDefinitions:(NSArray *)definitions projectFormat:(NSInteger)projectFormat {
    if((self=[super initWithTitle:@"사용자 컴포넌트 정의" size:NSMakeSize(900,680)])) {
        _definitions=[VRBehaviorCopy(definitions ?: @[]) mutableCopy];_fieldRows=[NSMutableArray array];_projectFormat=projectFormat;
        [self.body addArrangedSubview:[NSTextField wrappingLabelWithString:@"record 필드를 이름·종류·초기값으로 작성합니다. scalar와 scalar 배열·맵을 지원합니다. 기존 중첩 schema는 고급 JSON 편집에서 보존·수정할 수 있습니다. 저장 시 모든 프로젝트 사용처를 호스트가 검사합니다."]];
        NSStackView *typeRow=VRStack(NSUserInterfaceLayoutOrientationHorizontal,8);
        _typePopup=[NSPopUpButton new];_typePopup.target=self;_typePopup.action=@selector(selectType:);[_typePopup.widthAnchor constraintGreaterThanOrEqualToConstant:360].active=YES;
        [typeRow addArrangedSubview:_typePopup];[typeRow addArrangedSubview:VRBehaviorButton(@"타입 추가",self,@selector(addType:))];[typeRow addArrangedSubview:VRBehaviorButton(@"타입 삭제",self,@selector(removeType:))];
        [self.body addArrangedSubview:typeRow];VRFullWidth(typeRow,self.body);
        NSStackView *names=VRStack(NSUserInterfaceLayoutOrientationHorizontal,8);
        _typeID=[NSTextField textFieldWithString:@""];_typeID.placeholderString=@"영문 타입 ID";_typeID.identifier=@"component-type-id";
        _typeName=[NSTextField textFieldWithString:@""];_typeName.placeholderString=@"표시 이름";_typeName.identifier=@"component-type-name";
        [names addArrangedSubview:VRLabel(@"타입 ID",12,NSFontWeightMedium)];[names addArrangedSubview:_typeID];[names addArrangedSubview:VRLabel(@"이름",12,NSFontWeightMedium)];[names addArrangedSubview:_typeName];
        [_typeID.widthAnchor constraintGreaterThanOrEqualToConstant:180].active=YES;[_typeName.widthAnchor constraintGreaterThanOrEqualToConstant:220].active=YES;
        [self.body addArrangedSubview:names];VRFullWidth(names,self.body);
        _fieldNote=[NSTextField wrappingLabelWithString:@"필드 1~32개. 필드 이름은 영문·숫자·밑줄·하이픈을 사용하세요."];
        [self.body addArrangedSubview:_fieldNote];VRFullWidth(_fieldNote,self.body);
        _fieldsStack=VRStack(NSUserInterfaceLayoutOrientationVertical,7);_fieldsStack.alignment= NSLayoutAttributeLeading;
        NSScrollView *scroll=VRBehaviorScroll(_fieldsStack);[self.body addArrangedSubview:scroll];VRFullWidth(scroll,self.body);[scroll.heightAnchor constraintGreaterThanOrEqualToConstant:300].active=YES;
        NSStackView *actions=VRStack(NSUserInterfaceLayoutOrientationHorizontal,8);
        [actions addArrangedSubview:VRBehaviorButton(@"필드 추가",self,@selector(addField:))];[actions addArrangedSubview:VRBehaviorButton(@"고급 JSON 편집…",self,@selector(editAdvancedJSON:))];
        _authoringHelpButton=VRBehaviorButton(@"작성 도움말",self,@selector(showAuthoringHelp:));
        [actions addArrangedSubview:_authoringHelpButton];
        [actions addArrangedSubview:VRSpacer()];[self.body addArrangedSubview:actions];VRFullWidth(actions,self.body);
        [self reloadTypesSelectingIndex:_definitions.count?0:NSNotFound];
    }
    return self;
}
- (void)applyDraft:(id)sender {
    [super applyDraft:sender];
    if(self.pending)_authoringHelpButton.enabled=YES;
}
- (void)showAuthoringHelp:(id)sender {
    NSAlert *alert=[NSAlert new];
    alert.messageText=@"사용자 컴포넌트 작성 도움말";
    alert.informativeText=@"필드 작성\n"
        @"기본 폼은 참/거짓·숫자·문자열과 같은 종류의 값을 담는 배열·맵을 지원합니다. 배열 예: [1, 2]. 맵 예: {\"left\": 1}. 새 필드의 초기값은 타입 정의의 기본값이며 기존 값은 자동 변환되지 않습니다.\n\n"
        @"한도\n타입은 프로젝트당 32개, 각 record는 1~32개 필드입니다. ID는 고유한 영문·숫자·밑줄·하이픈 1~64자입니다. 기본 폼 배열·맵은 128개 항목까지, 한 타입의 전체 초기 record는 256 KiB까지입니다. 전체 정의는 1 MiB까지입니다.\n\n"
        @"중첩 구조와 저장\n중첩 record는 고급 JSON 편집을 사용하세요. 저장은 모든 엔티티와 프리팹 인스턴스를 검증한 뒤 원자 적용합니다. 기존 값이 새 타입과 맞지 않으면 기존 사용처의 필드/종류를 맞추거나 해당 사용자 컴포넌트를 제거한 뒤 다시 적용하세요. 프로젝트 revision이 오래됐다는 오류가 나면 창을 닫을 때 미적용 초안이 사라집니다. 필요한 초안을 별도 메모로 보관한 뒤 창을 닫고 최신 프로젝트에서 다시 여세요.";
    [alert addButtonWithTitle:@"닫기"];
    [alert runModal];
}
- (void)clearFieldRows {
    for(NSView *view in [_fieldsStack.arrangedSubviews copy]){[_fieldsStack removeArrangedSubview:view];[view removeFromSuperview];}
    [_fieldRows removeAllObjects];
}
- (void)reloadTypesSelectingIndex:(NSInteger)index {
    [_typePopup removeAllItems];
    for(NSUInteger i=0;i<_definitions.count;i++){NSDictionary *definition=[_definitions[i] isKindOfClass:NSDictionary.class]?_definitions[i]:@{};NSString *typeID=[definition[@"id"] isKindOfClass:NSString.class]?definition[@"id"]:@"";NSString *title=[NSString stringWithFormat:@"%@ · %@",[definition[@"name"] isKindOfClass:NSString.class]?definition[@"name"]:typeID,typeID];NSMenuItem *item=[[NSMenuItem alloc]initWithTitle:title action:nil keyEquivalent:@""];item.representedObject=@(i);[_typePopup.menu addItem:item];}
    if(_definitions.count==0)index=NSNotFound;else if(index<0||index>=(NSInteger)_definitions.count)index=0;
    _selectedIndex=index;if(index!=NSNotFound)[_typePopup selectItemAtIndex:index];
    [self loadSelected];
}
- (void)syncSelected:(NSString **)error {
    if(_selectedIndex<0||_selectedIndex>=(NSInteger)_definitions.count)return;
    NSMutableDictionary *definition=[[_definitions objectAtIndex:_selectedIndex] mutableCopy];if(![definition isKindOfClass:NSMutableDictionary.class])return;
    definition[@"id"]=_typeID.stringValue;definition[@"name"]=_typeName.stringValue;
    if(VRComponentSimpleDefinition(definition)) {
        NSMutableArray *fields=[NSMutableArray array];NSMutableDictionary *initial=[NSMutableDictionary dictionary];NSMutableSet *seen=[NSMutableSet set];
        for(NSDictionary *row in _fieldRows) {
            NSString *name=[row[@"name"] stringValue];NSPopUpButton *kindPopup=row[@"kind"];NSString *kind=kindPopup.selectedItem.representedObject;NSString *raw=[row[@"initial"] stringValue];
            NSRegularExpression *idRegex=[NSRegularExpression regularExpressionWithPattern:@"^[A-Za-z0-9_-]{1,64}$" options:0 error:nil];
            if(![idRegex numberOfMatchesInString:name options:0 range:NSMakeRange(0,name.length)]||[seen containsObject:name]){if(error)*error=@"필드 ID는 고유한 영문·숫자·밑줄·하이픈 조합이어야 합니다.";return;}[seen addObject:name];
            NSData *data=[raw dataUsingEncoding:NSUTF8StringEncoding];id value=data?[NSJSONSerialization JSONObjectWithData:data options:NSJSONReadingFragmentsAllowed error:nil]:nil;
            if(!value||!VRComponentValueMatches(kind,value)){if(error)*error=[NSString stringWithFormat:@"%@ 필드의 초기 JSON 값이 선택한 데이터 종류와 맞지 않습니다.",name];return;}
            [fields addObject:@{@"name":name,@"type":VRComponentFieldType(kind)}];initial[name]=value;
        }
        if(fields.count<1||fields.count>32){if(error)*error=@"record 필드는 1~32개여야 합니다.";return;}
        NSData *initialData=[NSJSONSerialization dataWithJSONObject:initial options:NSJSONWritingFragmentsAllowed error:nil];
        if(!initialData||initialData.length>(256<<10)){if(error)*error=@"record 초기 JSON은 256 KiB 이하여야 합니다.";return;}
        definition[@"typeSchema"]=@{@"version":@1,@"root":@{@"kind":@"record",@"fields":fields}};definition[@"initial"]=initial;
    }
    _definitions[_selectedIndex]=definition;
}
- (void)loadSelected {
    [self clearFieldRows];NSDictionary *definition=_selectedIndex>=0&&_selectedIndex<(NSInteger)_definitions.count&&[_definitions[_selectedIndex] isKindOfClass:NSDictionary.class]?_definitions[_selectedIndex]:nil;BOOL simple=VRComponentSimpleDefinition(definition ?: @{});
    _typeID.stringValue=definition[@"id"] ?: @"";_typeName.stringValue=definition[@"name"] ?: @"";
    _typeID.enabled=definition!=nil;_typeName.enabled=definition!=nil;
    if(!definition){_fieldNote.stringValue=@"타입을 추가해 필드 작성 폼을 시작하세요.";return;}
    if(!simple){_fieldNote.stringValue=@"이 타입은 중첩 record 또는 복합 descriptor를 포함합니다. 필드 폼은 보존되며, 고급 JSON 편집으로 수정할 수 있습니다.";return;}
    _fieldNote.stringValue=@"필드 1~32개. 초기값은 JSON 값 한 개를 입력합니다. 배열·맵의 기본값은 배열·객체입니다.";
    NSDictionary *initial=[definition[@"initial"] isKindOfClass:NSDictionary.class]?definition[@"initial"]:@{};NSArray *fields=definition[@"typeSchema"][@"root"][@"fields"];
    for(NSDictionary *field in fields)[self appendFieldNamed:field[@"name"] type:VRComponentFieldKind(field[@"type"]) initial:initial[field[@"name"]] ?: NSNull.null];
}
- (void)selectType:(id)sender {
    NSInteger previous=_selectedIndex,next=_typePopup.selectedItem?[_typePopup.selectedItem.representedObject integerValue]:NSNotFound;NSString *error=nil;[self syncSelected:&error];
    if(error){
        [self showError:error];
        if(previous>=0&&previous<_typePopup.numberOfItems)[_typePopup selectItemAtIndex:previous];
        return;
    }
    [self reloadTypesSelectingIndex:next];
}
- (void)addType:(id)sender {
    NSString *error=nil;[self syncSelected:&error];if(error){[self showError:error];return;}
    if(_definitions.count>=32){[self showError:@"사용자 컴포넌트 타입은 프로젝트당 32개까지입니다."];return;}
    NSMutableSet *ids=[NSMutableSet set];for(NSDictionary *entry in _definitions)[ids addObject:entry[@"id"] ?: @""];
    NSInteger n=1;NSString *typeID;do{typeID=[NSString stringWithFormat:@"component-%ld",(long)n++];}while([ids containsObject:typeID]);
    NSDictionary *field=@{@"name":@"value",@"type":@{@"kind":@"string"}};
    [_definitions addObject:[@{@"id":typeID,@"name":@"새 사용자 컴포넌트",@"typeSchema":@{@"version":@1,@"root":@{@"kind":@"record",@"fields":@[field]}},@"initial":@{@"value":@""}} mutableCopy]];
    [self reloadTypesSelectingIndex:(NSInteger)_definitions.count-1];
}
- (void)removeType:(id)sender {
    NSString *error=nil;[self syncSelected:&error];if(error){[self showError:error];return;}
    if(_selectedIndex<0||_selectedIndex>=(NSInteger)_definitions.count)return;NSUInteger index=(NSUInteger)_selectedIndex;
    [_definitions removeObjectAtIndex:index];[self reloadTypesSelectingIndex:_definitions.count?(NSInteger)MIN(index,_definitions.count-1):NSNotFound];
}
- (void)appendFieldNamed:(NSString *)name type:(NSString *)kind initial:(id)initial {
    NSStackView *row=VRStack(NSUserInterfaceLayoutOrientationHorizontal,7);NSTextField *nameField=[NSTextField textFieldWithString:name ?: @""];nameField.placeholderString=@"필드 ID";nameField.identifier=@"component-field-name";
    NSPopUpButton *kindPopup=VRBehaviorChoices(VRComponentFieldKinds(),kind ?: @"string");kindPopup.identifier=@"component-field-kind";kindPopup.target=self;kindPopup.action=@selector(fieldKindChanged:);
    NSString *initialJSON=initial==NSNull.null?VRComponentJSON(VRComponentDefault(kind ?: @"string")):VRComponentJSON(initial);
    NSTextField *initialField=[NSTextField textFieldWithString:initialJSON ?: @""];initialField.placeholderString=@"초기값 JSON";initialField.identifier=@"component-field-initial";
    [nameField.widthAnchor constraintEqualToConstant:145].active=YES;[initialField.widthAnchor constraintEqualToConstant:190].active=YES;
    [row addArrangedSubview:nameField];[row addArrangedSubview:kindPopup];[row addArrangedSubview:initialField];NSButton *remove=VRBehaviorButton(@"삭제",self,@selector(removeFieldRow:));[row addArrangedSubview:remove];
    [_fieldsStack addArrangedSubview:row];VRFullWidth(row,_fieldsStack);[_fieldRows addObject:@{@"row":row,@"name":nameField,@"kind":kindPopup,@"initial":initialField}];
}
- (void)addField:(id)sender {
    NSString *error=nil;[self syncSelected:&error];if(error){[self showError:error];return;}NSDictionary *definition=_selectedIndex>=0&&_selectedIndex<(NSInteger)_definitions.count?_definitions[_selectedIndex]:nil;if(!definition)return;
    if(!VRComponentSimpleDefinition(definition)){[self showError:@"중첩 schema는 고급 JSON 편집에서 수정하세요."];return;}
    if(_fieldRows.count>=32){[self showError:@"record 필드는 32개까지입니다."];return;}
    NSMutableSet *names=[NSMutableSet set];for(NSDictionary *row in _fieldRows)[names addObject:[row[@"name"] stringValue]];NSInteger n=1;NSString *name;do{name=[NSString stringWithFormat:@"field%ld",(long)n++];}while([names containsObject:name]);
    [self appendFieldNamed:name type:@"string" initial:@""];
}
- (void)removeFieldRow:(NSButton *)sender {
    NSStackView *row=(NSStackView *)sender.superview;NSDictionary *entry=nil;for(NSDictionary *candidate in _fieldRows)if(candidate[@"row"]==row){entry=candidate;break;}if(!entry)return;
    if(_fieldRows.count<=1){[self showError:@"record에는 필드가 하나 이상 있어야 합니다."];return;}
    [_fieldRows removeObject:entry];[_fieldsStack removeArrangedSubview:row];[row removeFromSuperview];
}
- (void)fieldKindChanged:(NSPopUpButton *)sender {
    for(NSDictionary *row in _fieldRows)if(row[@"kind"]==sender){NSString *kind=sender.selectedItem.representedObject;((NSTextField *)row[@"initial"]).stringValue=VRComponentJSON(VRComponentDefault(kind));break;}
}
- (void)editAdvancedJSON:(id)sender {
    NSString *error=nil;[self syncSelected:&error];if(error){[self showError:error];return;}
    NSData *encoded=[NSJSONSerialization dataWithJSONObject:_definitions options:NSJSONWritingPrettyPrinted error:nil];NSString *source=encoded?[[NSString alloc]initWithData:encoded encoding:NSUTF8StringEncoding]:@"[]";
    NSAlert *alert=[NSAlert new];alert.messageText=@"고급 사용자 컴포넌트 JSON";alert.informativeText=@"중첩 record·복합 descriptor를 포함한 전체 정의 배열입니다. 기존 값은 그대로 보존됩니다.";[alert addButtonWithTitle:@"취소"];[alert addButtonWithTitle:@"적용"];
    NSTextView *text=[NSTextView new];text.font=[NSFont monospacedSystemFontOfSize:12 weight:NSFontWeightRegular];text.string=source;text.richText=NO;
    NSScrollView *scroll=[[NSScrollView alloc]initWithFrame:NSMakeRect(0,0,760,360)];scroll.hasVerticalScroller=YES;scroll.documentView=text;text.frame=NSMakeRect(0,0,740,360);alert.accessoryView=scroll;
    if([alert runModal]!=NSAlertSecondButtonReturn)return;
    NSData *data=[text.string dataUsingEncoding:NSUTF8StringEncoding];if(data.length>(1<<20)){[self showError:@"사용자 컴포넌트 정의는 UTF-8 1 MiB 이하여야 합니다."];return;}
    NSError *parseError=nil;id parsed=[NSJSONSerialization JSONObjectWithData:data options:NSJSONReadingMutableContainers|NSJSONReadingFragmentsAllowed error:&parseError];
    if(![parsed isKindOfClass:NSArray.class]){[self showError:@"사용자 컴포넌트 정의에 유효한 JSON 배열을 입력하세요."];return;}
    for(id definition in parsed)if(![definition isKindOfClass:NSDictionary.class]||![definition[@"id"] isKindOfClass:NSString.class]||![definition[@"name"] isKindOfClass:NSString.class]){[self showError:@"각 타입 정의에 문자열 ID와 표시 이름이 필요합니다."];return;}
    _definitions=[VRBehaviorCopy(parsed) mutableCopy];[self reloadTypesSelectingIndex:_definitions.count?0:NSNotFound];
}
- (NSDictionary *)draftWithError:(NSString **)error {
    if(error)*error=nil;[self syncSelected:error];if(error&&*error)return nil;
    if(_definitions.count>32){if(error)*error=@"사용자 컴포넌트 타입은 프로젝트당 32개까지입니다.";return nil;}
    NSMutableSet *ids=[NSMutableSet set],*reserved=[NSMutableSet setWithArray:@[@"render",@"collider",@"trigger",@"controller",@"gameplay",@"custom"]];
    if(_projectFormat>=30){[reserved addObject:@"light"];[reserved addObject:@"animation"];}
    for(NSDictionary *definition in _definitions){NSString *identifier=definition[@"id"] ?: @"",*name=definition[@"name"] ?: @"";NSRegularExpression *regex=[NSRegularExpression regularExpressionWithPattern:@"^[A-Za-z0-9_-]{1,64}$" options:0 error:nil];
        if(![regex numberOfMatchesInString:identifier options:0 range:NSMakeRange(0,identifier.length)]||[ids containsObject:identifier]||[reserved containsObject:identifier.lowercaseString]){if(error)*error=@"타입 ID는 예약어가 아닌 고유한 영문·숫자·밑줄·하이픈 조합이어야 합니다.";return nil;}
        [ids addObject:identifier];if(![name isKindOfClass:NSString.class]||!name.length||name.length>80){if(error)*error=@"타입 표시 이름은 1~80자여야 합니다.";return nil;}}
    NSData *data=[NSJSONSerialization dataWithJSONObject:_definitions options:NSJSONWritingFragmentsAllowed error:nil];if(data.length>(1<<20)){if(error)*error=@"사용자 컴포넌트 정의는 UTF-8 1 MiB 이하여야 합니다.";return nil;}
    NSString *text=data?[[NSString alloc]initWithData:data encoding:NSUTF8StringEncoding]:nil;if(!text){if(error)*error=@"사용자 컴포넌트 정의 JSON을 만들지 못했습니다.";return nil;}return @{@"componentTypesJSON":text};
}
@end
