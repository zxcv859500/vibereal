#import "ProjectPrefabs.h"
#import "WorkspaceChrome.h"

static BOOL VRProjectPrefabDescendsFrom(NSArray *definitions,NSString *identifier,NSString *ancestor) {
    NSMutableSet *seen=[NSMutableSet set];
    while(identifier.length && ![seen containsObject:identifier]){
        if([identifier isEqual:ancestor])return YES;
        [seen addObject:identifier];
        NSDictionary *definition=nil;for(NSDictionary *candidate in definitions)if([candidate[@"id"] isEqual:identifier]){definition=candidate;break;}
        identifier=[definition[@"variantOf"] isKindOfClass:NSString.class]?definition[@"variantOf"]:@"";
    }
    return NO;
}

@interface VRProjectPrefabs () <NSTableViewDataSource,NSTableViewDelegate,NSSearchFieldDelegate>
@end
@implementation VRProjectPrefabs {
    NSSearchField *_search; NSTableView *_list; NSTextField *_detail;
    NSArray *_prefabs,*_visible,*_usage,*_spawnUsage; NSString *_selectedID;
    NSButton *_edit,*_remove; BOOL _editing,_reloading;
}
- (instancetype)initWithFrame:(NSRect)frame {
    if(!(self=[super initWithFrame:frame]))return nil;
    NSStackView *root=VRStack(NSUserInterfaceLayoutOrientationVertical,6);VRFill(root,self,NSEdgeInsetsZero);
    NSStackView *tools=VRStack(NSUserInterfaceLayoutOrientationHorizontal,6);
    _search=[NSSearchField new];_search.placeholderString=@"프리팹 검색";_search.identifier=@"prefab-search";_search.delegate=self;
    [_search setAccessibilityLabel:@"프로젝트 프리팹 검색"];[_search setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    _edit=[NSButton buttonWithTitle:@"원본 편집…" target:self action:@selector(edit:)];_edit.identifier=@"prefab-edit";
    _remove=[NSButton buttonWithTitle:@"원본 삭제…" target:self action:@selector(remove:)];_remove.identifier=@"prefab-delete";
    for(NSControl *c in @[_search,_edit,_remove]){[tools addArrangedSubview:c];[c.heightAnchor constraintEqualToConstant:24].active=YES;}
    [root addArrangedSubview:tools];VRFullWidth(tools,root);
    _list=[NSTableView new];_list.identifier=@"prefab-list";_list.headerView=nil;_list.rowHeight=25;
    _list.dataSource=self;_list.delegate=self;_list.target=self;_list.doubleAction=@selector(placeSelected:);
    _list.allowsMultipleSelection=NO;[_list addTableColumn:[[NSTableColumn alloc] initWithIdentifier:@"prefab"]];
    [_list setAccessibilityLabel:@"프로젝트 프리팹 목록"];
    NSScrollView *scroll=[NSScrollView new];scroll.documentView=_list;scroll.hasVerticalScroller=YES;
    [root addArrangedSubview:scroll];VRFullWidth(scroll,root);[scroll.heightAnchor constraintGreaterThanOrEqualToConstant:65].active=YES;
    _detail=[NSTextField wrappingLabelWithString:@"선택한 액터의 디테일에서 ‘선택 계층을 프리팹으로 저장’을 사용하세요."];
    _detail.font=[NSFont systemFontOfSize:11];_detail.textColor=VRMuted();[root addArrangedSubview:_detail];VRFullWidth(_detail,root);
    return self;
}
- (void)displayPrefabs:(NSArray *)prefabs usage:(NSArray *)usage editing:(BOOL)editing {[self displayPrefabs:prefabs usage:usage spawnUsage:@[] editing:editing];}
- (void)displayPrefabs:(NSArray *)prefabs usage:(NSArray *)usage spawnUsage:(NSArray *)spawnUsage editing:(BOOL)editing {_prefabs=prefabs ?: @[];_usage=usage ?: @[];_spawnUsage=spawnUsage ?: @[];_editing=editing;[self refresh];}
- (void)revealPrefab:(NSString *)prefabID {_selectedID=prefabID;_search.stringValue=@"";[self refresh];}
- (void)refresh {
    NSString *query=[_search.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
    NSMutableArray *rows=[NSMutableArray array];BOOL known=NO;
    for(NSDictionary *p in _prefabs){if([p[@"id"] isEqual:_selectedID])known=YES;if(!query.length || [VRString(p[@"name"]) localizedCaseInsensitiveContainsString:query])[rows addObject:p];}
    _visible=rows;if(!known)_selectedID=[rows.firstObject objectForKey:@"id"];
    _reloading=YES;[_list reloadData];NSUInteger index=[rows indexOfObjectPassingTest:^BOOL(NSDictionary *p,NSUInteger i,BOOL *stop){return [p[@"id"] isEqual:self->_selectedID];}];
    if(index==NSNotFound)[_list deselectAll:nil];else [_list selectRowIndexes:[NSIndexSet indexSetWithIndex:index] byExtendingSelection:NO];
    _reloading=NO;[self selection];
}
- (NSDictionary *)selectedPrefab {NSInteger i=_list.selectedRow;return i>=0 && i<_visible.count?_visible[i]:nil;}
- (NSInteger)numberOfRowsInTableView:(NSTableView *)view{return _visible.count;}
- (NSView *)tableView:(NSTableView *)view viewForTableColumn:(NSTableColumn *)column row:(NSInteger)row {
    NSDictionary *p=_visible[row];NSUInteger count=0;for(NSDictionary *u in _usage)if([u[@"prefabId"] isEqual:p[@"id"]])count++;
    NSUInteger generated=0;for(NSDictionary *u in _spawnUsage)if(VRProjectPrefabDescendsFrom(_prefabs,u[@"prefabId"],p[@"id"]))generated++;
    BOOL variant=[p[@"variantOf"] isKindOfClass:NSString.class] && [p[@"variantOf"] length];
    return VRLabel([NSString stringWithFormat:@"%@%@   ·   %@   ·   배치 %lu   ·   생성 행동 %lu",variant?@"상속 변형 · ":@"",VRString(p[@"name"]),variant?@"부모 구성 상속":[NSString stringWithFormat:@"객체 %lu",(unsigned long)[p[@"objects"] count]],(unsigned long)count,(unsigned long)generated],12,NSFontWeightRegular);
}
- (void)selection {
    NSDictionary *p=self.selectedPrefab;BOOL variant=[p[@"variantOf"] isKindOfClass:NSString.class] && [p[@"variantOf"] length];BOOL ready=_editing && p!=nil;_edit.enabled=ready && !variant;_remove.enabled=ready;if(self.selectionChanged)self.selectionChanged(ready);
    if(!p){_detail.stringValue=_prefabs.count?@"검색 결과에서 프리팹을 선택하세요.":@"선택한 액터의 디테일에서 ‘선택 계층을 프리팹으로 저장’을 사용하세요.";return;}
    NSMutableOrderedSet *levels=[NSMutableOrderedSet orderedSet];for(NSDictionary *u in _usage)if([u[@"prefabId"] isEqual:p[@"id"]])[levels addObject:u[@"levelName"] ?: u[@"levelId"] ?: @""];
    if(variant){NSDictionary *parent=nil;for(NSDictionary *candidate in _prefabs)if([candidate[@"id"] isEqual:p[@"variantOf"]]){parent=candidate;break;}_detail.stringValue=[NSString stringWithFormat:@"%@에서 상속하는 변형입니다. 부모 원본 변경은 이 변형에도 반영됩니다. 직접 편집할 수 없으며 인스턴스의 현재 값을 새 변형으로 저장해 파생하세요.%@",parent[@"name"] ?: @"부모 원본",levels.count?[NSString stringWithFormat:@" 사용 레벨: %@.",[[levels array] componentsJoinedByString:@", "]]:@""];}else _detail.stringValue=levels.count?[NSString stringWithFormat:@"사용 레벨: %@ · 원본 수정은 모든 배치에 반영되며 재정의는 유지됩니다.",[[levels array] componentsJoinedByString:@", "]]:@"아직 배치하지 않은 원본입니다. ‘레벨에 배치’에서 필요한 연결을 지정하세요.";
    NSUInteger generated=0;for(NSDictionary *u in _spawnUsage)if(VRProjectPrefabDescendsFrom(_prefabs,u[@"prefabId"],p[@"id"]))generated++;
    if(generated)_detail.stringValue=[_detail.stringValue stringByAppendingFormat:@" 생성 행동 %lu곳에서도 참조합니다. 원본 편집의 ‘사용처·연결’에서 위치를 확인하세요. 다른 원본·레벨·공용 함수의 생성 참조가 남으면 삭제할 수 없습니다.",(unsigned long)generated];
}
- (void)controlTextDidChange:(NSNotification *)note{[self refresh];}
- (void)tableViewSelectionDidChange:(NSNotification *)note{if(!_reloading){_selectedID=self.selectedPrefab[@"id"];[self selection];}}
- (void)run:(NSString *)command{if(_editing && self.selectedPrefab && self.performCommand)self.performCommand(command,self.selectedPrefab[@"id"]);}
- (void)placeSelected:(id)sender{[self run:@"prefabPlace"];}
- (void)edit:(id)sender{[self run:@"prefabUpdate"];}
- (void)remove:(id)sender{[self run:@"prefabDelete"];}
@end
