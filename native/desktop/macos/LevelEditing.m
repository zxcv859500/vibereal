#import "StudioInternal.h"

static NSDictionary *entryForID(NSArray *levels, NSString *identifier) {
    for (NSDictionary *level in levels)
        if ([level[@"id"] isEqual:identifier]) return level;
    return nil;
}
static NSMenuItem *addChoice(NSPopUpButton *menu, NSString *title, NSString *identifier) {
    // addItemWithTitle: coalesces duplicate titles, but levels and gates have independent IDs.
    NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:title action:nil keyEquivalent:@""];
    item.representedObject = identifier;
    [menu.menu addItem:item];
    return item;
}
@implementation Studio (LevelEditing)
- (void)refreshLevelSwitch {
    [_levelSwitch removeAllItems];
    for (NSDictionary *level in _levels) {
        NSMenuItem *item = addChoice(_levelSwitch, VRString(level[@"name"]),level[@"id"]);
        BOOL first = [level[@"id"] isEqual:_startLevel];
        item.image = VRIcon(first ? @"flag.fill" : @"square.3.layers.3d",11,first ? VRColor(0xa2d9b5) : VRBlue());
        item.toolTip = first ? @"게임 시작 레벨" : nil;
    }
    if (_levels.count) [_levelSwitch.menu addItem:NSMenuItem.separatorItem];
    addChoice(_levelSwitch,@"레벨 관리…",nil);
    NSInteger row = [_levelSwitch indexOfItemWithRepresentedObject:_activeLevel ?: @""];
    if (row != NSNotFound && row >= 0) [_levelSwitch selectItemAtIndex:row];
    _levelSwitch.enabled = !_playing && _levels.count > 0;
}
- (void)chooseLevel:(NSPopUpButton *)sender {
    NSString *levelID = sender.selectedItem.representedObject;
    if (!levelID) {
        [self refreshLevelSwitch];
        [self showLevels:sender];
    } else if (![levelID isEqual:_activeLevel])
        [self manageLevel:@"levelSelect" levelID:levelID];
}
- (void)showLevels:(id)sender {
    _assetSource.selectedSegment = 2;
    [self showDock:2];
}
- (void)newLevel:(id)sender { [self manageLevel:@"levelCreate" levelID:nil]; }
- (void)renameProject:(id)sender { [self manageLevel:@"projectRename" levelID:nil]; }
- (void)playGame:(id)sender {
    if (!_playing && _levels.count) [_host send:@{@"type":@"playGame"}];
}
- (void)manageLevel:(NSString *)command levelID:(NSString *)levelID {
    if (_playing || !_levels.count || _window.attachedSheet) return;
    BOOL create = [command isEqual:@"levelCreate"], project = [command isEqual:@"projectRename"];
    NSDictionary *level = entryForID(_levels,levelID);
    if (!create && !project && !level) return;
    if (create || project || [command isEqual:@"levelRename"]) {
        NSAlert *sheet = [NSAlert new];
        sheet.messageText = create ? @"새 레벨" : project ? @"프로젝트 이름 변경" : @"레벨 이름 변경";
        NSTextField *name = [NSTextField textFieldWithString:create ? @"" : project ? _projectName : VRString(level[@"name"])];
        name.identifier = @"level-name";
        name.placeholderString = create ? @"새 레벨" : nil;
        [name setAccessibilityLabel:project ? @"프로젝트 이름" : @"레벨 이름"];
        NSPopUpButton *templates = nil;
        NSMutableArray *rows = [NSMutableArray arrayWithObject:@[VRLabel(@"이름",12,NSFontWeightMedium),name]];
        if (create) {
            templates = [self popup:@[@"솔바람 섬",@"노을 고개",@"서리 등대",@"물리 놀이터"]
                               keys:@[@"grove",@"dusk",@"frost",@"physics"] value:@"grove"];
            templates.identifier = @"level-template";
            [templates setAccessibilityLabel:@"레벨 템플릿"];
            [rows addObject:@[VRLabel(@"템플릿",12,NSFontWeightMedium),templates]];
        }
        NSGridView *grid = [NSGridView gridViewWithViews:rows];
        grid.rowSpacing = 8;
        grid.columnSpacing = 12;
        grid.frame = NSMakeRect(0,0,300,create ? 62 : 28);
        [grid columnAtIndex:1].xPlacement = NSGridCellPlacementFill;
        sheet.accessoryView = grid;
        sheet.window.initialFirstResponder = name;
        [sheet addButtonWithTitle:create ? @"만들기" : @"변경"];
        [sheet addButtonWithTitle:@"취소"];
        [sheet beginSheetModalForWindow:_window completionHandler:^(NSModalResponse result) {
            if (result != NSAlertFirstButtonReturn) return;
            NSString *title = [name.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
            NSMutableDictionary *op = [@{@"type":command,@"name":(create && !title.length ? @"새 레벨" : title)} mutableCopy];
            if (levelID) op[@"levelId"] = levelID;
            if (create) op[@"template"] = templates.selectedItem.representedObject;
            [self->_host send:op];
        }];
        [sheet.window makeFirstResponder:name];
        [name selectText:nil];
    } else if ([command isEqual:@"levelDelete"]) {
        if (_levels.count <= 1) return;
        NSAlert *sheet = [NSAlert new];
        sheet.messageText = [NSString stringWithFormat:@"‘%@’ 레벨을 삭제할까요?", VRString(level[@"name"])];
        sheet.informativeText = @"레벨의 액터와 이 레벨로 향하는 포탈 연결이 제거됩니다. 프로젝트 에셋은 보관됩니다.";
        [sheet addButtonWithTitle:@"취소"];
        [sheet addButtonWithTitle:@"삭제"];
        [sheet beginSheetModalForWindow:_window completionHandler:^(NSModalResponse result) {
            if (result == NSAlertSecondButtonReturn)
                [self->_host send:@{@"type":command,@"levelId":levelID}];
        }];
    } else {
        [_host send:@{@"type":command,@"levelId":levelID}];
    }
}
- (void)addPortalControlsForGate:(NSDictionary *)gate {
    NSDictionary *portal = gate[@"portal"];
    NSString *targetID = VRString(portal[@"levelId"]);
    NSStackView *box = VRStack(NSUserInterfaceLayoutOrientationVertical,6);
    [_inspector addArrangedSubview:box];
    [box.widthAnchor constraintEqualToAnchor:_inspector.widthAnchor constant:-24].active = YES;
    NSTextField *heading = VRLabel(@"포탈 연결",11,NSFontWeightSemibold);
    heading.textColor = VRBlue();
    [box addArrangedSubview:heading];
    NSPopUpButton *destination = [NSPopUpButton new], *arrival = [NSPopUpButton new];
    addChoice(destination,@"승리 관문", @"");
    for (NSDictionary *level in _levels)
        if (![level[@"id"] isEqual:_activeLevel])
            addChoice(destination,VRString(level[@"name"]),level[@"id"]);
    addChoice(arrival,@"플레이어 시작점", @"");
    for (NSDictionary *g in entryForID(_levels,targetID)[@"gates"])
        addChoice(arrival,VRString(g[@"name"]),g[@"id"]);
    for (NSPopUpButton *p in @[destination,arrival]) {
        BOOL target = p == destination;
        p.identifier = target ? @"portal-level" : @"portal-arrival";
        p.toolTip = target ? @"이 관문에 들어가면 이동할 레벨" : @"도착 레벨에서 플레이어가 나타날 위치";
        [p setAccessibilityLabel:target ? @"포탈 목적지 레벨" : @"포탈 도착 위치"];
        p.font = [NSFont systemFontOfSize:12];
        p.controlSize = NSControlSizeSmall;
        p.bezelStyle = NSBezelStyleTexturedRounded;
        p.cell.lineBreakMode = NSLineBreakByTruncatingTail;
        [p setContentCompressionResistancePriority:300 forOrientation:NSLayoutConstraintOrientationHorizontal];
        p.target = self;
        p.action = @selector(changePortal:);
        NSString *value = target ? targetID : VRString(portal[@"actorId"]);
        NSInteger idx = [p indexOfItemWithRepresentedObject:value];
        [p selectItemAtIndex:idx >= 0 ? idx : 0];
        p.enabled = !_playing && (target ? _levels.count > 1 : targetID.length > 0);
    }
    NSGridView *grid = [NSGridView gridViewWithViews:@[@[VRLabel(@"목적지 레벨",12,NSFontWeightRegular),destination],
                                                       @[VRLabel(@"도착 위치",12,NSFontWeightRegular),arrival]]];
    [grid columnAtIndex:0].width = 65;
    [grid columnAtIndex:1].xPlacement = NSGridCellPlacementFill;
    grid.rowSpacing = 4;
    grid.columnSpacing = 6;
    [box addArrangedSubview:grid];
    VRFullWidth(grid,box);
    if (_levels.count == 1 && !_playing) {
        NSButton *button = [self action:@"목적지 레벨 만들기…" symbol:@"plus" style:VRSubtleButton
                                 target:@selector(newLevel:) hint:@"같은 프로젝트에 이동할 레벨 추가"];
        [box addArrangedSubview:button];
    }
}
- (void)changePortal:(NSPopUpButton *)sender {
    if (_playing || ![_current[@"type"] isEqual:@"gate"]) return;
    BOOL destination = [sender.identifier isEqual:@"portal-level"];
    NSString *target = destination ? sender.selectedItem.representedObject : _current[@"portal"][@"levelId"];
    NSMutableDictionary *op = [@{@"type":target.length ? @"portalSet" : @"portalClear", @"selection":_current[@"id"]} mutableCopy];
    if (target.length) {
        op[@"targetLevelId"] = target;
        if (!destination && [sender.selectedItem.representedObject length])
            op[@"targetActorId"] = sender.selectedItem.representedObject;
    }
    [_host send:op];
}
@end
