#import "ProjectAssets.h"
#import "ModelThumbnail.h"
#import "WorkspaceChrome.h"
#import <stdint.h>
#import <string.h>

@interface VRProjectAssets () <NSSearchFieldDelegate, NSTableViewDataSource, NSTableViewDelegate, NSWindowDelegate, NSSoundDelegate>
@end

static NSString *VRProjectAssetKind(NSDictionary *asset) {
    NSString *kind = VRString(asset[@"kind"]);
    return kind.length ? kind : @"mesh";
}

static uint16_t VRReadLE16(const uint8_t *bytes) {
    return (uint16_t)bytes[0] | (uint16_t)bytes[1] << 8;
}

static uint32_t VRReadLE32(const uint8_t *bytes) {
    return (uint32_t)bytes[0] | (uint32_t)bytes[1] << 8 | (uint32_t)bytes[2] << 16 | (uint32_t)bytes[3] << 24;
}

static NSDictionary *VRProjectWAVInfo(NSString *encoded) {
    NSData *wav = [[NSData alloc] initWithBase64EncodedString:encoded options:0];
    if (wav.length < 44 || wav.length > (8u << 20)) return nil;
    const uint8_t *bytes = wav.bytes;
    if (memcmp(bytes, "RIFF", 4) || memcmp(bytes + 8, "WAVE", 4) || (uint64_t)VRReadLE32(bytes + 4) + 8 != wav.length) return nil;
    BOOL hasFormat = NO, hasData = NO;
    uint16_t channels = 0, bits = 0, alignment = 0;
    uint32_t rate = 0, byteRate = 0, payload = 0;
    for (NSUInteger offset = 12; offset < wav.length;) {
        if (wav.length - offset < 8) return nil;
        uint32_t size = VRReadLE32(bytes + offset + 4);
        uint64_t start = (uint64_t)offset + 8, end = start + size, next = end + (size & 1);
        if (end > wav.length || next > wav.length) return nil;
        if (!memcmp(bytes + offset, "fmt ", 4)) {
            if (hasFormat || size < 16 || VRReadLE16(bytes + start) != 1) return nil;
            hasFormat = YES;
            channels = VRReadLE16(bytes + start + 2); rate = VRReadLE32(bytes + start + 4);
            byteRate = VRReadLE32(bytes + start + 8); alignment = VRReadLE16(bytes + start + 12);
            bits = VRReadLE16(bytes + start + 14);
            if (size != 16 && (size < 18 || VRReadLE16(bytes + start + 16) != size - 18)) return nil;
        } else if (!memcmp(bytes + offset, "data", 4)) {
            if (hasData) return nil;
            hasData = YES; payload = size;
        }
        offset = (NSUInteger)next;
    }
    uint32_t frame = (uint32_t)channels * (bits / 8);
    if (!hasFormat || !hasData || !payload || channels < 1 || channels > 2 || rate < 8000 || rate > 48000 ||
        (bits != 8 && bits != 16) || alignment != frame || byteRate != rate * frame || payload % frame) return nil;
    uint64_t duration = (uint64_t)(payload / frame) * 1000 / rate;
    if (!duration || duration > 120000) return nil;
    return @{ @"sampleRate": @(rate), @"channels": @(channels), @"bits": @(bits), @"durationMS": @(duration) };
}

@implementation VRProjectAssets {
    NSSearchField *_search;
    NSTableView *_list;
    NSScrollView *_scroll;
    NSView *_empty;
    NSTextField *_emptyTitle, *_emptyHint, *_meshInfo;
    NSImageView *_preview;
    NSButton *_replace, *_rename, *_sourceEdit, *_usageDetails, *_deduplicate, *_audioPlay, *_audioStop, *_replaceAndDelete, *_folder, *_tags, *_remove;
    NSStackView *_assetActions;
    NSPopUpButton *_baseColor;
    NSArray *_assets, *_visible, *_sourceIDs;
    NSDictionary *_usage, *_assetDedup, *_previewMesh;
    NSString *_previewPNG;
    NSString *_audioAssetID, *_audioWAV;
    NSSound *_audioSound;
    NSString *_audioInfoWAV;
    NSDictionary *_audioInfo;
    NSString *_selectedID, *_projectRevision;
    NSWindow *_sourceWindow;
    NSTextView *_sourceTextView;
    NSTextField *_sourceHint;
    NSButton *_sourceApply, *_sourceCancel;
    NSString *_sourceAssetID, *_sourceRevision;
    NSOperationQueue *_renderQueue;
    BOOL _editing, _reloading, _sourceSaving;
}

- (void)dealloc {
    [self stopAudioPreview:nil];
    [_renderQueue cancelAllOperations];
}

- (instancetype)initWithFrame:(NSRect)frame {
    if (!(self = [super initWithFrame:frame]))
        return nil;
    _renderQueue = [NSOperationQueue new];
    _renderQueue.maxConcurrentOperationCount = 1;
    _renderQueue.qualityOfService = NSQualityOfServiceUtility;

    NSStackView *tools = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 6);
    _search = [NSSearchField new];
    _search.placeholderString = @"이름·태그·폴더·출처 메타데이터 검색";
    _search.identifier = @"library-search";
    [_search setAccessibilityLabel:@"프로젝트 에셋 검색"];
    _search.font = [NSFont systemFontOfSize:12];
    _search.delegate = self;
    [_search setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    _replace = [VRActionButton button:@"파일 다시 연결…"
                               symbol:@"arrow.triangle.2.circlepath"
                                style:VRSubtleButton
                               target:self
                               action:@selector(replaceSelected:)];
    _replace.identifier = @"library-reimport";
    _replace.toolTip = @"새 파일을 프로젝트에 복사하고 같은 에셋 ID와 사용처를 유지합니다. 원본 파일 경로는 저장하지 않습니다.";
    _sourceEdit = [VRActionButton button:@"OBJ 원본 편집…"
                                  symbol:@"chevron.left.forwardslash.chevron.right"
                                   style:VRSubtleButton
                                  target:self
                                  action:@selector(editSourceSelected:)];
    _sourceEdit.identifier = @"library-source-edit";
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
    for (NSControl *control in @[ _search, _replace, _sourceEdit, _rename, _remove ]) {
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
    _usageDetails = [VRActionButton button:@"사용처…"
                                    symbol:@"list.bullet.rectangle"
                                     style:VRSubtleButton
                                    target:self
                                    action:@selector(showUsageDetails:)];
    _usageDetails.identifier = @"library-usage";
    [_usageDetails setAccessibilityLabel:@"프로젝트 에셋 사용처 보기"];
    _audioPlay = [VRActionButton button:@"미리 듣기" symbol:@"play.fill" style:VRSubtleButton target:self action:@selector(playAudioPreview:)];
    _audioPlay.identifier = @"library-audio-play";
    _audioStop = [VRActionButton button:@"중지" symbol:@"stop.fill" style:VRSubtleButton target:self action:@selector(stopAudioPreview:)];
    _audioStop.identifier = @"library-audio-stop";
    _audioPlay.hidden = _audioStop.hidden = YES;
    _deduplicate = [VRActionButton button:@"중복 통합"
                                   symbol:@"square.3.layers.3d"
                                    style:VRSubtleButton
                                   target:self
                                   action:@selector(deduplicateSelected:)];
    _deduplicate.identifier = @"library-deduplicate";
    [_deduplicate setAccessibilityLabel:@"같은 내용의 프로젝트 에셋 통합"];
    _replaceAndDelete = [VRActionButton button:@"참조 대체 후 삭제…"
                                        symbol:@"arrow.triangle.swap"
                                         style:VRSubtleButton
                                        target:self
                                        action:@selector(replaceReferencesAndDeleteSelected:)];
    _replaceAndDelete.identifier = @"library-replace-references-delete";
    [_replaceAndDelete setAccessibilityLabel:@"같은 종류의 에셋으로 모든 사용처를 바꾸고 원본 삭제"];
    _folder = [VRActionButton button:@"프로젝트 폴더 이동…"
                              symbol:@"folder"
                               style:VRSubtleButton
                              target:self
                              action:@selector(moveSelectedToBundleFolder:)];
    _folder.identifier = @"library-storage-folder";
    [_folder setAccessibilityLabel:@"선택한 에셋 파일과 OBJ 원본을 프로젝트 안의 다른 폴더로 이동"];
    _tags = [VRActionButton button:@"메타데이터…" symbol:@"tag" style:VRSubtleButton target:self action:@selector(editMetadataSelected:)];
    _tags.identifier = @"library-metadata";
    [_tags setAccessibilityLabel:@"선택한 프로젝트 에셋의 태그·라이선스·출처 메타데이터 편집"];
    _assetActions = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 6);
    [_assetActions addArrangedSubview:_usageDetails];
    [_assetActions addArrangedSubview:_deduplicate];
    [_assetActions addArrangedSubview:_audioPlay];
    [_assetActions addArrangedSubview:_audioStop];
    _baseColor = [NSPopUpButton new];
    _baseColor.identifier = @"library-base-color";
    _baseColor.target = self;
    _baseColor.action = @selector(chooseBaseColor:);
    [_baseColor setAccessibilityLabel:@"정적 메시 기본색 PNG"];

    for (NSView *v in @[ tools, _scroll, _empty, card ]) {
        v.translatesAutoresizingMaskIntoConstraints = NO;
        [self addSubview:v];
    }
    for (NSView *v in @[ _preview, _meshInfo, _assetActions, _replaceAndDelete, _folder, _tags, _baseColor ]) {
        v.translatesAutoresizingMaskIntoConstraints = NO;
        [card addSubview:v];
    }
    [NSLayoutConstraint activateConstraints:@[
        [card.trailingAnchor constraintEqualToAnchor:self.trailingAnchor],
        [card.widthAnchor constraintEqualToConstant:190],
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
        [_meshInfo.bottomAnchor constraintEqualToAnchor:_assetActions.topAnchor constant:-3],
        [_assetActions.leadingAnchor constraintEqualToAnchor:card.leadingAnchor constant:7],
        [_assetActions.trailingAnchor constraintEqualToAnchor:card.trailingAnchor constant:-7],
        [_assetActions.heightAnchor constraintEqualToConstant:24],
        [_assetActions.bottomAnchor constraintEqualToAnchor:_replaceAndDelete.topAnchor constant:-3],
        [_replaceAndDelete.leadingAnchor constraintEqualToAnchor:card.leadingAnchor constant:7],
        [_replaceAndDelete.trailingAnchor constraintEqualToAnchor:card.trailingAnchor constant:-7],
        [_replaceAndDelete.heightAnchor constraintEqualToConstant:24],
        [_replaceAndDelete.bottomAnchor constraintEqualToAnchor:_folder.topAnchor constant:-3],
        [_folder.leadingAnchor constraintEqualToAnchor:card.leadingAnchor constant:7],
        [_folder.trailingAnchor constraintEqualToAnchor:card.trailingAnchor constant:-7],
        [_folder.heightAnchor constraintEqualToConstant:24],
        [_folder.bottomAnchor constraintEqualToAnchor:_tags.topAnchor constant:-3],
        [_tags.leadingAnchor constraintEqualToAnchor:card.leadingAnchor constant:7],
        [_tags.trailingAnchor constraintEqualToAnchor:card.trailingAnchor constant:-7],
        [_tags.heightAnchor constraintEqualToConstant:24],
        [_tags.bottomAnchor constraintEqualToAnchor:_baseColor.topAnchor constant:-3],
        [_baseColor.leadingAnchor constraintEqualToAnchor:card.leadingAnchor constant:7],
        [_baseColor.trailingAnchor constraintEqualToAnchor:card.trailingAnchor constant:-7],
        [_baseColor.heightAnchor constraintEqualToConstant:24],
        [_baseColor.bottomAnchor constraintEqualToAnchor:card.bottomAnchor constant:-5]
    ]];
    return self;
}
- (void)displayAssets:(NSArray *)assets usage:(NSDictionary *)usage editing:(BOOL)editing {
	[self displayAssets:assets usage:usage sourceIDs:@[] dedupInfo:@{} projectRevision:@"" editing:editing];
}
- (void)displayAssets:(NSArray *)assets usage:(NSDictionary *)usage sourceIDs:(NSArray *)sourceIDs editing:(BOOL)editing {
	[self displayAssets:assets usage:usage sourceIDs:sourceIDs dedupInfo:@{} projectRevision:@"" editing:editing];
}
- (void)displayAssets:(NSArray *)assets
                 usage:(NSDictionary *)usage
             sourceIDs:(NSArray *)sourceIDs
             dedupInfo:(NSDictionary *)dedupInfo
       projectRevision:(NSString *)projectRevision
               editing:(BOOL)editing {
    _assets = assets ?: @[];
    _sourceIDs = sourceIDs ?: @[];
    _editing = editing;
    _usage = usage;
    _assetDedup = dedupInfo ?: @{};
    _projectRevision = projectRevision ?: @"";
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
        NSArray *tags = [asset[@"tags"] isKindOfClass:NSArray.class] ? asset[@"tags"] : @[];
        NSString *searchable = [NSString stringWithFormat:@"%@ %@ %@ %@ %@ %@ %@ %@", VRString(asset[@"name"]), VRString(asset[@"bundleFolder"]), VRProjectAssetKind(asset), [tags componentsJoinedByString:@" "], VRString(asset[@"license"]), VRString(asset[@"sourceUrl"]), VRString(asset[@"creator"]), VRString(asset[@"creationTool"])];
        if (!query.length || [searchable localizedCaseInsensitiveContainsString:query])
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
        _assets.count ? @"다른 이름으로 검색하세요." : @"에셋 가져오기로 PNG, PCM WAV 또는 정적 모델을 추가하세요.";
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
    NSString *kind = VRProjectAssetKind(asset);
    NSString *symbol = [kind isEqual:@"image"] ? @"photo" : [kind isEqual:@"audio"] ? @"waveform" : @"cube";
    [line addArrangedSubview:VRIconView(symbol, 12, VRBlue(), 16)];
    NSTextField *name = VRLabel(VRString(asset[@"name"]), 12, NSFontWeightMedium);
    [name setContentCompressionResistancePriority:350 forOrientation:NSLayoutConstraintOrientationHorizontal];
    [line addArrangedSubview:name];
    [line addArrangedSubview:VRSpacer()];
    NSTextField *uses =
        VRLabel([NSString stringWithFormat:@"배치 %@", _usage[asset[@"id"]] ?: @0], 10, NSFontWeightRegular);
    uses.textColor = VRMuted();
    [line addArrangedSubview:uses];
    cell.textField = name;
    cell.toolTip = [kind isEqual:@"image"] ? [NSString stringWithFormat:@"%@ · PNG 이미지", name.stringValue]
                  : [kind isEqual:@"audio"] ? [NSString stringWithFormat:@"%@ · PCM WAV 오디오", name.stringValue]
                                             : name.stringValue;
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
    BOOL image = [asset[@"kind"] isEqual:@"image"];
    BOOL audio = [asset[@"kind"] isEqual:@"audio"];
    NSString *assetID = VRString(asset[@"id"]), *wav = VRString(asset[@"audioWav"]);
    if (_audioSound && (!enabled || ![assetID isEqualToString:_audioAssetID] || ![wav isEqualToString:_audioWAV]))
        [self stopAudioPreview:nil];
    BOOL hasUV = [mesh[@"texcoords"] isKindOfClass:NSArray.class] && [mesh[@"texcoords"] count] > 0;
    [_baseColor removeAllItems];
    NSMenuItem *none = [_baseColor.menu addItemWithTitle:@"기본색 연결 안 함" action:nil keyEquivalent:@""];
    none.representedObject = @"";
    NSString *baseColorID = VRString(asset[@"baseColorImageId"]);
    if (!baseColorID) baseColorID = @"";
    for (NSDictionary *candidate in _assets) {
        if (![candidate[@"kind"] isEqual:@"image"]) continue;
        NSMenuItem *item = [_baseColor.menu addItemWithTitle:VRString(candidate[@"name"]) action:nil keyEquivalent:@""];
        item.representedObject = candidate[@"id"];
        if ([item.representedObject isEqual:baseColorID]) [_baseColor selectItem:item];
    }
    if ([baseColorID isEqual:@""]) [_baseColor selectItem:none];
    _baseColor.enabled = enabled && !image && hasUV;
    _baseColor.toolTip = hasUV ? @"프로젝트 PNG를 정적 메시의 기본색으로 연결합니다. 브라우저와 네이티브 에셋 라이브러리 미리보기에서 표시합니다. 네이티브 뷰포트와 게임 실행기에는 아직 표시되지 않습니다." : @"메시 UV가 있어야 기본색 이미지를 연결할 수 있습니다.";
    _replace.enabled = _rename.enabled = _usageDetails.enabled = _remove.enabled = enabled;
    NSDictionary *dedup = asset ? _assetDedup[asset[@"id"]] : nil;
    NSUInteger duplicateCount = [dedup[@"duplicateCount"] unsignedIntegerValue];
    _deduplicate.enabled = enabled && duplicateCount > 0 && _projectRevision.length > 0;
    _deduplicate.title = duplicateCount ? [NSString stringWithFormat:@"통합 · %lu", (unsigned long)duplicateCount] : @"중복 통합";
    NSString *hash = VRString(dedup[@"sha256"]);
    _deduplicate.toolTip = duplicateCount
        ? [NSString stringWithFormat:@"SHA-256 %@ · 같은 콘텐츠 %lu개를 선택한 에셋 ID로 통합", hash, (unsigned long)duplicateCount]
        : @"이 에셋과 콘텐츠가 같은 프로젝트 에셋이 없습니다.";
    _audioPlay.hidden = !audio;
    _audioStop.hidden = !audio;
    _usageDetails.hidden = audio;
    _deduplicate.hidden = audio;
    _audioPlay.enabled = enabled;
    _audioStop.enabled = audio && _audioSound != nil && [_audioAssetID isEqualToString:assetID];
    NSUInteger replacementCount = 0;
    NSString *assetKind = VRProjectAssetKind(asset);
    for (NSDictionary *candidate in _assets)
        if (![candidate[@"id"] isEqual:asset[@"id"]] && [VRProjectAssetKind(candidate) isEqual:assetKind])
            replacementCount++;
    _replaceAndDelete.enabled = enabled && replacementCount > 0 && _projectRevision.length > 0;
    _replaceAndDelete.title = replacementCount
        ? [NSString stringWithFormat:@"참조 대체 후 삭제 · %lu", (unsigned long)replacementCount]
        : @"참조 대체 후 삭제…";
    _replaceAndDelete.toolTip = replacementCount
        ? @"같은 종류의 에셋을 골라 레벨·프리팹·재질의 모든 참조를 바꾼 뒤 원본을 삭제합니다. 한 번 실행 취소할 수 있습니다."
        : @"같은 종류의 대체 에셋을 먼저 프로젝트에 추가하세요.";
    _replace.title = image ? @"이미지 다시 연결…" : audio ? @"오디오 다시 연결…" : @"모델 다시 연결…";
    _replace.toolTip = image ? @"새 PNG를 프로젝트에 복사하고 같은 에셋 ID를 유지합니다. 원본 파일 경로는 저장하지 않습니다."
                     : audio ? @"새 PCM WAV를 프로젝트에 복사하고 같은 에셋 ID를 유지합니다. 원본 파일 경로는 저장하지 않습니다."
                             : @"새 OBJ, glTF 또는 GLB를 프로젝트에 복사하고 기존 사용처를 유지합니다. 원본 파일 경로는 저장하지 않습니다.";
    _sourceEdit.enabled = enabled && [_sourceIDs containsObject:asset[@"id"]];
    _folder.enabled = enabled && _projectRevision.length > 0;
    _folder.hidden = !_editing;
    _tags.enabled = enabled && _projectRevision.length > 0;
    _tags.hidden = !_editing;
    NSString *folder = VRString(asset[@"bundleFolder"]);
    _folder.toolTip = folder.length
        ? [NSString stringWithFormat:@"현재 폴더: %@. 프로젝트 저장 폴더 안에서 이동하며 에셋 ID와 참조는 유지합니다.", folder]
        : @"프로젝트 저장 폴더의 assets/ 아래 기본 위치에 있습니다. OBJ 원본이 있으면 함께 이동합니다.";
    if (self.selectionChanged)
        self.selectionChanged(enabled && [VRProjectAssetKind(asset) isEqual:@"mesh"]);
    if (audio && ![_audioInfoWAV isEqualToString:wav]) {
        _audioInfoWAV = [wav copy];
        _audioInfo = VRProjectWAVInfo(wav);
    }
    NSDictionary *audioInfo = audio ? _audioInfo : nil;
    if (audioInfo) {
        NSString *channels = [audioInfo[@"channels"] integerValue] == 1 ? @"모노" : @"스테레오";
        _meshInfo.stringValue = [NSString stringWithFormat:@"PCM WAV · %lu Hz · %@ · %lu bit · %.2f초",
            (unsigned long)[audioInfo[@"sampleRate"] unsignedIntegerValue], channels,
            (unsigned long)[audioInfo[@"bits"] unsignedIntegerValue], [audioInfo[@"durationMS"] doubleValue] / 1000.0];
    } else {
        _meshInfo.stringValue = image ? @"PNG 이미지" : mesh ? [NSString stringWithFormat:@"삼각형 %lu개 · 거칠기 %.2f · 금속성 %.2f",
            (unsigned long)([mesh[@"indices"] count] / 3),
            [asset[@"roughness"] isKindOfClass:NSNumber.class] ? [asset[@"roughness"] doubleValue] : 0.96,
            [asset[@"metalness"] isKindOfClass:NSNumber.class] ? [asset[@"metalness"] doubleValue] : 0.0] : @"";
    }
    _meshInfo.toolTip = hash.length ? [NSString stringWithFormat:@"콘텐츠 SHA-256: %@", hash] : @"";
    _preview.toolTip = image ? @"프로젝트에서 공유하는 PNG 이미지 미리보기" : audio ? @"프로젝트 안에 보관된 PCM WAV 오디오" : @"정적 메시의 프로젝트 PBR 재질 CPU 미리보기입니다. 기본색·법선·금속/거칠기 맵과 알파 모드를 반영합니다. GPU 뷰포트와 게임 렌더링은 후속 연결 범위입니다.";
    if (audio) {
        _previewPNG = nil;
        _previewMesh = nil;
        _preview.image = [NSImage imageWithSystemSymbolName:@"waveform" accessibilityDescription:@"WAV 오디오"];
        return;
    }
    if (image) {
        NSString *png = asset[@"png"];
        if ([_previewPNG isEqualToString:png] && !_previewMesh)
            return;
        _previewPNG = [png copy];
        _previewMesh = nil;
    } else {
        if (!mesh) {
            _previewPNG = nil;
            _previewMesh = nil;
            [_renderQueue cancelAllOperations];
            _preview.image = nil;
            return;
        }
        NSString *(^pngForImageID)(id) = ^NSString *(id imageID) {
            if (![imageID isKindOfClass:NSString.class] || ![imageID length]) return @"";
            for (NSDictionary *candidate in self->_assets)
                if ([candidate[@"id"] isEqual:imageID] && [candidate[@"kind"] isEqual:@"image"])
                    return VRString(candidate[@"png"]) ?: @"";
            return @"";
        };
        NSDictionary *material = @{
            @"baseColorPNG" : pngForImageID(asset[@"baseColorImageId"]),
            @"normalPNG" : pngForImageID(asset[@"normalImageId"]),
            @"metalRoughnessPNG" : pngForImageID(asset[@"metalRoughnessImageId"]),
            @"uvOrigin" : VRString(asset[@"uvOrigin"]) ?: @"",
            @"roughness" : [asset[@"roughness"] isKindOfClass:NSNumber.class] ? asset[@"roughness"] : @0.96,
            @"metalness" : [asset[@"metalness"] isKindOfClass:NSNumber.class] ? asset[@"metalness"] : @0,
            @"alphaMode" : VRString(asset[@"alphaMode"]) ?: @"OPAQUE",
            @"alphaCutoff" : [asset[@"alphaCutoff"] isKindOfClass:NSNumber.class] ? asset[@"alphaCutoff"] : @0.5
        };
        NSDictionary *previewSnapshot = @{
            @"model" : mesh,
            @"material" : material
        };
        if (!_previewPNG && [_previewMesh isEqual:previewSnapshot])
            return;
        _previewPNG = nil;
        _previewMesh = previewSnapshot;
    }
    [_renderQueue cancelAllOperations];
    _preview.image = nil;
    if (image) {
        NSString *png = _previewPNG;
        __weak VRProjectAssets *weakSelf = self;
        [_renderQueue addOperationWithBlock:^{
            NSData *data = [[NSData alloc] initWithBase64EncodedString:png options:0];
            NSImage *image = data ? [[NSImage alloc] initWithData:data] : nil;
            [[NSOperationQueue mainQueue] addOperationWithBlock:^{
                VRProjectAssets *library = weakSelf;
                if (!library || ![library->_previewPNG isEqualToString:png] || !image)
                    return;
                library->_preview.image = image;
            }];
        }];
        return;
    }
    if (!mesh)
        return;
    __weak VRProjectAssets *weakSelf = self;
    NSDictionary *previewSnapshot = _previewMesh;
    NSBlockOperation *operation = [NSBlockOperation new];
    __weak NSBlockOperation *weakOperation = operation;
    [operation addExecutionBlock:^{
        NSBlockOperation *currentOperation = weakOperation;
        NSBitmapImageRep *bitmap = VRModelThumbnail(
            previewSnapshot[@"model"], previewSnapshot[@"material"],
            ^BOOL { return !currentOperation || currentOperation.cancelled; });
        [[NSOperationQueue mainQueue] addOperationWithBlock:^{
            VRProjectAssets *library = weakSelf;
            if (!library || ![library->_previewMesh isEqual:previewSnapshot] || !bitmap)
                return;
            NSImage *image = [[NSImage alloc] initWithSize:NSMakeSize(bitmap.pixelsWide, bitmap.pixelsHigh)];
            [image addRepresentation:bitmap];
            library->_preview.image = image;
        }];
    }];
    [_renderQueue addOperation:operation];
}
- (void)showUsageDetails:(id)sender {
    NSDictionary *asset = self.selectedAsset;
    if (!_editing || !asset || !self.performCommand)
        return;
    self.performCommand(@{ @"type" : @"assetUsageGet", @"assetId" : asset[@"id"] });
}
- (void)playAudioPreview:(id)sender {
    NSDictionary *asset = self.selectedAsset;
    NSString *wav = VRString(asset[@"audioWav"]), *assetID = VRString(asset[@"id"]);
    if (!_editing || ![asset[@"kind"] isEqual:@"audio"] || !wav.length) return;
    [self stopAudioPreview:nil];
    NSData *data = [[NSData alloc] initWithBase64EncodedString:wav options:0];
    NSSound *sound = data ? [[NSSound alloc] initWithData:data] : nil;
    if (!sound) {
        if (self.message) self.message(@"PCM WAV 미리듣기를 열지 못했습니다.");
        return;
    }
    sound.delegate = self;
    if (![sound play]) {
        sound.delegate = nil;
        if (self.message) self.message(@"PCM WAV 미리듣기를 시작하지 못했습니다.");
        return;
    }
    _audioSound = sound;
    _audioAssetID = [assetID copy];
    _audioWAV = [wav copy];
    _audioStop.enabled = YES;
}
- (void)stopAudioPreview:(id)sender {
    if (_audioSound) {
        _audioSound.delegate = nil;
        [_audioSound stop];
    }
    _audioSound = nil;
    _audioAssetID = nil;
    _audioWAV = nil;
    _audioStop.enabled = NO;
}
- (void)stopAudioPreview {
    [self stopAudioPreview:nil];
}
- (void)sound:(NSSound *)sound didFinishPlaying:(BOOL)finished {
    if (_audioSound != sound) return;
    _audioSound.delegate = nil;
    _audioSound = nil;
    _audioAssetID = nil;
    _audioWAV = nil;
    _audioStop.enabled = NO;
}
- (void)deduplicateSelected:(id)sender {
    NSDictionary *asset = self.selectedAsset;
    NSDictionary *dedup = asset ? _assetDedup[asset[@"id"]] : nil;
    NSUInteger duplicateCount = [dedup[@"duplicateCount"] unsignedIntegerValue];
    if (!_editing || !asset || duplicateCount == 0 || !_projectRevision.length || !self.performCommand)
        return;
    NSString *revision = [_projectRevision copy];
    NSAlert *sheet = [NSAlert new];
    sheet.messageText = [NSString stringWithFormat:@"같은 내용의 에셋 %lu개를 통합할까요?", (unsigned long)duplicateCount];
    sheet.informativeText = @"선택한 에셋 ID를 유지하고 모든 레벨·프리팹·재질 참조를 함께 바꿉니다. OBJ 원본도 보존하며 한 번 실행 취소할 수 있습니다.";
    [sheet addButtonWithTitle:@"취소"];
    [sheet addButtonWithTitle:@"통합"];
    [sheet beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse result) {
        if (result == NSAlertSecondButtonReturn && self.performCommand)
            self.performCommand(@{@"type" : @"assetDeduplicate", @"assetId" : asset[@"id"],
                                  @"baseProjectRevision" : revision});
    }];
}
- (void)replaceReferencesAndDeleteSelected:(id)sender {
    NSDictionary *asset = self.selectedAsset;
    if (!_editing || !asset || !_projectRevision.length || !self.performCommand)
        return;
    NSString *assetID = [VRString(asset[@"id"]) copy];
    NSString *assetName = [VRString(asset[@"name"]) copy];
    NSString *kind = [VRProjectAssetKind(asset) copy];
    NSString *revision = [_projectRevision copy];
    NSPopUpButton *choices = [[NSPopUpButton alloc] initWithFrame:NSMakeRect(0, 0, 300, 26) pullsDown:NO];
    for (NSDictionary *candidate in _assets) {
        if ([candidate[@"id"] isEqual:assetID] || ![VRProjectAssetKind(candidate) isEqual:kind])
            continue;
        [choices addItemWithTitle:VRString(candidate[@"name"])];
        choices.lastItem.representedObject = [candidate[@"id"] copy];
    }
    if (choices.numberOfItems == 0)
        return;
    NSAlert *sheet = [NSAlert new];
    sheet.messageText = [NSString stringWithFormat:@"‘%@’의 모든 사용처를 바꾸고 원본을 삭제할까요?", assetName];
    sheet.informativeText = @"같은 종류의 대체 에셋을 고르면 레벨·프리팹·메시 기본색 참조를 함께 바꿉니다. 프로젝트 검증 뒤 한 번의 변경으로 저장하며 실행 취소할 수 있습니다.";
    sheet.accessoryView = choices;
    [sheet addButtonWithTitle:@"취소"];
    [sheet addButtonWithTitle:@"대체 후 삭제"];
    [sheet beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse result) {
        NSString *replacementID = [choices.selectedItem.representedObject copy];
        if (result == NSAlertSecondButtonReturn && replacementID.length && self.performCommand)
            self.performCommand(@{@"type" : @"assetReplaceAndDelete", @"assetId" : assetID,
                                  @"replacementAssetId" : replacementID, @"baseProjectRevision" : revision});
    }];
}
- (void)moveSelectedToBundleFolder:(id)sender {
    NSDictionary *asset = self.selectedAsset;
    if (!_editing || !asset || !_projectRevision.length || !self.performCommand)
        return;
    NSTextField *folder = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 330, 24)];
    folder.stringValue = VRString(asset[@"bundleFolder"]);
    folder.placeholderString = @"예: props/wood (비우면 기본 위치)";
    [folder setAccessibilityLabel:@"프로젝트 에셋 저장 폴더"];
    NSAlert *sheet = [NSAlert new];
    sheet.messageText = @"프로젝트 안에서 에셋 파일 이동";
    sheet.informativeText = @"폴더 이름은 프로젝트 저장 위치 기준입니다. 에셋 파일과 보관 중인 OBJ 원본이 함께 이동하며 ID와 레벨·프리팹 참조는 유지됩니다. 폴더를 비우면 기본 위치로 돌립니다.";
    sheet.accessoryView = folder;
    [sheet addButtonWithTitle:@"취소"];
    [sheet addButtonWithTitle:@"이동"];
    NSString *assetID = [VRString(asset[@"id"]) copy];
    NSString *revision = [_projectRevision copy];
    [sheet beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse result) {
        if (result == NSAlertSecondButtonReturn && self.performCommand)
            self.performCommand(@{ @"type" : @"assetStorageFolderSet", @"assetId" : assetID,
                                  @"bundleFolder" : folder.stringValue ?: @"",
                                  @"baseProjectRevision" : revision });
    }];
}
- (void)editMetadataSelected:(id)sender {
    NSDictionary *asset = self.selectedAsset;
    if (!_editing || !asset || !_projectRevision.length || !self.performCommand)
        return;
    NSArray *tags = [asset[@"tags"] isKindOfClass:NSArray.class] ? asset[@"tags"] : @[];
    NSStackView *entries = [NSStackView new];
    entries.orientation = NSUserInterfaceLayoutOrientationVertical;
    entries.alignment = NSLayoutAttributeLeading;
    entries.distribution = NSStackViewDistributionFill;
    entries.spacing = 5;
    entries.frame = NSMakeRect(0, 0, 360, 140);
    NSArray<NSString *> *keys = @[@"tags", @"license", @"sourceUrl", @"creator", @"creationTool"];
    NSArray<NSString *> *placeholders = @[@"태그 · 쉼표 구분", @"라이선스 · SPDX ID 또는 직접 입력", @"출처 URL · HTTP 또는 HTTPS", @"제작자", @"제작 도구"];
    NSMutableArray<NSTextField *> *fields = [NSMutableArray arrayWithCapacity:keys.count];
    for (NSUInteger index = 0; index < keys.count; index++) {
        NSTextField *entry = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 360, 24)];
        entry.placeholderString = placeholders[index];
        entry.stringValue = index == 0 ? [tags componentsJoinedByString:@", "] : VRString(asset[keys[index]]);
        [entry setAccessibilityLabel:placeholders[index]];
        [entries addArrangedSubview:entry];
        [fields addObject:entry];
    }
    NSAlert *sheet = [NSAlert new];
    sheet.messageText = @"프로젝트 에셋 메타데이터 편집";
    sheet.informativeText = @"태그는 최대 16개·각 32자입니다. 출처 URL은 HTTP/HTTPS만 허용합니다. 라이선스 표기는 사용 권한을 자동으로 판정하지 않습니다.";
    sheet.accessoryView = entries;
    [sheet addButtonWithTitle:@"취소"];
    [sheet addButtonWithTitle:@"저장"];
    NSString *assetID = [VRString(asset[@"id"]) copy];
    NSString *revision = [_projectRevision copy];
    [sheet beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse result) {
        if (result != NSAlertSecondButtonReturn || !self.performCommand) return;
        NSMutableArray *next = [NSMutableArray array];
        for (NSString *part in [fields[0].stringValue componentsSeparatedByCharactersInSet:[NSCharacterSet characterSetWithCharactersInString:@",\r\n"]]) {
            NSString *tag = [part stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
            if (tag.length) [next addObject:tag];
        }
        self.performCommand(@{@"type" : @"assetMetadataSet", @"assetId" : assetID,
                              @"tags" : next, @"license" : fields[1].stringValue ?: @"",
                              @"sourceUrl" : fields[2].stringValue ?: @"", @"creator" : fields[3].stringValue ?: @"",
                              @"creationTool" : fields[4].stringValue ?: @"", @"baseProjectRevision" : revision});
    }];
}
- (void)chooseBaseColor:(id)sender {
    NSDictionary *asset = self.selectedAsset;
    if (!_editing || !asset || ![VRProjectAssetKind(asset) isEqual:@"mesh"] || !self.performCommand) return;
    NSString *imageID = _baseColor.selectedItem.representedObject;
    if ([VRString(asset[@"baseColorImageId"]) isEqual:(imageID ?: @"")]) return;
    self.performCommand(@{@"type" : @"assetBaseColorSet", @"assetId" : asset[@"id"],
                          @"baseColorImageId" : imageID ?: @""});
}
- (void)placeSelected:(id)sender {
    NSDictionary *asset = self.selectedAsset;
    if (_editing && asset && [VRProjectAssetKind(asset) isEqual:@"mesh"] && self.performCommand)
        self.performCommand(@{@"type" : @"assetPlace", @"assetId" : asset[@"id"]});
}
- (void)replaceSelected:(id)sender {
    NSDictionary *asset = self.selectedAsset;
    if (!_editing || !asset)
        return;
    NSOpenPanel *panel = [NSOpenPanel openPanel];
    BOOL image = [asset[@"kind"] isEqual:@"image"];
    BOOL audio = [asset[@"kind"] isEqual:@"audio"];
    panel.allowedFileTypes = image ? @[ @"png" ] : audio ? @[ @"wav" ] : @[ @"obj", @"gltf", @"glb" ];
    panel.prompt = image ? @"이미지 다시 연결" : audio ? @"오디오 다시 연결" : @"모델 다시 연결";
    panel.message =
        [NSString stringWithFormat:@"‘%@’의 새 %@ 파일을 선택하세요. 파일 내용은 프로젝트에 복사하고 에셋 ID와 모든 사용처를 유지합니다. 원본 파일 경로는 저장하지 않습니다.",
                                   VRString(asset[@"name"]), image ? @"PNG 이미지" : audio ? @"PCM WAV 오디오" : @"OBJ, glTF 또는 GLB 모델"];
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
- (void)editSourceSelected:(id)sender {
    NSDictionary *asset = self.selectedAsset;
    if (!_editing || !asset || ![_sourceIDs containsObject:asset[@"id"]] || !self.performCommand)
        return;
    self.performCommand(@{ @"type" : @"assetSourceGet", @"assetId" : asset[@"id"] });
}
- (void)receiveSourceEditorPacket:(NSDictionary *)packet {
    NSString *assetID = packet[@"assetId"], *name = packet[@"name"], *revision = packet[@"baseProjectRevision"];
    NSString *source = packet[@"sourceText"];
    if (_sourceWindow || ![assetID isKindOfClass:NSString.class] || ![name isKindOfClass:NSString.class] ||
        ![revision isKindOfClass:NSString.class] || !revision.length || ![source isKindOfClass:NSString.class])
        return;
    _sourceAssetID = [assetID copy];
    _sourceRevision = [revision copy];
    _sourceSaving = NO;
    _sourceWindow = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 840, 640)
                                                styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable
                                                  backing:NSBackingStoreBuffered defer:NO];
    _sourceWindow.title = [NSString stringWithFormat:@"%@ · OBJ 원본", name];
    _sourceWindow.delegate = self;
    NSView *content = _sourceWindow.contentView;
    _sourceHint = VRLabel(@"OBJ를 편집한 뒤 검증 후 적용하세요. 성공하면 메시와 모든 레벨 사용처를 한 번에 갱신하며 undo 한 항목으로 저장합니다.", 12, NSFontWeightRegular);
    _sourceHint.frame = NSMakeRect(18, 602, 804, 24);
    _sourceHint.lineBreakMode = NSLineBreakByTruncatingTail;
    [content addSubview:_sourceHint];
    NSScrollView *scroll = [[NSScrollView alloc] initWithFrame:NSMakeRect(18, 64, 804, 528)];
    scroll.hasVerticalScroller = YES;
    scroll.hasHorizontalScroller = YES;
    scroll.borderType = NSBezelBorder;
    _sourceTextView = [[NSTextView alloc] initWithFrame:NSMakeRect(0, 0, 804, 528)];
    _sourceTextView.minSize = NSMakeSize(0, 0);
    _sourceTextView.maxSize = NSMakeSize(CGFLOAT_MAX, CGFLOAT_MAX);
    _sourceTextView.verticallyResizable = YES;
    _sourceTextView.horizontallyResizable = YES;
    _sourceTextView.textContainer.containerSize = NSMakeSize(CGFLOAT_MAX, CGFLOAT_MAX);
    _sourceTextView.textContainer.widthTracksTextView = NO;
    _sourceTextView.font = [NSFont monospacedSystemFontOfSize:12 weight:NSFontWeightRegular];
    _sourceTextView.string = source;
    [_sourceTextView setAccessibilityLabel:@"Wavefront OBJ 원본"];
    scroll.documentView = _sourceTextView;
    [content addSubview:scroll];
    _sourceCancel = [NSButton buttonWithTitle:@"취소" target:self action:@selector(cancelSource:)];
    _sourceCancel.bezelStyle = NSBezelStyleRounded;
    _sourceCancel.frame = NSMakeRect(640, 18, 82, 30);
    _sourceApply = [NSButton buttonWithTitle:@"검증 후 적용" target:self action:@selector(saveSource:)];
    _sourceApply.bezelStyle = NSBezelStyleRounded;
    _sourceApply.keyEquivalent = @"\r";
    _sourceApply.frame = NSMakeRect(730, 18, 92, 30);
    [content addSubview:_sourceCancel];
    [content addSubview:_sourceApply];
    [self.window beginSheet:_sourceWindow completionHandler:^(NSModalResponse response) {
        self->_sourceWindow.delegate = nil;
        self->_sourceWindow = nil;
        self->_sourceTextView = nil;
        self->_sourceHint = nil;
        self->_sourceApply = nil;
        self->_sourceCancel = nil;
        self->_sourceAssetID = nil;
        self->_sourceRevision = nil;
        self->_sourceSaving = NO;
    }];
    [_sourceWindow makeFirstResponder:_sourceTextView];
}
- (void)saveSource:(id)sender {
    if (_sourceSaving || !_sourceWindow || !_sourceTextView || !self.performCommand)
        return;
    NSString *source = _sourceTextView.string ?: @"";
    NSData *bytes = [source dataUsingEncoding:NSUTF8StringEncoding];
    NSCharacterSet *nul = [NSCharacterSet characterSetWithRange:NSMakeRange(0, 1)];
    if (!bytes.length || bytes.length > (2u << 20) || [source rangeOfCharacterFromSet:nul].location != NSNotFound) {
        _sourceHint.stringValue = @"OBJ 원본은 NUL이 없는 UTF-8 텍스트 1~2 MiB여야 합니다. 초안은 유지됩니다.";
        [self.window makeFirstResponder:_sourceTextView];
        return;
    }
    _sourceSaving = YES;
    _sourceTextView.editable = NO;
    _sourceApply.enabled = NO;
    _sourceCancel.enabled = NO;
    _sourceHint.stringValue = @"OBJ를 검증하고 프로젝트에 저장하는 중입니다…";
    self.performCommand(@{ @"type" : @"assetSourceEdit", @"assetId" : _sourceAssetID,
                           @"baseProjectRevision" : _sourceRevision, @"sourceText" : source });
}
- (void)cancelSource:(id)sender {
    if (_sourceSaving || !_sourceWindow)
        return;
    [_sourceWindow.sheetParent endSheet:_sourceWindow returnCode:NSModalResponseCancel];
    [_sourceWindow orderOut:nil];
}
- (BOOL)windowShouldClose:(NSWindow *)sender {
    if (sender != _sourceWindow)
        return YES;
    [self cancelSource:nil];
    return NO;
}
- (void)receiveSourceSavedPacket:(NSDictionary *)packet {
    if (!_sourceSaving || ![packet[@"assetId"] isEqual:_sourceAssetID])
        return;
    [_sourceWindow.sheetParent endSheet:_sourceWindow returnCode:NSModalResponseOK];
    [_sourceWindow orderOut:nil];
}
- (void)receiveSourceNotice:(NSDictionary *)packet {
    if (!_sourceWindow)
        return;
    if ([packet[@"pending"] boolValue]) {
        _sourceHint.stringValue = VRString(packet[@"message"]);
        return;
    }
    if (!_sourceSaving)
        return;
    _sourceSaving = NO;
    _sourceHint.stringValue = VRString(packet[@"message"]);
    _sourceTextView.editable = YES;
    _sourceApply.enabled = YES;
    _sourceCancel.enabled = YES;
    [_sourceWindow makeKeyAndOrderFront:nil];
    [_sourceWindow makeFirstResponder:_sourceTextView];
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
