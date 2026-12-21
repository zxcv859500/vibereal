#import "StudioInternal.h"

@interface TopClip : NSClipView
@end
@implementation TopClip
- (BOOL)isFlipped {
    return YES;
}
@end
@interface TopDocument : NSView
@end
@implementation TopDocument
- (BOOL)isFlipped {
    return YES;
}
@end

@interface VRWorkspaceResizeHandle : NSView
@property(nonatomic) BOOL verticalDivider;
@property(nonatomic, copy) void (^resize)(CGFloat deltaX, CGFloat deltaY, BOOL finished);
@end
@implementation VRWorkspaceResizeHandle
- (BOOL)isFlipped { return YES; }
- (BOOL)acceptsFirstResponder { return YES; }
- (BOOL)acceptsFirstMouse:(NSEvent *)event { (void)event; return YES; }
- (void)mouseDown:(NSEvent *)event {
    (void)event;
    [self.window makeFirstResponder:self];
}
- (void)keyDown:(NSEvent *)event {
    CGFloat dx = 0, dy = 0;
    switch (event.keyCode) {
        case 123: dx = -10; break;
        case 124: dx = 10; break;
        case 125: dy = -10; break;
        case 126: dy = 10; break;
        default: [super keyDown:event]; return;
    }
    if (_resize) _resize(dx, dy, YES);
}
- (void)resetCursorRects {
    [self addCursorRect:self.bounds cursor:_verticalDivider ? NSCursor.resizeLeftRightCursor : NSCursor.resizeUpDownCursor];
}
- (void)drawRect:(NSRect)dirtyRect {
    (void)dirtyRect;
    [[NSColor colorWithCalibratedWhite:1 alpha:0.08] setFill];
    NSRectFill(self.bounds);
}
- (void)mouseDragged:(NSEvent *)event {
    if (_resize) _resize(event.deltaX, event.deltaY, NO);
}
- (void)mouseUp:(NSEvent *)event {
    if (_resize) _resize(event.deltaX, event.deltaY, YES);
}
@end

static CGFloat VRClampWorkspaceDimension(CGFloat value, CGFloat minimum, CGFloat maximum) {
    return MIN(MAX(value, minimum), MAX(minimum, maximum));
}

@implementation Studio (LevelWorkspace)
- (VRActionButton *)action:(NSString *)title
                    symbol:(NSString *)symbol
                     style:(VRButtonStyle)style
                    target:(SEL)action
                      hint:(NSString *)hint {
    VRActionButton *b = [VRActionButton button:title symbol:symbol style:style target:self action:action];
    b.toolTip = hint;
    [b setAccessibilityLabel:title.length ? title : hint];
    return b;
}
- (NSView *)panelHeading:(NSString *)title symbol:(NSString *)symbol accessory:(NSView *)accessory {
    NSView *panel = VRPanel(0x2c3037);
    [panel.heightAnchor constraintEqualToConstant:33].active = YES;
    NSStackView *row = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 8);
    VRFill(row, panel, NSEdgeInsetsMake(0, 11, 0, 8));
    [row addArrangedSubview:VRIconView(symbol, 12, VRBlue(), 17)];
    [row addArrangedSubview:VRLabel(title, 12, NSFontWeightSemibold)];
    [row addArrangedSubview:VRSpacer()];
    if (accessory)
        [row addArrangedSubview:accessory];
    return panel;
}
- (void)buildToolbar:(NSView *)toolbar {
    NSStackView *bar = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 7);
    VRFill(bar, toolbar, NSEdgeInsetsMake(0, 13, 0, 12));
    NSView *mark = VRPanel(0x26364a);
    mark.layer.cornerRadius = 5;
    [mark.widthAnchor constraintEqualToConstant:30].active = YES;
    [mark.heightAnchor constraintEqualToConstant:30].active = YES;
    VRFill(VRIconView(@"cube.transparent", 18, VRBlue(), 22), mark, NSEdgeInsetsMake(4, 4, 4, 4));
    _sceneTitle = VRLabel(@"Vibereal Studio", 14, NSFontWeightSemibold);
    [_sceneTitle.widthAnchor constraintLessThanOrEqualToConstant:170].active = YES;
    _levelSwitch = [NSPopUpButton new];
    _levelSwitch.identifier = @"level-switcher";
    [_levelSwitch setAccessibilityLabel:@"현재 레벨"];
    _levelSwitch.toolTip = @"편집할 레벨 선택 또는 레벨 관리";
    _levelSwitch.controlSize = NSControlSizeSmall;
    _levelSwitch.font = [NSFont systemFontOfSize:12 weight:NSFontWeightMedium];
    _levelSwitch.bezelStyle = NSBezelStyleTexturedRounded;
    _levelSwitch.target = self;
    _levelSwitch.action = @selector(chooseLevel:);
    _levelSwitch.cell.lineBreakMode = NSLineBreakByTruncatingTail;
    [_levelSwitch.widthAnchor constraintLessThanOrEqualToConstant:190].active = YES;
    [_levelSwitch.widthAnchor constraintGreaterThanOrEqualToConstant:82].active = YES;
    [_levelSwitch setContentCompressionResistancePriority:550 forOrientation:NSLayoutConstraintOrientationHorizontal];
    [_sceneTitle setContentCompressionResistancePriority:400 forOrientation:NSLayoutConstraintOrientationHorizontal];
    _sceneTitle.lineBreakMode = NSLineBreakByTruncatingTail;
    _undo = [self action:@""
                  symbol:@"arrow.uturn.backward"
                   style:VRToolButton
                  target:@selector(undo:)
                    hint:@"실행 취소  ⌘Z"];
    _redo = [self action:@""
                  symbol:@"arrow.uturn.forward"
                   style:VRToolButton
                  target:@selector(redo:)
                    hint:@"다시 실행  ⇧⌘Z"];
    _add = [self action:@"추가"
                 symbol:@"plus.square"
                  style:VRToolButton
                 target:@selector(add:)
                   hint:@"액터 추가"];
    VRActionButton *save = [self action:@"저장"
                                 symbol:@"square.and.arrow.down"
                                  style:VRToolButton
                                 target:@selector(saveProject:)
                                   hint:@"프로젝트 파일 저장  ⌘S"];
    _play = [self action:@"플레이"
                  symbol:@"play.fill"
                   style:VRPlayButton
                  target:@selector(play:)
                    hint:@"플레이 시작 또는 종료  ⌘P"];
    VRActionButton *export = [self action:@"내보내기" symbol:@"square.and.arrow.up" style:VRToolButton
                                  target:@selector(exportNative:) hint:@"네이티브 게임 내보내기  ⌘E"];
    NSButton *settings = [self action:@""
                               symbol:@"slider.horizontal.3"
                                style:VRToolButton
                               target:@selector(preferences:)
                                 hint:@"스튜디오 설정  ⌘,"];
    _score = VRLabel(@"", 12, NSFontWeightMedium);
    _score.textColor = VRColor(0xabdec0);
    for (NSView *v in @[
             mark, _sceneTitle, VRDivider(YES), _levelSwitch, VRDivider(YES), save, _add, VRDivider(YES), _undo, _redo, VRSpacer(), _score,
             _play, export, VRDivider(YES), settings
         ])
        [bar addArrangedSubview:v];
}
- (NSView *)viewportBox {
    NSView *panel = VRPanel(0x22262c);
    NSStackView *tools = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 5);
    _projection = [self popup:@[ @"원근", @"상단", @"정면", @"우측" ]
                         keys:@[ @"perspective", @"top", @"front", @"right" ]
                        value:@"perspective"];
    _shading = [self popup:@[ @"솔리드", @"와이어프레임" ] keys:@[ @"solid", @"wire" ] value:@"solid"];
    for (NSPopUpButton *menu in @[ _projection, _shading ]) {
        menu.bezelStyle = NSBezelStyleTexturedRounded;
        menu.font = [NSFont systemFontOfSize:11 weight:NSFontWeightMedium];
        menu.controlSize = NSControlSizeSmall;
        menu.target = self;
        menu.action = @selector(changeView:);
        [tools addArrangedSubview:menu];
    }
    _projection.identifier = @"viewport-projection";
    [_projection setAccessibilityLabel:@"뷰포트 투영"];
    _shading.identifier = @"viewport-shading";
    [_shading setAccessibilityLabel:@"뷰포트 셰이딩"];
    [tools addArrangedSubview:VRDivider(YES)];
    [tools addArrangedSubview:[self action:@""
                                    symbol:@"scope"
                                     style:VRToolButton
                                    target:@selector(focusActor:)
                                      hint:@"선택에 초점 맞추기  F"]];
    [tools addArrangedSubview:[self action:@""
                                    symbol:@"arrow.counterclockwise"
                                     style:VRToolButton
                                    target:@selector(resetCamera:)
                                      hint:@"카메라 초기화"]];
    NSView *head = [self panelHeading:@"레벨 뷰포트" symbol:@"viewfinder" accessory:tools];
    _viewport = [[VRViewport alloc] initWithFrame:NSMakeRect(0, 0, 820, 500)];
    _viewport.identifier = @"level-viewport";
    head.translatesAutoresizingMaskIntoConstraints = NO;
    _viewport.translatesAutoresizingMaskIntoConstraints = NO;
    [panel addSubview:head];
    [panel addSubview:_viewport];
    [NSLayoutConstraint activateConstraints:@[
        [head.topAnchor constraintEqualToAnchor:panel.topAnchor],
        [head.leadingAnchor constraintEqualToAnchor:panel.leadingAnchor],
        [head.trailingAnchor constraintEqualToAnchor:panel.trailingAnchor],
        [_viewport.topAnchor constraintEqualToAnchor:head.bottomAnchor constant:1],
        [_viewport.leadingAnchor constraintEqualToAnchor:panel.leadingAnchor],
        [_viewport.trailingAnchor constraintEqualToAnchor:panel.trailingAnchor],
        [_viewport.bottomAnchor constraintEqualToAnchor:panel.bottomAnchor]
    ]];
    return panel;
}
- (NSView *)outlinerPanel {
    NSView *panel = VRPanel(0x24282e);
    _count = VRLabel(@"", 11, NSFontWeightMedium);
    _count.textColor = VRMuted();
    NSView *heading = [self panelHeading:@"월드 아웃라이너" symbol:@"list.bullet.indent" accessory:_count];
    _filter = [[NSSearchField alloc] initWithFrame:NSZeroRect];
    _filter.identifier = @"outliner-search";
    [_filter setAccessibilityLabel:@"액터 검색"];
    _filter.placeholderString = @"이름 또는 유형 검색";
    _filter.font = [NSFont systemFontOfSize:12];
    _filter.delegate = (id<NSSearchFieldDelegate>)self;
    _tree = [NSOutlineView new];
    _tree.identifier = @"world-outliner";
    [_tree setAccessibilityLabel:@"월드 아웃라이너"];
    _tree.headerView = nil;
    _tree.style = NSTableViewStyleFullWidth;
    _tree.backgroundColor = VRColor(0x24282e);
    _tree.rowHeight = 24;
    _tree.intercellSpacing = NSMakeSize(0, 1);
    _tree.indentationPerLevel = 14;
    _tree.allowsEmptySelection = YES;
    _tree.delegate = self;
    _tree.dataSource = self;
    _tree.focusRingType = NSFocusRingTypeNone;
    NSTableColumn *col = [[NSTableColumn alloc] initWithIdentifier:@"actor"];
    [_tree addTableColumn:col];
    _tree.outlineTableColumn = col;
    _tree.columnAutoresizingStyle = NSTableViewLastColumnOnlyAutoresizingStyle;
    NSScrollView *scroll = [NSScrollView new];
    scroll.hasVerticalScroller = YES;
    scroll.drawsBackground = NO;
    scroll.documentView = _tree;
    _emptyFilter = VRLabel(@"일치하는 액터가 없습니다.", 12, NSFontWeightRegular);
    _emptyFilter.textColor = VRMuted();
    _emptyFilter.hidden = YES;
    for (NSView *v in @[ heading, _filter, scroll, _emptyFilter ]) {
        v.translatesAutoresizingMaskIntoConstraints = NO;
        [panel addSubview:v];
    }
    [NSLayoutConstraint activateConstraints:@[
        [heading.topAnchor constraintEqualToAnchor:panel.topAnchor],
        [heading.leadingAnchor constraintEqualToAnchor:panel.leadingAnchor],
        [heading.trailingAnchor constraintEqualToAnchor:panel.trailingAnchor],
        [_filter.topAnchor constraintEqualToAnchor:heading.bottomAnchor constant:8],
        [_filter.leadingAnchor constraintEqualToAnchor:panel.leadingAnchor constant:9],
        [_filter.trailingAnchor constraintEqualToAnchor:panel.trailingAnchor constant:-9],
        [_filter.heightAnchor constraintEqualToConstant:24],
        [scroll.topAnchor constraintEqualToAnchor:_filter.bottomAnchor constant:7],
        [scroll.bottomAnchor constraintEqualToAnchor:panel.bottomAnchor],
        [scroll.leadingAnchor constraintEqualToAnchor:panel.leadingAnchor],
        [scroll.trailingAnchor constraintEqualToAnchor:panel.trailingAnchor],
        [_emptyFilter.centerXAnchor constraintEqualToAnchor:panel.centerXAnchor],
        [_emptyFilter.topAnchor constraintEqualToAnchor:_filter.bottomAnchor constant:22]
    ]];
    return panel;
}
- (NSView *)detailsPanel {
    NSView *panel = VRPanel(0x24282e);
    _applyDetails = [self action:@"적용"
                          symbol:@"checkmark"
                           style:VRSubtleButton
                          target:@selector(apply:)
                            hint:@"디테일 변경 적용"];
    [_applyDetails.heightAnchor constraintEqualToConstant:22].active = YES;
    NSView *heading = [self panelHeading:@"디테일" symbol:@"slider.horizontal.3" accessory:_applyDetails];
    NSScrollView *right = [NSScrollView new];
    right.contentView = [TopClip new];
    right.drawsBackground = NO;
    right.hasVerticalScroller = YES;
    for (NSView *v in @[ heading, right ]) {
        v.translatesAutoresizingMaskIntoConstraints = NO;
        [panel addSubview:v];
    }
    [NSLayoutConstraint activateConstraints:@[
        [heading.topAnchor constraintEqualToAnchor:panel.topAnchor],
        [heading.leadingAnchor constraintEqualToAnchor:panel.leadingAnchor],
        [heading.trailingAnchor constraintEqualToAnchor:panel.trailingAnchor],
        [right.topAnchor constraintEqualToAnchor:heading.bottomAnchor],
        [right.bottomAnchor constraintEqualToAnchor:panel.bottomAnchor],
        [right.leadingAnchor constraintEqualToAnchor:panel.leadingAnchor],
        [right.trailingAnchor constraintEqualToAnchor:panel.trailingAnchor]
    ]];
    _inspector = VRStack(NSUserInterfaceLayoutOrientationVertical, 9);
    _inspector.edgeInsets = NSEdgeInsetsMake(13, 12, 14, 12);
    NSView *doc = [TopDocument new];
    right.documentView = doc;
    _inspector.translatesAutoresizingMaskIntoConstraints = NO;
    doc.translatesAutoresizingMaskIntoConstraints = NO;
    [doc addSubview:_inspector];
    [NSLayoutConstraint activateConstraints:@[
        [doc.topAnchor constraintEqualToAnchor:right.contentView.topAnchor],
        [doc.leadingAnchor constraintEqualToAnchor:right.contentView.leadingAnchor],
        [doc.widthAnchor constraintEqualToAnchor:right.contentView.widthAnchor],
        [doc.heightAnchor constraintGreaterThanOrEqualToAnchor:right.contentView.heightAnchor],
        [_inspector.topAnchor constraintEqualToAnchor:doc.topAnchor],
        [_inspector.leadingAnchor constraintEqualToAnchor:doc.leadingAnchor],
        [_inspector.trailingAnchor constraintEqualToAnchor:doc.trailingAnchor],
        [_inspector.bottomAnchor constraintLessThanOrEqualToAnchor:doc.bottomAnchor]
    ]];
    return panel;
}
- (void)buildConsole {
    _console = VRPanel(0x22262d);
    NSStackView *compose = VRStack(NSUserInterfaceLayoutOrientationVertical, 7);
    VRFill(compose, _console, NSEdgeInsetsMake(10, 12, 9, 12));
    NSStackView *head = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 7);
    [head addArrangedSubview:VRIconView(@"sparkles", 14, VRBlue(), 18)];
    [head addArrangedSubview:VRLabel(@"바이브 콘솔", 13, NSFontWeightSemibold)];
    [head addArrangedSubview:VRSpacer()];
    _providerLabel = VRLabel(@"", 11, NSFontWeightMedium);
    _providerLabel.textColor = VRMuted();
    [head addArrangedSubview:_providerLabel];
    [compose addArrangedSubview:head];
    VRFullWidth(head, compose);
    NSView *box = VRPanel(0x191d23);
    box.layer.cornerRadius = 5;
    box.layer.borderWidth = 1;
    box.layer.borderColor = VRColor(0x455360).CGColor;
    [compose addArrangedSubview:box];
    VRFullWidth(box, compose);
    [box.heightAnchor constraintEqualToConstant:38].active = YES;
    NSStackView *line = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 6);
    VRFill(line, box, NSEdgeInsetsMake(3, 10, 3, 5));
    _prompt = [NSTextField textFieldWithString:@""];
    _prompt.identifier = @"command-input";
    _prompt.bordered = NO;
    _prompt.drawsBackground = NO;
    _prompt.font = [NSFont systemFontOfSize:13];
    _prompt.focusRingType = NSFocusRingTypeNone;
    _prompt.textColor = VRText();
    _prompt.placeholderString = @"만들고 싶은 장면이나 바꿀 내용을 입력하세요…";
    _prompt.target = self;
    _prompt.action = @selector(plan:);
    [_prompt setAccessibilityLabel:@"장면 명령"];
    [_prompt setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    _submit = [self action:@"적용"
                    symbol:@"arrow.up"
                     style:VRPrimaryButton
                    target:@selector(plan:)
                      hint:@"명령 적용  Return"];
    _submit.identifier = @"command-submit";
    [line addArrangedSubview:_prompt];
    [line addArrangedSubview:_submit];
    NSStackView *examples = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 6);
    _suggestions = [NSMutableArray new];
    for (NSArray *a in @[
             @[ @"노을로 변경", @"장면 테마를 노을로 바꿔 줘" ], @[ @"수정 배치", @"수정 3개를 추가해 줘" ],
             @[ @"중력 조절", @"중력을 4로 바꿔 줘" ]
         ]) {
        VRActionButton *chip = [self action:a[0]
                                     symbol:@"arrow.up.left"
                                      style:VRSubtleButton
                                     target:@selector(suggest:)
                                       hint:a[1]];
        chip.font = [NSFont systemFontOfSize:11];
        [chip.heightAnchor constraintEqualToConstant:21].active = YES;
        [examples addArrangedSubview:chip];
        [_suggestions addObject:chip];
    }
    [compose addArrangedSubview:examples];
    [examples addArrangedSubview:VRSpacer()];
    VRFullWidth(examples, compose);
}
- (void)buildDrawer {
    _drawer = VRPanel(0x22262d);
    NSStackView *contents = VRStack(NSUserInterfaceLayoutOrientationVertical, 8);
    VRFill(contents, _drawer, NSEdgeInsetsMake(9, 12, 9, 12));
    NSStackView *head = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 7);
    [head addArrangedSubview:VRIconView(@"folder.fill", 13, VRBlue(), 18)];
    _assetSource = [NSSegmentedControl segmentedControlWithLabels:@[ @"기본 액터", @"프로젝트 에셋", @"레벨", @"프리팹" ]
                                                     trackingMode:NSSegmentSwitchTrackingSelectOne
                                                           target:self action:@selector(changeAssetSource:)];
    _assetSource.identifier = @"library-source";
    [_assetSource setAccessibilityLabel:@"콘텐츠 종류"];
    _assetSource.controlSize = NSControlSizeSmall;
    _assetSource.selectedSegment = 0;
    [head addArrangedSubview:_assetSource];
    [head addArrangedSubview:[self action:@"게임 UI…" symbol:@"rectangle.3.group" style:VRSubtleButton target:@selector(showGameUI:) hint:@"게임 화면·위젯·공용 PNG 이미지 편집"]];
    [head addArrangedSubview:VRSpacer()];
    _importAsset = [self action:@"에셋 가져오기…" symbol:@"square.and.arrow.down" style:VRSubtleButton
                         target:@selector(importAsset:) hint:@"OBJ, glTF 또는 GLB 모델을 프로젝트 에셋에 추가"];
    _importAsset.identifier = @"library-import";
    [_importAsset.heightAnchor constraintEqualToConstant:25].active = YES;
    [head addArrangedSubview:_importAsset];
    _place = [self action:@"액터 추가"
                   symbol:@"plus"
                    style:VRPrimaryButton
                   target:@selector(placeAsset:)
                     hint:@"선택한 기본 액터를 레벨에 추가"];
    _place.identifier = @"place-actor";
    [_place.heightAnchor constraintEqualToConstant:25].active = YES;
    [head addArrangedSubview:_place];
    _playGame = [self action:@"시작 레벨에서 플레이" symbol:@"play" style:VRSubtleButton
                       target:@selector(playGame:) hint:@"프로젝트의 시작 레벨에서 플레이"];
    _playGame.identifier = @"play-start-level";
    _newLevel = [self action:@"새 레벨…" symbol:@"plus" style:VRPrimaryButton target:@selector(newLevel:)
                       hint:@"이 프로젝트에 레벨 추가"];
    _newLevel.identifier = @"new-level";
    for (NSButton *b in @[_playGame,_newLevel]) {
        [b.heightAnchor constraintEqualToConstant:25].active = YES;
        [head addArrangedSubview:b];
        b.hidden = YES;
    }
    [contents addArrangedSubview:head];
    VRFullWidth(head, contents);
    NSStackView *assets = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 5);
    assets.distribution = NSStackViewDistributionFillEqually;
    _assetTiles = [NSMutableArray new];
    _chosenKind = @"tree";
    for (NSString *kind in VRKinds()) {
        VRActionButton *tile = [self action:VRKindTitle(kind)
                                     symbol:VRActorSymbol(kind)
                                      style:VRAssetButton
                                     target:@selector(chooseAsset:)
                                       hint:VRKindTitle(kind)];
        tile.identifier = [@"asset-" stringByAppendingString:kind];
        tile.symbolColor = VRActorColor(kind);
        tile.font = [NSFont systemFontOfSize:11 weight:NSFontWeightMedium];
        tile.previewIndex = _assetTiles.count;
        tile.selected = [kind isEqual:_chosenKind];
        [assets addArrangedSubview:tile];
        [_assetTiles addObject:tile];
    }
    NSView *body = [NSView new];
    [contents addArrangedSubview:body];
    VRFullWidth(body, contents);
    _builtinAssets = assets;
    VRFill(assets, body, NSEdgeInsetsZero);
    _projectAssets = [[VRProjectAssets alloc] initWithFrame:NSZeroRect];
    __weak Studio *weakSelf = self;
    _projectAssets.performCommand = ^(NSDictionary *command) { [weakSelf sendAssetCommand:command]; };
    _projectAssets.message = ^(NSString *message) { [weakSelf status:message]; };
    _projectAssets.selectionChanged = ^(BOOL canPlace) {
        Studio *studio = weakSelf;
        if (studio && studio->_assetSource.selectedSegment == 1) studio->_place.enabled = canPlace;
    };
    VRFill(_projectAssets, body, NSEdgeInsetsZero);
    _projectAssets.hidden = YES;
    _levelList = [[VRProjectLevels alloc] initWithFrame:NSZeroRect];
    _levelList.action = ^(NSString *command, NSString *levelID) { [weakSelf manageLevel:command levelID:levelID]; };
    VRFill(_levelList, body, NSEdgeInsetsZero);
    _levelList.hidden = YES;
    _prefabList=[[VRProjectPrefabs alloc] initWithFrame:NSZeroRect];
    _prefabList.performCommand=^(NSString *command,NSString *identifier){[weakSelf managePrefab:command prefabID:identifier];};
    _prefabList.selectionChanged=^(BOOL canPlace){Studio *studio=weakSelf;if(studio && studio->_assetSource.selectedSegment==3)studio->_place.enabled=canPlace;};
    VRFill(_prefabList,body,NSEdgeInsetsZero);_prefabList.hidden=YES;
}
- (void)buildRail:(NSView *)rail {
    NSStackView *bar = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 7);
    VRFill(bar, rail, NSEdgeInsetsMake(0, 7, 0, 10));
    _drawerTab = [self action:@"콘텐츠 드로어"
                       symbol:@"folder"
                        style:VRDockTab
                       target:@selector(toggleDrawer:)
                         hint:@"콘텐츠 드로어 열기 또는 닫기  ⌃Space"];
    _drawerTab.identifier = @"content-drawer";
    _consoleTab = [self action:@"바이브 콘솔"
                        symbol:@"sparkles"
                         style:VRDockTab
                        target:@selector(toggleConsole:)
                          hint:@"바이브 콘솔 열기 또는 닫기"];
    _consoleTab.identifier = @"vibe-console";
    _status = VRLabel(@"프로젝트를 여는 중입니다.", 11, NSFontWeightRegular);
    _status.textColor = VRMuted();
    _status.identifier = @"status";
    [_status setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    [_status setContentCompressionResistancePriority:300
                                      forOrientation:NSLayoutConstraintOrientationHorizontal];
    _engineLabel = VRLabel(@"", 11, NSFontWeightMedium);
    _engineLabel.textColor = VRMuted();
    for (NSView *v in @[
             _drawerTab, _consoleTab, VRDivider(YES), _status, VRDivider(YES),
             VRIconView(@"cpu", 11, VRMuted(), 15), _engineLabel
         ])
        [bar addArrangedSubview:v];
}
- (void)installWorkspace {
    NSApp.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
    NSSize screen = NSScreen.mainScreen.visibleFrame.size;
    NSSize initial =
        NSMakeSize(MIN(1340, MAX(880, screen.width - 70)), MIN(840, MAX(560, screen.height - 84)));
    _window =
        [[NSWindow alloc] initWithContentRect:(NSRect){NSZeroPoint, initial}
                                    styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
                                              NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
                                      backing:NSBackingStoreBuffered
                                        defer:NO];
    _window.minSize = NSMakeSize(835, 550);
    _window.delegate = self;
    _window.title = @"Vibereal Studio";
    _window.backgroundColor = VRColor(0x1d2025);
    _window.titlebarAppearsTransparent = YES;
    [_window center];
    [_window setFrameAutosaveName:@"Vibereal Level Editor"];
    NSRect restoredFrame = _window.frame;
    BOOL titleBarVisible = NO;
    for (NSScreen *screen in NSScreen.screens) {
        NSRect visibleFrame = screen.visibleFrame;
        NSRect titleBar = NSMakeRect(NSMinX(restoredFrame), NSMaxY(restoredFrame) - 48,
                                     NSWidth(restoredFrame), 48);
        NSRect intersection = NSIntersectionRect(titleBar, visibleFrame);
        if (intersection.size.width >= 80 && intersection.size.height >= 30) {
            titleBarVisible = YES;
            break;
        }
    }
    if (!titleBarVisible) {
        NSRect visibleFrame = NSScreen.mainScreen.visibleFrame;
        restoredFrame.size.width = MIN(restoredFrame.size.width, visibleFrame.size.width);
        restoredFrame.size.height = MIN(restoredFrame.size.height, visibleFrame.size.height);
        restoredFrame.origin.x = NSMidX(visibleFrame) - restoredFrame.size.width / 2;
        restoredFrame.origin.y = NSMidY(visibleFrame) - restoredFrame.size.height / 2;
        [_window setFrame:restoredFrame display:NO];
    }
    NSScreen *activeScreen = _window.screen ?: NSScreen.mainScreen;
    if (activeScreen) {
        NSRect activeVisibleFrame = activeScreen.visibleFrame;
        _window.minSize = NSMakeSize(MIN(835, activeVisibleFrame.size.width),
                                     MIN(550, activeVisibleFrame.size.height));
    }
    NSView *root = VRPanel(0x14171b);
    _window.contentView = root;
    NSView *toolbar = VRPanel(0x252930), *rail = VRPanel(0x1e2228), *viewport = [self viewportBox],
           *outliner = [self outlinerPanel], *details = [self detailsPanel], *drawerWell = VRPanel(0x22262d);
    [self buildToolbar:toolbar];
    [self buildRail:rail];
    [self buildConsole];
    [self buildDrawer];
    for (NSView *v in @[ toolbar, rail, viewport, outliner, details, drawerWell ]) {
        v.translatesAutoresizingMaskIntoConstraints = NO;
        [root addSubview:v];
    }
    for (NSView *pane in @[ _console, _drawer ]) {
        pane.translatesAutoresizingMaskIntoConstraints = NO;
        [drawerWell addSubview:pane];
        [NSLayoutConstraint activateConstraints:@[
            [pane.topAnchor constraintEqualToAnchor:drawerWell.topAnchor],
            [pane.leadingAnchor constraintEqualToAnchor:drawerWell.leadingAnchor],
            [pane.trailingAnchor constraintEqualToAnchor:drawerWell.trailingAnchor]
        ]];
        NSLayoutConstraint *height = [pane.heightAnchor constraintEqualToConstant:pane == _drawer ? 136 : 110];
        height.active = YES;
        if (pane == _drawer) _drawerHeight = height;
    }
    _dockHeight = [drawerWell.heightAnchor constraintEqualToConstant:110];
    NSUserDefaults *defaults = NSUserDefaults.standardUserDefaults;
    CGFloat rightWidthValue = [defaults doubleForKey:@"vibereal.workspace.rightWidth"];
    CGFloat outlinerHeightValue = [defaults doubleForKey:@"vibereal.workspace.outlinerHeight"];
    _workspaceConsoleDockHeight = [defaults doubleForKey:@"vibereal.workspace.consoleHeight"];
    _workspaceDrawerDockHeight = [defaults doubleForKey:@"vibereal.workspace.drawerHeight"];
    _workspaceLevelsDockHeight = [defaults doubleForKey:@"vibereal.workspace.levelsHeight"];
    if (_workspaceConsoleDockHeight < 80) _workspaceConsoleDockHeight = 110;
    if (_workspaceDrawerDockHeight < 100) _workspaceDrawerDockHeight = 136;
    if (_workspaceLevelsDockHeight < 184) _workspaceLevelsDockHeight = 184;
    if (rightWidthValue < 247) rightWidthValue = MIN(385, MAX(247, initial.width * .245));
    rightWidthValue = VRClampWorkspaceDimension(rightWidthValue, 247, MIN(560, initial.width * .55));
    if (outlinerHeightValue < 120) outlinerHeightValue = initial.height * .36;
    outlinerHeightValue = VRClampWorkspaceDimension(outlinerHeightValue, 120, initial.height - 270);
    _workspaceOutlinerHeight = [outliner.heightAnchor constraintEqualToConstant:outlinerHeightValue];
    _workspaceRightWidth = [outliner.widthAnchor constraintEqualToConstant:rightWidthValue];
    _workspaceRightWidth.priority = 750;
    [NSLayoutConstraint activateConstraints:@[
        [toolbar.topAnchor constraintEqualToAnchor:root.topAnchor],
        [toolbar.leadingAnchor constraintEqualToAnchor:root.leadingAnchor],
        [toolbar.trailingAnchor constraintEqualToAnchor:root.trailingAnchor],
        [toolbar.heightAnchor constraintEqualToConstant:44],
        [rail.bottomAnchor constraintEqualToAnchor:root.bottomAnchor],
        [rail.leadingAnchor constraintEqualToAnchor:root.leadingAnchor],
        [rail.trailingAnchor constraintEqualToAnchor:root.trailingAnchor],
        [rail.heightAnchor constraintEqualToConstant:32],
        [viewport.topAnchor constraintEqualToAnchor:toolbar.bottomAnchor constant:5],
        [viewport.leadingAnchor constraintEqualToAnchor:root.leadingAnchor constant:5],
        [viewport.trailingAnchor constraintEqualToAnchor:outliner.leadingAnchor constant:-5],
        [viewport.bottomAnchor constraintEqualToAnchor:drawerWell.topAnchor constant:-4],
        [drawerWell.leadingAnchor constraintEqualToAnchor:viewport.leadingAnchor],
        [drawerWell.trailingAnchor constraintEqualToAnchor:viewport.trailingAnchor],
        [drawerWell.bottomAnchor constraintEqualToAnchor:rail.topAnchor constant:-3],
        _dockHeight,
        [outliner.trailingAnchor constraintEqualToAnchor:root.trailingAnchor constant:-5],
        [outliner.topAnchor constraintEqualToAnchor:viewport.topAnchor],
        _workspaceOutlinerHeight,
        _workspaceRightWidth,
        [outliner.widthAnchor constraintGreaterThanOrEqualToConstant:247],
        [outliner.widthAnchor constraintLessThanOrEqualToConstant:560],
        [details.topAnchor constraintEqualToAnchor:outliner.bottomAnchor constant:5],
        [details.trailingAnchor constraintEqualToAnchor:outliner.trailingAnchor],
        [details.leadingAnchor constraintEqualToAnchor:outliner.leadingAnchor],
        [details.bottomAnchor constraintEqualToAnchor:rail.topAnchor constant:-3]
    ]];

    VRWorkspaceResizeHandle *rightDivider = [VRWorkspaceResizeHandle new];
    rightDivider.verticalDivider = YES;
    rightDivider.accessibilityElement = YES;
    rightDivider.accessibilityRole = NSAccessibilitySplitterRole;
    rightDivider.accessibilityLabel = @"뷰포트와 오른쪽 패널 크기 조정";
    __weak Studio *weakSelf = self;
    rightDivider.resize = ^(CGFloat dx, CGFloat dy, BOOL finished) {
        [weakSelf resizeWorkspaceHandle:0 deltaX:dx deltaY:dy finished:finished];
    };
    VRWorkspaceResizeHandle *inspectorDivider = [VRWorkspaceResizeHandle new];
    inspectorDivider.accessibilityElement = YES;
    inspectorDivider.accessibilityRole = NSAccessibilitySplitterRole;
    inspectorDivider.accessibilityLabel = @"아웃라이너와 디테일 높이 조정";
    inspectorDivider.resize = ^(CGFloat dx, CGFloat dy, BOOL finished) {
        [weakSelf resizeWorkspaceHandle:1 deltaX:dx deltaY:dy finished:finished];
    };
    VRWorkspaceResizeHandle *dockDivider = [VRWorkspaceResizeHandle new];
    _workspaceDockDivider = dockDivider;
    dockDivider.accessibilityElement = YES;
    dockDivider.accessibilityRole = NSAccessibilitySplitterRole;
    dockDivider.accessibilityLabel = @"아래 도킹 패널 높이 조정";
    dockDivider.resize = ^(CGFloat dx, CGFloat dy, BOOL finished) {
        [weakSelf resizeWorkspaceHandle:2 deltaX:dx deltaY:dy finished:finished];
    };
    for (NSView *divider in @[ rightDivider, inspectorDivider, dockDivider ]) {
        divider.translatesAutoresizingMaskIntoConstraints = NO;
        [root addSubview:divider positioned:NSWindowAbove relativeTo:nil];
    }
    [NSLayoutConstraint activateConstraints:@[
        [rightDivider.widthAnchor constraintEqualToConstant:8],
        [rightDivider.centerXAnchor constraintEqualToAnchor:outliner.leadingAnchor constant:-2.5],
        [rightDivider.topAnchor constraintEqualToAnchor:viewport.topAnchor],
        [rightDivider.bottomAnchor constraintEqualToAnchor:rail.topAnchor],
        [inspectorDivider.heightAnchor constraintEqualToConstant:8],
        [inspectorDivider.centerYAnchor constraintEqualToAnchor:outliner.bottomAnchor constant:2.5],
        [inspectorDivider.leadingAnchor constraintEqualToAnchor:outliner.leadingAnchor],
        [inspectorDivider.trailingAnchor constraintEqualToAnchor:outliner.trailingAnchor],
        [dockDivider.heightAnchor constraintEqualToConstant:8],
        [dockDivider.centerYAnchor constraintEqualToAnchor:drawerWell.topAnchor constant:-2.5],
        [dockDivider.leadingAnchor constraintEqualToAnchor:drawerWell.leadingAnchor],
        [dockDivider.trailingAnchor constraintEqualToAnchor:drawerWell.trailingAnchor]
    ]];
    [self showDock:1];
}
- (void)resizeWorkspaceHandle:(NSInteger)kind deltaX:(CGFloat)dx deltaY:(CGFloat)dy finished:(BOOL)finished {
    NSView *root = _window.contentView;
    if (!root) return;
    if (kind == 0) {
        _workspaceRightWidth.constant = VRClampWorkspaceDimension(_workspaceRightWidth.constant - dx, 247, MIN(560, root.bounds.size.width * .55));
    } else if (kind == 1) {
        CGFloat dock = MAX(_dockHeight.constant, 0);
        _workspaceOutlinerHeight.constant = VRClampWorkspaceDimension(_workspaceOutlinerHeight.constant - dy, 120,
                                                                         root.bounds.size.height - 150 - dock);
    } else if (_dock == 1 || _dock == 2) {
        BOOL levels = _dock == 2 && _assetSource.selectedSegment == 2;
        CGFloat minimum = _dock == 2 ? (_assetSource.selectedSegment != 0 ? 184 : 136) : 80;
        CGFloat maximum = root.bounds.size.height - 44 - 32 - 180;
        _dockHeight.constant = VRClampWorkspaceDimension(_dockHeight.constant + dy, minimum, maximum);
        if (_dock == 1) _workspaceConsoleDockHeight = _dockHeight.constant;
        else if (levels) _workspaceLevelsDockHeight = _dockHeight.constant;
        else _workspaceDrawerDockHeight = _dockHeight.constant;
        if (_dock == 2) _drawerHeight.constant = _dockHeight.constant;
    }
    [root layoutSubtreeIfNeeded];
    if (!finished) return;
    NSUserDefaults *defaults = NSUserDefaults.standardUserDefaults;
    [defaults setDouble:_workspaceRightWidth.constant forKey:@"vibereal.workspace.rightWidth"];
    [defaults setDouble:_workspaceOutlinerHeight.constant forKey:@"vibereal.workspace.outlinerHeight"];
    [defaults setDouble:_workspaceConsoleDockHeight forKey:@"vibereal.workspace.consoleHeight"];
    [defaults setDouble:_workspaceDrawerDockHeight forKey:@"vibereal.workspace.drawerHeight"];
    [defaults setDouble:_workspaceLevelsDockHeight forKey:@"vibereal.workspace.levelsHeight"];
}
- (void)resetWorkspaceLayout:(id)sender {
    (void)sender;
    NSUserDefaults *defaults = NSUserDefaults.standardUserDefaults;
    for (NSString *key in @[@"vibereal.workspace.rightWidth", @"vibereal.workspace.outlinerHeight",
                            @"vibereal.workspace.consoleHeight", @"vibereal.workspace.drawerHeight",
                            @"vibereal.workspace.levelsHeight"])
        [defaults removeObjectForKey:key];
    NSRect bounds = _window.contentView.bounds;
    _workspaceRightWidth.constant = MIN(385, MAX(247, bounds.size.width * .245));
    _workspaceOutlinerHeight.constant = bounds.size.height * .36;
    _workspaceConsoleDockHeight = 110;
    _workspaceDrawerDockHeight = 136;
    _workspaceLevelsDockHeight = 184;
    if (_dock == 1) _dockHeight.constant = _workspaceConsoleDockHeight;
    if (_dock == 2) {
        BOOL levels = _assetSource.selectedSegment == 2;
        CGFloat drawerMinimum = _assetSource.selectedSegment != 0 ? 184 : 136;
        CGFloat preferred = levels ? _workspaceLevelsDockHeight : _workspaceDrawerDockHeight;
        _dockHeight.constant = MAX(preferred, drawerMinimum);
        _drawerHeight.constant = _dockHeight.constant;
    }
    [_window.contentView layoutSubtreeIfNeeded];
}
- (void)windowDidChangeScreen:(NSNotification *)notification {
    if (notification.object != _window) return;
    NSScreen *screen = _window.screen ?: NSScreen.mainScreen;
    if (!screen) return;
    NSRect visibleFrame = screen.visibleFrame;
    _window.minSize = NSMakeSize(MIN(835, visibleFrame.size.width), MIN(550, visibleFrame.size.height));
    NSRect frame = _window.frame;
    frame.size.width = MIN(frame.size.width, visibleFrame.size.width);
    frame.size.height = MIN(frame.size.height, visibleFrame.size.height);
    NSRect titleBar = NSMakeRect(NSMinX(frame), NSMaxY(frame) - 48, NSWidth(frame), 48);
    NSRect visibleTitleBar = NSIntersectionRect(titleBar, visibleFrame);
    if (visibleTitleBar.size.width < 80 || visibleTitleBar.size.height < 30) {
        frame.origin.x = NSMidX(visibleFrame) - frame.size.width / 2;
        frame.origin.y = NSMidY(visibleFrame) - frame.size.height / 2;
    }
    if (!NSEqualRects(frame, _window.frame)) [_window setFrame:frame display:YES animate:NO];
}
@end
