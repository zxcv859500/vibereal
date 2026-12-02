#import "ProjectAssets.h"
#import "ModelThumbnail.h"
#import "WorkspaceChrome.h"

@interface VRProjectAssets () <NSSearchFieldDelegate, NSTableViewDataSource, NSTableViewDelegate>
@end

@implementation VRProjectAssets {
    NSSearchField *_search;
    NSTableView *_list;
    NSScrollView *_scroll;
    NSView *_empty;
    NSTextField *_emptyTitle, *_emptyHint, *_meshInfo;
    NSImageView *_preview;
    NSButton *_replace, *_rename, *_remove;
    NSArray *_assets, *_visible;
    NSDictionary *_usage, *_previewMesh;
    NSString *_selectedID;
    NSOperationQueue *_renderQueue;
    BOOL _editing, _reloading;
}

- (instancetype)initWithFrame:(NSRect)frame {
    if (!(self = [super initWithFrame:frame]))
        return nil;
    _renderQueue = [NSOperationQueue new];
    _renderQueue.maxConcurrentOperationCount = 1;
    _renderQueue.qualityOfService = NSQualityOfServiceUtility;

    NSStackView *tools = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 6);
    _search = [NSSearchField new];
    _search.placeholderString = @"프로젝트 에셋 검색";
    _search.identifier = @"library-search";
    [_search setAccessibilityLabel:@"프로젝트 에셋 검색"];
    _search.font = [NSFont systemFontOfSize:12];
    _search.delegate = self;
    [_search setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    _replace = [VRActionButton button:@"모델 교체…"
                               symbol:@"arrow.triangle.2.circlepath"
                                style:VRSubtleButton
                               target:self
                               action:@selector(replaceSelected:)];
    _replace.identifier = @"library-reimport";
    _replace.toolTip = @"다른 OBJ로 교체하여 이 에셋을 사용한 모든 액터에 적용";
    _rename = [VRActionButton button:@"이름 변경"
                              symbol:@"pencil"
                               style:VRSubtleButton
                              target:self
                              action:@selector(renameSelected:)];
    _remove = [VRActionButton button:@"삭제"
                              symbol:@"trash"
                               style:VRSubtleButton
                              target:self
                              action:@selector(removeSelected:)];
    _rename.identifier = @"library-rename";
    _remove.identifier = @"library-delete";
    for (NSControl *control in @[ _search, _replace, _rename, _remove ]) {
        [tools addArrangedSubview:control];
        [control.heightAnchor constraintEqualToConstant:24].active = YES;
    }

    _list = [NSTableView new];
    _list.identifier = @"library-list";
    [_list setAccessibilityLabel:@"프로젝트 에셋 목록"];
    _list.headerView = nil;
    _list.style = NSTableViewStyleFullWidth;
    _list.backgroundColor = VRColor(0x1c2026);
    _list.rowHeight = 25;
    _list.intercellSpacing = NSMakeSize(0, 1);
    _list.allowsMultipleSelection = NO;
    _list.focusRingType = NSFocusRingTypeNone;
    _list.delegate = self;
    _list.dataSource = self;
    _list.target = self;
    _list.doubleAction = @selector(placeSelected:);
    [_list addTableColumn:[[NSTableColumn alloc] initWithIdentifier:@"asset"]];
    _list.columnAutoresizingStyle = NSTableViewLastColumnOnlyAutoresizingStyle;
    _scroll = [NSScrollView new];
    _scroll.wantsLayer = YES;
    _scroll.layer.cornerRadius = 4;
    _scroll.hasVerticalScroller = YES;
    _scroll.drawsBackground = NO;
    _scroll.documentView = _list;

    _empty = VRStack(NSUserInterfaceLayoutOrientationVertical, 3);
    [(NSStackView *)_empty setAlignment:NSLayoutAttributeCenterX];
    _emptyTitle = VRLabel(@"", 12, NSFontWeightMedium);
    _emptyHint = VRLabel(@"", 11, NSFontWeightRegular);
    _emptyHint.textColor = VRMuted();
    [(NSStackView *)_empty addArrangedSubview:_emptyTitle];
    [(NSStackView *)_empty addArrangedSubview:_emptyHint];

    NSView *card = VRPanel(0x292f37);
    card.layer.cornerRadius = 4;
    _preview = [NSImageView new];
    _preview.imageScaling = NSImageScaleProportionallyUpOrDown;
    [_preview setAccessibilityLabel:@"선택한 모델 미리보기"];
    _meshInfo = VRLabel(@"", 10, NSFontWeightRegular);
    _meshInfo.textColor = VRMuted();
    _meshInfo.alignment = NSTextAlignmentCenter;

    for (NSView *v in @[ tools, _scroll, _empty, card ]) {
        v.translatesAutoresizingMaskIntoConstraints = NO;
        [self addSubview:v];
    }
    for (NSView *v in @[ _preview, _meshInfo ]) {
        v.translatesAutoresizingMaskIntoConstraints = NO;
        [card addSubview:v];
    }
    [NSLayoutConstraint activateConstraints:@[
        [card.trailingAnchor constraintEqualToAnchor:self.trailingAnchor],
        [card.widthAnchor constraintEqualToConstant:130],
        [card.topAnchor constraintEqualToAnchor:self.topAnchor],
        [card.bottomAnchor constraintEqualToAnchor:self.bottomAnchor],
        [tools.topAnchor constraintEqualToAnchor:self.topAnchor],
        [tools.leadingAnchor constraintEqualToAnchor:self.leadingAnchor],
        [tools.trailingAnchor constraintEqualToAnchor:card.leadingAnchor constant:-9],
        [_scroll.topAnchor constraintEqualToAnchor:tools.bottomAnchor constant:6],
        [_scroll.leadingAnchor constraintEqualToAnchor:tools.leadingAnchor],
        [_scroll.trailingAnchor constraintEqualToAnchor:tools.trailingAnchor],
        [_scroll.bottomAnchor constraintEqualToAnchor:self.bottomAnchor],
        [_empty.centerXAnchor constraintEqualToAnchor:_scroll.centerXAnchor],
        [_empty.centerYAnchor constraintEqualToAnchor:_scroll.centerYAnchor],
        [_preview.topAnchor constraintEqualToAnchor:card.topAnchor constant:3],
        [_preview.leadingAnchor constraintEqualToAnchor:card.leadingAnchor constant:3],
        [_preview.trailingAnchor constraintEqualToAnchor:card.trailingAnchor constant:-3],
        [_preview.bottomAnchor constraintEqualToAnchor:_meshInfo.topAnchor constant:-2],
        [_meshInfo.heightAnchor constraintEqualToConstant:14],
        [_meshInfo.leadingAnchor constraintEqualToAnchor:card.leadingAnchor constant:4],
        [_meshInfo.trailingAnchor constraintEqualToAnchor:card.trailingAnchor constant:-4],
        [_meshInfo.bottomAnchor constraintEqualToAnchor:card.bottomAnchor constant:-5]
    ]];
    return self;
}
- (void)displayAssets:(NSArray *)assets usage:(NSDictionary *)usage editing:(BOOL)editing {
    _assets = assets ?: @[];
    _editing = editing;
    _usage = usage;
    [self refresh];
}
- (void)revealAsset:(NSString *)assetID {
    _selectedID = assetID;
    _search.stringValue = @"";
    [self refresh];
}
- (void)refresh {
    NSString *query =
        [_search.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
    NSMutableArray *matches = [NSMutableArray array];
    BOOL known = NO;
    for (NSDictionary *asset in _assets) {
        if ([asset[@"id"] isEqual:_selectedID])
            known = YES;
        if (!query.length || [VRString(asset[@"name"]) localizedCaseInsensitiveContainsString:query])
            [matches addObject:asset];
    }
    if (!known)
        _selectedID = [matches.firstObject objectForKey:@"id"];
    _visible = matches;
    _reloading = YES;
    [_list reloadData];
    NSUInteger row =
        [_visible indexOfObjectPassingTest:^BOOL(NSDictionary *asset, NSUInteger idx, BOOL *stop) {
            return [asset[@"id"] isEqual:self->_selectedID];
        }];
    if (row == NSNotFound)
        [_list deselectAll:nil];
    else {
        [_list selectRowIndexes:[NSIndexSet indexSetWithIndex:row] byExtendingSelection:NO];
        [_list scrollRowToVisible:(NSInteger)row];
    }
    _reloading = NO;
    _empty.hidden = _visible.count > 0;
    _emptyTitle.stringValue = _assets.count ? @"검색 결과가 없습니다" : @"아직 프로젝트 에셋이 없습니다";
    _emptyHint.stringValue =
        _assets.count ? @"다른 이름으로 검색하세요." : @"OBJ 가져오기로 모델을 추가하세요.";
    [self updateSelection];
}
- (void)controlTextDidChange:(NSNotification *)note {
    [self refresh];
}
- (NSInteger)numberOfRowsInTableView:(NSTableView *)table {
    return _visible.count;
}
- (NSView *)tableView:(NSTableView *)table viewForTableColumn:(NSTableColumn *)column row:(NSInteger)row {
    NSDictionary *asset = _visible[row];
    NSTableCellView *cell = [NSTableCellView new];
    NSStackView *line = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 7);
    VRFill(line, cell, NSEdgeInsetsMake(0, 9, 0, 9));
    [line addArrangedSubview:VRIconView(@"cube", 12, VRBlue(), 16)];
    NSTextField *name = VRLabel(VRString(asset[@"name"]), 12, NSFontWeightMedium);
    [name setContentCompressionResistancePriority:350 forOrientation:NSLayoutConstraintOrientationHorizontal];
    [line addArrangedSubview:name];
    [line addArrangedSubview:VRSpacer()];
    NSTextField *uses =
        VRLabel([NSString stringWithFormat:@"배치 %@", _usage[asset[@"id"]] ?: @0], 10, NSFontWeightRegular);
    uses.textColor = VRMuted();
    [line addArrangedSubview:uses];
    cell.textField = name;
    cell.toolTip = name.stringValue;
    return cell;
}
- (void)tableViewSelectionDidChange:(NSNotification *)note {
    if (_reloading)
        return;
    _selectedID = self.selectedAsset[@"id"];
    [self updateSelection];
}
- (NSDictionary *)selectedAsset {
    NSInteger row = _list.selectedRow;
    return row < 0 || row >= (NSInteger)_visible.count ? nil : _visible[row];
}
- (void)updateSelection {
    NSDictionary *asset = self.selectedAsset, *mesh = asset[@"model"];
    BOOL enabled = asset && _editing;
    _replace.enabled = _rename.enabled = _remove.enabled = enabled;
    if (self.selectionChanged)
        self.selectionChanged(enabled);
    _meshInfo.stringValue =
        mesh ? [NSString stringWithFormat:@"삼각형 %lu개", (unsigned long)([mesh[@"indices"] count] / 3)]
             : @"";
    if (_previewMesh == mesh || [_previewMesh isEqual:mesh])
        return;
    _previewMesh = mesh;
    [_renderQueue cancelAllOperations];
    _preview.image = nil;
    if (!mesh)
        return;
    __weak VRProjectAssets *weakSelf = self;
    [_renderQueue addOperationWithBlock:^{
        NSBitmapImageRep *bitmap = VRModelThumbnail(mesh);
        [[NSOperationQueue mainQueue] addOperationWithBlock:^{
            VRProjectAssets *library = weakSelf;
            if (!library || library->_previewMesh != mesh || !bitmap)
                return;
            NSImage *image = [[NSImage alloc] initWithSize:NSMakeSize(bitmap.pixelsWide, bitmap.pixelsHigh)];
            [image addRepresentation:bitmap];
            library->_preview.image = image;
        }];
    }];
}
- (void)placeSelected:(id)sender {
    NSDictionary *asset = self.selectedAsset;
    if (_editing && asset && self.performCommand)
        self.performCommand(@{@"type" : @"assetPlace", @"assetId" : asset[@"id"]});
}
- (void)replaceSelected:(id)sender {
    NSDictionary *asset = self.selectedAsset;
    if (!_editing || !asset)
        return;
    NSOpenPanel *panel = [NSOpenPanel openPanel];
    panel.allowedFileTypes = @[ @"obj" ];
    panel.prompt = @"모델 교체";
    panel.message =
        [NSString stringWithFormat:@"‘%@’의 새 OBJ를 선택하세요. 이미 배치한 액터에도 적용됩니다.",
                                   VRString(asset[@"name"])];
    [panel beginSheetModalForWindow:self.window
                  completionHandler:^(NSModalResponse result) {
                      if (result == NSModalResponseOK && panel.URL && self.performCommand)
                          self.performCommand(@{
                              @"type" : @"assetReimport",
                              @"assetId" : asset[@"id"],
                              @"path" : panel.URL.path
                          });
                  }];
}
- (void)renameSelected:(id)sender {
    NSDictionary *asset = self.selectedAsset;
    if (!_editing || !asset)
        return;
    NSAlert *sheet = [NSAlert new];
    sheet.messageText = @"에셋 이름 변경";
    NSTextField *name = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 290, 25)];
    name.stringValue = VRString(asset[@"name"]);
    [name setAccessibilityLabel:@"새 에셋 이름"];
    sheet.accessoryView = name;
    [sheet addButtonWithTitle:@"변경"];
    [sheet addButtonWithTitle:@"취소"];
    sheet.window.initialFirstResponder = name;
    [sheet beginSheetModalForWindow:self.window
                  completionHandler:^(NSModalResponse result) {
                      if (result == NSAlertFirstButtonReturn && self.performCommand)
                          self.performCommand(@{
                              @"type" : @"assetRename",
                              @"assetId" : asset[@"id"],
                              @"name" : name.stringValue
                          });
                  }];
    [sheet.window makeFirstResponder:name];
    [name selectText:nil];
}
- (void)removeSelected:(id)sender {
    NSDictionary *asset = self.selectedAsset;
    if (!_editing || !asset)
        return;
    NSAlert *sheet = [NSAlert new];
    sheet.messageText = [NSString stringWithFormat:@"‘%@’ 에셋을 삭제할까요?", VRString(asset[@"name"])];
    sheet.informativeText =
        @"프로젝트 에셋 목록에서 삭제합니다. 이미 레벨에 배치한 액터의 모델은 그대로 유지됩니다.";
    [sheet addButtonWithTitle:@"취소"];
    [sheet addButtonWithTitle:@"삭제"];
    [sheet beginSheetModalForWindow:self.window
                  completionHandler:^(NSModalResponse result) {
                      if (result == NSAlertSecondButtonReturn && self.performCommand)
                          self.performCommand(@{@"type" : @"assetDelete", @"assetId" : asset[@"id"]});
                  }];
}
@end
