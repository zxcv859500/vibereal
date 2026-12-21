#import "StudioInternal.h"
#import "ConnectionFailure.h"

static NSArray *choices(NSString *key) {
    return @{
        @"theme" : @[ @"grove", @"dusk", @"frost" ],
        @"mode" : @[ @"collect", @"race", @"survive", @"custom" ],
        @"kind" : @[ @"none", @"static", @"dynamic" ],
        @"shape" : @[ @"box", @"sphere", @"capsule" ]
    }[key];
}
static NSString *choiceTitle(NSString *key) {
    return @{
        @"grove" : @"솔바람 숲",
        @"dusk" : @"노을 고개",
        @"frost" : @"서리 등대",
        @"collect" : @"수집",
        @"race" : @"레이스",
        @"survive" : @"생존",
        @"custom" : @"사용자 행동",
        @"none" : @"끔",
        @"dynamic" : @"동적",
        @"static" : @"고정",
        @"box" : @"상자",
        @"capsule" : @"캡슐",
        @"sphere" : @"구"
    }[key]
               ?: key;
}
static BOOL VRIsDefaultOpenAIEndpoint(NSString *endpoint) {
    NSString *value = endpoint.lowercaseString;
    return [value isEqualToString:@"https://api.openai.com/v1"] ||
           [value isEqualToString:@"https://api.openai.com:443/v1"];
}
static BOOL VRIsDefaultMistralEndpoint(NSString *endpoint) {
    NSString *value = endpoint.lowercaseString;
    return [value isEqualToString:@"https://api.mistral.ai/v1"] ||
           [value isEqualToString:@"https://api.mistral.ai:443/v1"];
}
static BOOL VRIsDefaultKeyEndpoint(NSString *provider, NSString *endpoint) {
    if ([provider isEqualToString:@"openai"]) return VRIsDefaultOpenAIEndpoint(endpoint);
    if ([provider isEqualToString:@"mistral"]) return VRIsDefaultMistralEndpoint(endpoint);
    return YES;
}
@implementation Studio
- (BOOL)queueAssociatedProject:(NSString *)path {
    if (![path.pathExtension.lowercaseString isEqualToString:@"vibereal"] || path.length == 0)
        return NO;
    NSString *standardized = path.stringByStandardizingPath;
    if (_editorHostReady) {
        [_host send:@{@"type" : @"open", @"path" : standardized}];
        return YES;
    }
    if (!_pendingAssociatedProjects)
        _pendingAssociatedProjects = [NSMutableArray array];
    if (_pendingAssociatedProjects.count >= 8)
        return NO;
    [_pendingAssociatedProjects addObject:standardized];
    return YES;
}
- (void)flushAssociatedProjectsAfterReady {
    if (_editorHostReady || ![_scene isKindOfClass:NSDictionary.class])
        return;
    _editorHostReady = YES;
    NSArray<NSString *> *pending = [_pendingAssociatedProjects copy];
    [_pendingAssociatedProjects removeAllObjects];
    for (NSString *path in pending)
        [_host send:@{@"type" : @"open", @"path" : path}];
}
- (void)application:(NSApplication *)application openFiles:(NSArray<NSString *> *)filenames {
    (void)application;
    if (filenames.count != 1 || ![self queueAssociatedProject:filenames.firstObject]) {
        [NSApp replyToOpenOrPrint:NSApplicationDelegateReplyFailure];
        return;
    }
    [NSApp replyToOpenOrPrint:NSApplicationDelegateReplySuccess];
}
- (BOOL)application:(NSApplication *)application openFile:(NSString *)filename {
    (void)application;
    return [self queueAssociatedProject:filename];
}
- (instancetype)initWithBackend:(NSString *)backend smoke:(BOOL)smoke {
    if ((self = [super init])) {
        _backend = backend;
        _desiredBackend = backend;
        _smoke = smoke;
        _host = [HostBridge new];
        _selection = @"";
    }
    return self;
}
- (NSButton *)button:(NSString *)title action:(SEL)action {
    NSButton *button = [NSButton buttonWithTitle:title target:self action:action];
    button.bezelStyle = NSBezelStyleRounded;
    return button;
}
- (void)send:(NSString *)type {
    if (![self allowGameAction:type]) return;
    if (([type isEqual:@"play"] || [type isEqual:@"playGame"]) && _viewport.needsBackendRecovery) {
        [self status:@"그래픽 장치를 복구하고 있습니다. 복구 후 플레이하세요."]; return;
    }
    [_host send:@{@"type" : type}];
}
- (BOOL)allowGameAction:(NSString *)type {
    NSString *issue = VRGameUIActionIssue(_gameUIAvailability, type);
    if (!issue) return YES;
    [self status:issue];
    return NO;
}
- (void)status:(NSString *)text {
    _status.stringValue = text ?: @"";
    _status.toolTip = text;
    _prefStatus.stringValue = text ?: @"";
    [_status setAccessibilityLabel:text];
}
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    [self menus];
    [self installWorkspace];
    [[NSNotificationCenter defaultCenter] addObserver:self
                                             selector:@selector(fieldEditingBegan:)
                                                 name:NSControlTextDidBeginEditingNotification
                                               object:nil];
    __weak Studio *weak = self;
    HostBridge *host = _host;
    _viewport.inputChanged = ^(NSArray *keys, NSInteger jumps, NSInteger interacts, BOOL paused) {
      [host send:@{@"type" : @"input", @"keys" : keys, @"jump" : @(jumps), @"interact" : @(interacts), @"paused" : @(paused)}];
    };
    _viewport.runtimeUISend=^(NSDictionary *packet){Studio *studio=weak;if(studio&&!studio->_connectionFailed&&!studio->_terminating)[host send:packet];};
    _viewport.runtimeUIPresented=^(NSDictionary *frame){Studio *studio=weak;if(!studio||!studio->_playing)return;
        [studio acknowledgeSavegameFrameIfNeeded:frame];
        studio->_score.hidden=YES;[studio status:[frame[@"ui"][@"failure"] isKindOfClass:NSString.class]?frame[@"ui"][@"failure"]:@""];
    };
    _viewport.pick = ^(NSString *key) {
      [weak pickActor:key];
    };
    _viewport.replay = ^{
      Studio *studio=weak;if(!studio)return;[studio->_viewport resetInputCounters];[studio send:@"play"];
    };
    _viewport.stop = ^{
      [weak send:@"stop"];
    };
    _viewport.runtimeFailed = ^(NSDictionary *token, NSString *message) {
        Studio *studio = weak;
        if (!studio || studio->_connectionFailed || studio->_terminating) return;
        [studio->_host runtimePreparedFor:token ok:NO message:message];
        if (studio->_recoveryHostReady) [studio->_graphicsRecovery didFail:message];
    };
    _graphicsRecovery = [[VRGraphicsRecovery alloc] initAutomatic:YES
        recover:^BOOL(NSString **error) {
            Studio *studio = weak;
            return studio && [studio->_viewport recoverBackend:error];
        }
        ready:^{
            Studio *studio = weak;
            if (!studio) return;
            studio->_gpuError = nil;
            studio->_engineLabel.stringValue = studio->_viewport.backend.uppercaseString;
            [studio->_gameUIDesigner setBackend:studio->_viewport.backend];
            [studio status:@"그래픽 장치를 복구했습니다. 편집 장면을 불러옵니다."];
            [studio send:@"ready"];
        }
        restart:nil
        stop:^{
            Studio *studio = weak;
            if (studio && studio->_recoveryHostReady) [studio send:@"stop"];
        }
        status:^(NSString *message) {
            Studio *studio = weak;
            if (studio) {
                studio->_gpuError = [message stringByAppendingString:@" 복구를 다시 시도합니다. 계속 실패하면 앱을 다시 실행하세요."];
                [studio status:studio->_gpuError];
            }
        }
        schedule:nil];
    _viewport.graphicsFailed = ^(NSString *message) {
        Studio *studio = weak;
        if (studio && studio->_recoveryHostReady && !studio->_connectionFailed && !studio->_terminating)
            [studio->_graphicsRecovery didFail:message];
    };
    [_window makeKeyAndOrderFront:nil];
    [_window makeFirstResponder:_viewport];
    [NSApp activateIgnoringOtherApps:YES];
    NSString *error = nil;
    if (![_viewport useBackend:_backend error:&error]) {
        _gpuError = error;
        [_viewport useBackend:@"auto" error:nil];
        [self status:error];
    }
    _engineLabel.stringValue = _viewport.backend.uppercaseString ?: @"GPU 연결 실패";
    if (_smoke) {
        [self smoke];
        return;
    }
    if ([NSProcessInfo.processInfo.arguments containsObject:@"--smoke-session"]) {
        _qa = 1;
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 37 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
          if (self->_qaAssetPath)
              [NSFileManager.defaultManager removeItemAtPath:self->_qaAssetPath error:nil];
          fprintf(stderr, "native-session timed out at stage %ld\n", (long)self->_qa);
          exit(2);
        });
    }
    [self renderInspector];
    [_host
        start:^(NSDictionary *packet) {
          [weak receive:packet];
        }
        closed:^{
          Studio *studio=weak;
          if (studio) { [studio->_graphicsRecovery close]; [studio->_viewport closeRuntime]; }
          if(studio && !studio->_connectionFailed && !studio->_terminating)[NSApp terminate:nil];
        }];
    [self send:@"ready"];
    _recoveryHostReady = YES;
    if (!_viewport.backend) [_viewport recordBackendFailure:_gpuError requestedBackend:_backend];
    if (_viewport.needsBackendRecovery) [_graphicsRecovery didFail:_gpuError ?: @"그래픽 장치를 시작하지 못했습니다."];
}
- (void)menus {
    NSMenu *main = [NSMenu new];
    NSApp.mainMenu = main;
    NSArray *defs = @[
        @[
            @"Vibereal Studio", @[ @"설정…", @"preferences:", @"," ],
            @[ @"Vibereal Studio 종료", @"terminate:", @"q" ]
        ],
        @[
            @"프로젝트", @[ @"새 프로젝트…", @"newProject:", @"n" ],
            @[ @"프로젝트 이름 변경…", @"renameProject:", @"" ], @[ @"프로젝트 열기…", @"openProject:", @"o" ], @[ @"프로젝트 저장", @"saveProject:", @"s" ], @[ @"다른 이름으로 저장…", @"saveProjectAs:", @"" ], @[ @"프로젝트 복제…", @"duplicateProject:", @"" ], @[ @"프로젝트 보관 파일 만들기…", @"archiveProject:", @"" ],
            @[ @"프로젝트 폴더 열기…", @"openProjectDirectory:", @"" ], @[ @"프로젝트 폴더로 저장…", @"saveProjectDirectory:", @"" ],
            @[ @"게임 배포 설정…", @"showReleaseSettings:", @"" ],
            @[ @"세이브게임 설정…", @"showSaveSettings:", @"" ],
            @[ @"세이브 슬롯…", @"showSavegameSlots:", @"" ],
            @[ @"프로젝트 복구 지점…", @"showProjectGenerations:", @"" ],
            @[ @"네이티브 게임 내보내기…", @"exportNative:", @"e" ],
            @[ @"웹 게임 HTML 내보내기…", @"exportGame:", @"" ],
            @[ @"프로젝트 에셋 가져오기…", @"importAsset:", @"" ], @[ @"게임 UI…", @"showGameUI:", @"" ],
            @[ @"사용자 컴포넌트 정의…", @"showComponentTypes:", @"" ]
        ],
        @[
            @"편집", @[ @"되돌리기", @"menuUndo:", @"z" ], @[ @"다시 실행", @"menuRedo:", @"Z" ],
            @[ @"잘라내기", @"cut:", @"x" ], @[ @"복사", @"copy:", @"c" ], @[ @"붙여넣기", @"paste:", @"v" ],
            @[ @"전체 선택", @"selectAll:", @"a" ]
        ],
        @[
            @"레벨", @[ @"프리팹 라이브러리…", @"showPrefabs:", @"" ], @[ @"선택 계층을 프리팹으로 저장…", @"capturePrefab:", @"" ], @[ @"레벨 관리…", @"showLevels:", @"" ], @[ @"새 레벨…", @"newLevel:", @"" ],
            @[ @"레벨 행동·변수…", @"editLogic:", @"" ], @[ @"실행 변수·실행 진단…", @"showRuntimeVariables:", @"" ],
            @[ @"일반 엔티티 추가", @"addEntity:", @"" ], @[ @"선택 액터를 일반 엔티티로 변환", @"convertPlayer:", @"" ],
            @[ @"선택 엔티티의 컴포넌트…", @"editComponents:", @"" ],
            @[ @"플레이 / 종료", @"play:", @"p" ], @[ @"시작 레벨에서 플레이", @"playGame:", @"" ], @[ @"카메라 초기화", @"resetCamera:", @"" ],
            @[ @"선택 액터의 OBJ 교체…", @"importModel:", @"" ]
        ],
        @[
            @"창", @[ @"콘텐츠 드로어", @"toggleDrawer:", @" " ], @[ @"바이브 콘솔", @"toggleConsole:", @"" ],
            @[ @"패널 배치 초기화", @"resetWorkspaceLayout:", @"" ]
        ],
        @[ @"도움말", @[ @"사용 설명서", @"help:", @"" ], @[ @"오픈소스 라이선스", @"licenses:", @"" ] ]
    ];
    for (NSArray *section in defs) {
        NSMenuItem *top = [main addItemWithTitle:section[0] action:nil keyEquivalent:@""];
        NSMenu *menu = [[NSMenu alloc] initWithTitle:section[0]];
        top.submenu = menu;
        for (NSUInteger i = 1; i < section.count; i++) {
            NSArray *entry = section[i];
            SEL action = NSSelectorFromString(entry[1]);
            NSMenuItem *item = [menu addItemWithTitle:entry[0] action:action keyEquivalent:entry[2]];
            if (action == @selector(toggleDrawer:))
                item.keyEquivalentModifierMask = NSEventModifierFlagControl;
            if ([self respondsToSelector:action])
                item.target = self;
        }
    }
    NSMenu *projectMenu = [main itemAtIndex:1].submenu;
    _recentProjectsMenu = [[NSMenu alloc] initWithTitle:@"최근 프로젝트"];
    NSMenuItem *recentItem = [[NSMenuItem alloc] initWithTitle:@"최근 프로젝트" action:nil keyEquivalent:@""];
    recentItem.submenu = _recentProjectsMenu;
    NSInteger openIndex = [projectMenu indexOfItemWithTitle:@"프로젝트 열기…"];
    [projectMenu insertItem:recentItem atIndex:openIndex >= 0 ? openIndex + 1 : 0];
    [self refreshRecentProjectsMenu];
}
- (void)refreshRecentProjectsMenu {
    if (!_recentProjectsMenu) return;
    [_recentProjectsMenu removeAllItems];
    if (!_recentProjects.count) {
        NSMenuItem *empty = [_recentProjectsMenu addItemWithTitle:@"최근 항목 없음" action:nil keyEquivalent:@""];
        empty.enabled = NO;
        return;
    }
    for (NSDictionary *project in _recentProjects) {
        NSString *name = VRString(project[@"name"]);
        NSString *path = VRString(project[@"path"]);
        if (!name.length) name = path.lastPathComponent;
        if ([project[@"directory"] boolValue]) name = [name stringByAppendingString:@" (폴더)"];
        NSMenuItem *item = [_recentProjectsMenu addItemWithTitle:name action:@selector(openRecentProject:) keyEquivalent:@""];
        item.target = self;
        item.representedObject = project;
        item.toolTip = path;
    }
}
- (NSTextView *)activeTextEditor {
    NSResponder *responder = NSApp.keyWindow.firstResponder;
    return [responder isKindOfClass:NSTextView.class] ? (NSTextView *)responder : nil;
}
- (void)fieldEditingBegan:(NSNotification *)note {
    NSControl *field = note.object;
    if ([field.window isEqual:_window] && ![field isKindOfClass:NSSecureTextField.class]) {
        NSTextView *editor = (NSTextView *)field.currentEditor;
        if ([editor isKindOfClass:NSTextView.class])
            editor.allowsUndo = YES;
    }
}
- (void)endpointTrustChanged:(id)sender {
    NSTextField *endpoint = _prefControls[@"endpoint"];
    NSTextField *trustedEndpoint = _prefControls[@"trustedEndpoint"];
    trustedEndpoint.stringValue = [(NSButton *)sender state] == NSControlStateValueOn ? endpoint.stringValue : @"";
}
- (void)menuUndo:(id)sender {
    if((_releaseEditor||_saveEditor||_savegameSlotsEditor||_projectGenerationsEditor) && ![self activeTextEditor])return;
    if([_gameUIDesigner handleCanvasUndo:NO])return;
    NSTextView *editor = [self activeTextEditor];
    if (editor) {
        if (editor.undoManager.canUndo)
            [editor.undoManager undo];
    } else
        [self undo:sender];
}
- (void)menuRedo:(id)sender {
    if((_releaseEditor||_saveEditor||_savegameSlotsEditor||_projectGenerationsEditor) && ![self activeTextEditor])return;
    if([_gameUIDesigner handleCanvasUndo:YES])return;
    NSTextView *editor = [self activeTextEditor];
    if (editor) {
        if (editor.undoManager.canRedo)
            [editor.undoManager redo];
    } else
        [self redo:sender];
}
- (BOOL)validateMenuItem:(NSMenuItem *)item {
    if((_releaseEditor||_saveEditor||_savegameSlotsEditor||_projectGenerationsEditor) && (item.action==@selector(menuUndo:) || item.action==@selector(menuRedo:)) && ![self activeTextEditor])return NO;
    if((item.action==@selector(menuUndo:) || item.action==@selector(menuRedo:)) && [_gameUIDesigner hasCanvasFocus])return YES;
    if(_connectionFailed || _terminating)return NO;
    if(item.action==@selector(showReleaseSettings:))return !_playing && (_releaseEditor || !_window.attachedSheet) && _releaseState[@"projectRevision"]!=nil;
    if(item.action==@selector(showSaveSettings:))return !_playing && (_saveEditor || !_window.attachedSheet) && _saveState[@"projectRevision"]!=nil;
    if(item.action==@selector(showSavegameSlots:))return _savegameSlotsEditor || (!_window.attachedSheet && [_savegameSlotsState[@"projectSave"][@"saveEnabled"] boolValue]);
    if(item.action==@selector(showProjectGenerations:)){
        NSArray *candidates=[_projectGenerationsState[@"generations"] isKindOfClass:NSArray.class] ? _projectGenerationsState[@"generations"] : _projectGenerationsState[@"projectGenerations"];
        return !_playing && (_projectGenerationsEditor || (!_window.attachedSheet && (_projectGenerationsState[@"projectRevision"] != nil || candidates.count > 0)));
    }
    if(item.action==@selector(showGameUI:))return !_playing && !_window.attachedSheet && _gameUIState[@"projectRevision"]!=nil;
    if(item.action==@selector(showComponentTypes:))return !_playing && !_window.attachedSheet && _projectRevision.length>0;
    if (item.action == @selector(toggleDrawer:) &&
        [_window.firstResponder conformsToProtocol:@protocol(NSTextInputClient)]) {
        return ![(id<NSTextInputClient>)_window.firstResponder hasMarkedText];
    }
    if (item.action == @selector(menuUndo:)) {
        NSTextView *editor = [self activeTextEditor];
        return editor ? editor.undoManager.canUndo : _undo.enabled;
    }
    if (item.action == @selector(menuRedo:)) {
        NSTextView *editor = [self activeTextEditor];
        return editor ? editor.undoManager.canRedo : _redo.enabled;
    }
    if(item.action==@selector(capturePrefab:))return !_playing && !_window.attachedSheet && _current && _projectRevision.length;
    if(item.action==@selector(showPrefabs:))return !_window.attachedSheet;
    if (item.action == @selector(importModel:))
        return !_playing && _selection.length > 0;
    if (item.action == @selector(editComponents:)) return !_playing && [_current[@"type"] isEqual:@"entity"];
    if (item.action == @selector(editLogic:) || item.action == @selector(addEntity:) || item.action == @selector(convertPlayer:))
        return !_playing && !_window.attachedSheet && _componentCatalog != nil;
    if (item.action == @selector(newProject:) || item.action == @selector(openProject:) || item.action == @selector(openProjectDirectory:) || item.action == @selector(importAsset:) ||
        item.action == @selector(renameProject:) || item.action == @selector(newLevel:) || item.action == @selector(playGame:))
        return !_playing;
    return YES;
}
- (void)showDock:(NSInteger)mode {
    _dock = mode;
    _workspaceDockDivider.hidden = mode == 0;
    _console.hidden = mode != 1;
    _drawer.hidden = mode != 2;
    _consoleTab.selected = mode == 1;
    _drawerTab.selected = mode == 2;
    BOOL levels = mode == 2 && _assetSource.selectedSegment == 2;
    CGFloat drawerMinimum = _assetSource.selectedSegment != 0 ? 184 : 136;
    CGFloat drawerHeight = levels ? (_workspaceLevelsDockHeight ?: 184) : (_workspaceDrawerDockHeight ?: 136);
    _drawerHeight.constant = MAX(drawerMinimum, drawerHeight);
    _dockHeight.constant = mode == 2 ? _drawerHeight.constant : mode == 1 ? MAX(80, _workspaceConsoleDockHeight ?: 110) : 0;
    [self refreshAssetDrawer];
}
- (void)toggleDrawer:(id)sender {
    [self showDock:_dock == 2 ? 0 : 2];
}
- (void)toggleConsole:(id)sender {
    [self showDock:_dock == 1 ? 0 : 1];
    if (_dock == 1 && !_playing)
        [_window makeFirstResponder:_prompt];
}
- (void)chooseAsset:(VRActionButton *)sender {
    _chosenKind = [sender.identifier substringFromIndex:@"asset-".length];
    for (VRActionButton *tile in _assetTiles)
        tile.selected = tile == sender;
}
- (void)refreshAssetDrawer {
    BOOL project = _assetSource.selectedSegment == 1;
    if (!project || _dock != 2 || _playing)
        [_projectAssets stopAudioPreview];
    _projectAssets.hidden = !project;
    BOOL levels = _assetSource.selectedSegment == 2;
    BOOL prefabs = _assetSource.selectedSegment == 3;
    _prefabList.hidden=!prefabs;
    _builtinAssets.hidden = project || levels || prefabs;
    _levelList.hidden = !levels;
    _newLevel.hidden = _playGame.hidden = !levels;
    _newLevel.enabled = _playGame.enabled = !_playing && _levels.count > 0;
    _importAsset.hidden = levels || prefabs;_place.hidden = levels;
    if (levels && _dock == 2)
        [_levelList display:_levels active:_activeLevel start:_startLevel editing:!_playing];
    _importAsset.enabled = _scene && !_playing;
    _place.title = (project || prefabs) ? @"레벨에 배치" : @"액터 추가";
    [_place setAccessibilityLabel:_place.title];
    _place.toolTip = prefabs ? @"선택한 프리팹을 입력에 연결해 배치" : project ? @"선택한 에셋을 레벨에 배치" : @"선택한 기본 액터를 레벨에 추가";
    if(prefabs && _dock==2)[_prefabList displayPrefabs:_prefabs usage:_prefabUsage spawnUsage:_prefabSpawnUsage editing:!_playing];
    else if (project && _dock == 2)
        [_projectAssets displayAssets:_scene[@"assets"]
                                usage:_assetUsage
                            sourceIDs:_assetSourceIDs
                            dedupInfo:_assetDedup
                      projectRevision:_projectRevision
                              editing:!_playing];
    else
        _place.enabled = _scene && !_playing;
}
- (void)changeAssetSource:(id)sender {
    [self showDock:2];
}
- (void)sendAssetCommand:(NSDictionary *)command {
    if (_playing || !_scene) return;
    if ([command[@"type"] isEqual:@"assetPlace"]) _placingAssetID = command[@"assetId"];
    if ([command[@"type"] isEqual:@"assetSourceGet"]) {
        NSMutableDictionary *request = [command mutableCopy];
        request[@"baseProjectRevision"] = _projectRevision ?: @"";
        [_host send:request];
    } else {
        [_host send:command];
    }
}
- (void)placeAsset:(id)sender {
    if(_assetSource.selectedSegment==3){[_prefabList placeSelected:sender];return;}
    if (_assetSource.selectedSegment == 1) {
        [_projectAssets placeSelected:sender];
        return;
    }
    if (!_playing && _chosenKind) {
        _selectAddedGate = [_chosenKind isEqual:@"gate"];
        [_host send:@{@"type" : @"add", @"kind" : _chosenKind}];
    }
}
- (void)suggest:(NSButton *)sender {
    if (!_playing) {
        NSString *example = sender.toolTip ?: @"";
        [_window makeFirstResponder:_prompt];
        _prompt.stringValue = example;
        NSText *editor = _prompt.currentEditor;
        if (editor) {
            editor.string = example;
            editor.selectedRange = NSMakeRange(example.length, 0);
        }
    }
}
- (void)changeView:(NSPopUpButton *)sender {
    if (_playing)
        return;
    if (sender == _projection)
        [_viewport setProjectionMode:sender.selectedItem.representedObject];
    if (sender == _shading)
        [_viewport setWireframeEnabled:[sender.selectedItem.representedObject isEqual:@"wire"]];
}
- (void)focusActor:(id)sender {
    if (!_playing)
        [_viewport focusSelection];
    [_window makeFirstResponder:_viewport];
}
- (void)controlTextDidChange:(NSNotification *)notification {
    if (notification.object == _filter) {
        [self refreshOutliner];
        return;
    }
    if (notification.object != _prefControls[@"endpoint"]) return;
    NSTextField *endpoint = _prefControls[@"endpoint"];
    NSTextField *trustedEndpoint = _prefControls[@"trustedEndpoint"];
    NSButton *allowKey = _prefControls[@"endpointTrust"];
    if (![endpoint.stringValue isEqualToString:trustedEndpoint.stringValue]) {
        trustedEndpoint.stringValue = @"";
        allowKey.state = NSControlStateValueOff;
    }
    NSString *provider = [(NSPopUpButton *)_prefControls[@"provider"] selectedItem].representedObject;
    BOOL cloud = [provider isEqual:@"openai"] || [provider isEqual:@"mistral"];
    BOOL needsTrust = cloud && !VRIsDefaultKeyEndpoint(provider, endpoint.stringValue);
    allowKey.hidden = !needsTrust;
    allowKey.enabled = needsTrust;
}
- (void)refreshOutliner {
    NSString *query =
        [_filter.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
    BOOL preserveCurrentExpansion = !_outlinerInitialized || !_outlinerQuery.length;
    NSMutableSet<NSString *> *expandedIDs = [_expandedOutlinerIDs mutableCopy] ?: [NSMutableSet set];
    if (_outlinerInitialized && !_outlinerQuery.length) {
        for (NSInteger row = 0; row < _tree.numberOfRows; row++) {
            id item = [_tree itemAtRow:row];
            NSString *identifier = item == _worldItem ? @"@world" : item[@"object"][@"id"];
            if (![identifier isKindOfClass:NSString.class] || !identifier.length) continue;
            if ([_tree isItemExpanded:item]) [expandedIDs addObject:identifier];
            else [expandedIDs removeObject:identifier];
        }
    }

    NSArray *objects = [_scene[@"objects"] isKindOfClass:NSArray.class] ? _scene[@"objects"] : @[];
    NSMutableArray<NSMutableDictionary *> *records = [NSMutableArray arrayWithCapacity:objects.count];
    NSMutableDictionary<NSString *, NSNumber *> *indexes = [NSMutableDictionary dictionaryWithCapacity:objects.count];
    for (NSUInteger index = 0; index < objects.count; index++) {
        NSDictionary *object = objects[index];
        NSString *identifier = VRString(object[@"id"]);
        NSMutableDictionary *record = [@{@"object" : object, @"parentIndex" : @(-1), @"childIndexes" : [NSMutableArray array]} mutableCopy];
        [records addObject:record];
        if (identifier.length && !indexes[identifier]) indexes[identifier] = @(index);
    }
    for (NSUInteger index = 0; index < records.count; index++) {
        NSString *parentID = VRString(records[index][@"object"][@"parentId"]);
        NSNumber *parentIndex = indexes[parentID];
        if (parentIndex && parentIndex.unsignedIntegerValue != index) records[index][@"parentIndex"] = parentIndex;
    }
    // Valid scenes reject cycles. Break one malformed edge defensively so the
    // outliner still has a visible root instead of losing the whole branch.
    for (NSUInteger index = 0; index < records.count; index++) {
        NSMutableSet<NSNumber *> *path = [NSMutableSet setWithObject:@(index)];
        NSInteger node = (NSInteger)index;
        NSInteger parent = [records[index][@"parentIndex"] integerValue];
        while (parent >= 0) {
            if ([path containsObject:@(parent)]) {
                records[(NSUInteger)node][@"parentIndex"] = @(-1);
                break;
            }
            [path addObject:@(parent)];
            node = parent;
            parent = [records[(NSUInteger)parent][@"parentIndex"] integerValue];
        }
    }
    NSMutableArray<NSNumber *> *rootIndexes = [NSMutableArray array];
    NSMutableDictionary<NSString *, NSString *> *parentByID = [NSMutableDictionary dictionaryWithCapacity:records.count];
    for (NSUInteger index = 0; index < records.count; index++) {
        NSInteger parent = [records[index][@"parentIndex"] integerValue];
        if (parent < 0) [rootIndexes addObject:@(index)];
        else {
            [records[(NSUInteger)parent][@"childIndexes"] addObject:@(index)];
            NSString *identifier = VRString(records[index][@"object"][@"id"]);
            NSString *parentID = VRString(records[(NSUInteger)parent][@"object"][@"id"]);
            if (identifier.length && parentID.length) parentByID[identifier] = parentID;
        }
    }

    NSString *normalizedQuery = query.lowercaseString;
    NSMutableSet<NSString *> *matchingIDs = [NSMutableSet set];
    __block NSUInteger matchingCount = 0;
    __block NSDictionary *(^filterNode)(NSUInteger);
    filterNode = ^NSDictionary *(NSUInteger index) {
        NSMutableArray *children = [NSMutableArray array];
        for (NSNumber *childIndex in records[index][@"childIndexes"]) {
            NSDictionary *child = filterNode(childIndex.unsignedIntegerValue);
            if (child) [children addObject:child];
        }
        NSDictionary *object = records[index][@"object"];
        NSString *identifier = VRString(object[@"id"]);
        NSString *name = VRString(object[@"name"]);
        NSString *kind = VRKindTitle(VRDisplayKind(object));
        NSString *type = VRString(object[@"type"]);
        BOOL matches = !normalizedQuery.length || [name localizedCaseInsensitiveContainsString:query] ||
                       [kind localizedCaseInsensitiveContainsString:query] || [type localizedCaseInsensitiveContainsString:query];
        if (matches) { matchingCount++; if (identifier.length) [matchingIDs addObject:identifier]; }
        if (!matches && !children.count) return nil;
        return @{@"object" : object, @"children" : children};
    };
    NSMutableArray *roots = [NSMutableArray array];
    for (NSNumber *index in rootIndexes) {
        NSDictionary *root = filterNode(index.unsignedIntegerValue);
        if (root) [roots addObject:root];
    }
    filterNode = nil;
    _visibleObjects = [roots copy];
    _matchingOutlinerCount = matchingCount;
    NSString *sceneName = VRString(_scene[@"name"]);
    _worldRowVisible = _scene && (!normalizedQuery.length || [sceneName localizedCaseInsensitiveContainsString:query] || roots.count > 0);
    _worldItem = _worldRowVisible ? @{@"_outlinerWorld" : @YES, @"object" : (_scene ?: @{}), @"children" : _visibleObjects} : nil;
    NSMutableDictionary<NSString *, NSDictionary *> *visibleByID = [NSMutableDictionary dictionary];
    __block void (^indexVisibleNodes)(NSArray *);
    indexVisibleNodes = ^(NSArray *nodes) {
        for (NSDictionary *node in nodes) {
            NSString *identifier = VRString(node[@"object"][@"id"]);
            if (identifier.length) visibleByID[identifier] = node;
            indexVisibleNodes(node[@"children"] ?: @[]);
        }
    };
    indexVisibleNodes(_visibleObjects);
    indexVisibleNodes = nil;
    _outlinerNodesByID = [visibleByID copy];
    _outlinerParentByID = [parentByID copy];

    if (!_outlinerInitialized) {
        [expandedIDs addObject:@"@world"];
        __block void (^expandAll)(NSArray *);
        expandAll = ^(NSArray *nodes) {
            for (NSDictionary *node in nodes) {
                if ([node[@"children"] count]) [expandedIDs addObject:VRString(node[@"object"][@"id"])];
                expandAll(node[@"children"] ?: @[]);
            }
        };
        expandAll(_visibleObjects);
        expandAll = nil;
    }
    // Capture the user's expansion state before adding temporary search paths.
    if (preserveCurrentExpansion) _expandedOutlinerIDs = [expandedIDs mutableCopy];
    if (_outlinerInitialized && normalizedQuery.length) {
        [expandedIDs addObject:@"@world"];
        for (NSString *identifier in matchingIDs) {
            NSNumber *nodeIndex = indexes[identifier];
            NSInteger parentIndex = nodeIndex ? [records[nodeIndex.unsignedIntegerValue][@"parentIndex"] integerValue] : -1;
            while (parentIndex >= 0) {
                NSString *parentID = VRString(records[(NSUInteger)parentIndex][@"object"][@"id"]);
                if (parentID.length) [expandedIDs addObject:parentID];
                parentIndex = [records[(NSUInteger)parentIndex][@"parentIndex"] integerValue];
            }
        }
    }
    if (!normalizedQuery.length) _expandedOutlinerIDs = expandedIDs;
    _outlinerQuery = normalizedQuery;
    _outlinerInitialized = YES;
    NSUInteger count = [_scene[@"objects"] count];
    _count.stringValue = query.length ? [NSString stringWithFormat:@"%lu / %lu", (unsigned long)_matchingOutlinerCount,
                                                                   (unsigned long)count]
                                      : [NSString stringWithFormat:@"액터 %lu", (unsigned long)count];
    _emptyFilter.hidden = !query.length || _matchingOutlinerCount > 0;
    _reloading = YES;
    [_tree reloadData];
    NSSet<NSString *> *restoreIDs = normalizedQuery.length ? expandedIDs : _expandedOutlinerIDs;
    if (_worldItem && [restoreIDs containsObject:@"@world"]) [_tree expandItem:_worldItem expandChildren:NO];
    __block void (^restoreExpansion)(NSArray *);
    restoreExpansion = ^(NSArray *nodes) {
        for (NSDictionary *node in nodes) {
            NSString *identifier = VRString(node[@"object"][@"id"]);
            if ([restoreIDs containsObject:identifier]) [_tree expandItem:node expandChildren:NO];
            restoreExpansion(node[@"children"] ?: @[]);
        }
    };
    restoreExpansion(_visibleObjects);
    restoreExpansion = nil;
    [self updateRowSelection];
    _reloading = NO;
}
- (NSDictionary *)outlinerNodeForID:(NSString *)identifier {
    return identifier.length ? _outlinerNodesByID[identifier] : nil;
}
- (void)updateRowSelection {
    id item = _selection.length ? [self outlinerNodeForID:_selection] : _worldItem;
    if (_selection.length && item) {
        [_tree expandItem:_worldItem expandChildren:NO];
        NSMutableArray<NSString *> *parents = [NSMutableArray array];
        NSMutableSet<NSString *> *seen = [NSMutableSet set];
        NSString *parent = _outlinerParentByID[_selection];
        while (parent.length && ![seen containsObject:parent]) {
            [seen addObject:parent];
            [parents addObject:parent];
            parent = _outlinerParentByID[parent];
        }
        for (NSString *parentID in parents.reverseObjectEnumerator) {
            NSDictionary *ancestor = [self outlinerNodeForID:parentID];
            if (ancestor) [_tree expandItem:ancestor expandChildren:NO];
        }
    }
    NSInteger row = item ? [_tree rowForItem:item] : -1;
    if (row < 0)
        [_tree deselectAll:nil];
    else
        [_tree selectRowIndexes:[NSIndexSet indexSetWithIndex:(NSUInteger)row] byExtendingSelection:NO];
}
- (void)select:(NSString *)key {
    _selection = key ?: @"";
    if (_selection.length && ![[_scene[@"objects"] valueForKey:@"id"] containsObject:_selection])
        _selection = @"";
    _reloading = YES;
    [self updateRowSelection];
    _reloading = NO;
    [_viewport selectObject:_selection];
    [self renderInspector];
}
- (void)pickActor:(NSString *)key {
    if (key.length && ![[_scene[@"objects"] valueForKey:@"id"] containsObject:key]) return;
    if (key.length && ![self outlinerNodeForID:key]) {
        _filter.stringValue = @"";
        [self refreshOutliner];
    }
    [self select:key];
    if (_tree.selectedRow >= 0)
        [_tree scrollRowToVisible:_tree.selectedRow];
}
- (NSInteger)outlineView:(NSOutlineView *)outlineView numberOfChildrenOfItem:(id)item {
    if (!item) return _worldRowVisible ? 1 : 0;
    if (item == _worldItem) return (NSInteger)_visibleObjects.count;
    return (NSInteger)[item[@"children"] count];
}
- (id)outlineView:(NSOutlineView *)outlineView child:(NSInteger)index ofItem:(id)item {
    if (!item) return index == 0 ? _worldItem : nil;
    if (item == _worldItem) return _visibleObjects[index];
    return item[@"children"][index];
}
- (BOOL)outlineView:(NSOutlineView *)outlineView isItemExpandable:(id)item {
    return item == _worldItem ? _visibleObjects.count > 0 : [item[@"children"] count] > 0;
}
- (NSView *)outlineView:(NSOutlineView *)outlineView viewForTableColumn:(NSTableColumn *)tableColumn item:(id)item {
    BOOL world = item == _worldItem;
    NSDictionary *obj = world ? nil : item[@"object"];
    NSString *type = VRDisplayKind(obj);
    NSTableCellView *cell = [NSTableCellView new];
    NSStackView *line = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 7);
    VRFill(line, cell, NSEdgeInsetsMake(0, 4, 0, 9));
    [line addArrangedSubview:VRIconView(world ? @"globe" : VRActorSymbol(type), 12,
                                        world ? VRBlue() : VRActorColor(type), 16)];
    NSTextField *name = VRLabel(world ? VRString(_scene[@"name"]) : VRString(obj[@"name"]), 12,
                              world ? NSFontWeightSemibold : NSFontWeightRegular);
    cell.textField = name;
    [line addArrangedSubview:name];
    [line addArrangedSubview:VRSpacer()];
    NSTextField *kind = VRLabel(world ? @"월드" : VRKindTitle(type), 10, NSFontWeightRegular);
    kind.textColor = VRMuted();
    [line addArrangedSubview:kind];
    [cell setAccessibilityLabel:name.stringValue];
    return cell;
}
- (void)outlineViewSelectionDidChange:(NSNotification *)note {
    NSInteger row = _tree.selectedRow;
    if (!_reloading && row >= 0) {
        id item = [_tree itemAtRow:row];
        [self select:item == _worldItem ? @"" : VRString(item[@"object"][@"id"])];
    }
}
- (void)acknowledgeSavegameFrameIfNeeded:(NSDictionary *)frame {
    if (!_savegameFrameAckRequestID.length || ![_savegameFrameAckVisitEpoch isEqual:frame[@"visitEpoch"]] ||
        ![_savegameFrameAckResourceRevision isEqual:frame[@"resourceRevision"]]) return;
    [_host send:@{@"type":@"runtimeFrameAccepted", @"saveRequestId":_savegameFrameAckRequestID,
                  @"visitEpoch":_savegameFrameAckVisitEpoch, @"resourceRevision":_savegameFrameAckResourceRevision}];
    _savegameFrameAckRequestID=nil;_savegameFrameAckVisitEpoch=nil;_savegameFrameAckResourceRevision=nil;
}
- (void)receive:(NSDictionary *)packet {
    if(_connectionFailed || _terminating)return;
    if([packet[@"type"] isEqual:@"connectionError"]) {
        _connectionFailed=YES;_playing=NO;
        [_graphicsRecovery close];
        [_viewport closeRuntime];
        _viewport.inputChanged=nil;_viewport.pick=nil;_viewport.replay=nil;_viewport.stop=nil;_viewport.runtimeUISend=nil;_viewport.runtimeUIPresented=nil;
        [_viewport clearKeys:YES];
        NSString *message=VRString(packet[@"message"]);
        [self status:message];
        fprintf(stderr,"native connection failed: %s\n",message.UTF8String);
        if(_qa)exit(2);
        [self receiveGameUIPacket:packet];
        [self receiveReleasePacket:packet];
        [self receiveSavePacket:packet];
        [self receiveSavegameSlotsPacket:packet];
        [self receiveProjectGenerationsPacket:packet];
        if(_prefabEditor)[self receivePrefabPacket:packet];
        if(_gameUIDesigner || _prefabEditor || _releaseEditor || _saveEditor || _savegameSlotsEditor || _projectGenerationsEditor)return;
        VRShowConnectionFailure(_window,message);
        return;
    }
    [self receiveBehaviorPacket:packet];
    [self receivePrefabPacket:packet];
    [self receiveGameUIPacket:packet];
    [self receiveReleasePacket:packet];
    [self receiveSavePacket:packet];
    [self receiveSavegameSlotsPacket:packet];
    [self receiveProjectGenerationsPacket:packet];
    NSString *type = packet[@"type"];
    if ([type isEqual:@"planPreview"]) {
        [self reviewAIPlan:packet];
        return;
    }
    if ([type isEqual:@"assetSourceEditor"]) {
        [_projectAssets receiveSourceEditorPacket:packet];
        return;
    }
    if ([type isEqual:@"assetSourceSaved"]) {
        [_projectAssets receiveSourceSavedPacket:packet];
        return;
    }
    if ([type isEqual:@"runtimePrepare"]) {
        _savegameFrameAckRequestID=nil;_savegameFrameAckVisitEpoch=nil;_savegameFrameAckResourceRevision=nil;
        __weak Studio *weak = self;
        [_viewport prepareRuntime:packet completion:^(BOOL ok, NSString *message) {
            Studio *studio = weak;
            if (!studio || studio->_connectionFailed || studio->_terminating) return;
            [studio->_host runtimePreparedFor:packet ok:ok message:message uiViewport:ok?studio->_viewport.runtimeUIViewport:nil];
            if(ok&&studio->_viewport.hasRuntimeUI){studio->_score.hidden=YES;[studio status:@""];}
            if (!ok) {
                if (studio->_viewport.needsBackendRecovery) [studio->_graphicsRecovery didFail:message];
                else [studio status:message];
            }
        }];
        return;
    }
    if([type isEqual:@"runtimeUIAck"]){NSString *error=nil;if(![_viewport runtimeUIAck:packet error:&error])[_host rejectMessage:error];return;}
    if ([type isEqual:@"runtimeCancel"]) {
        _savegameFrameAckRequestID=nil;_savegameFrameAckVisitEpoch=nil;_savegameFrameAckResourceRevision=nil;
        NSString *error = nil;
        if (![_viewport cancelRuntime:packet error:&error]) [_host rejectMessage:error];
        return;
    }
    if ([type isEqual:@"frame"]) {
        if (!_playing)
            return;
        NSDictionary *frame = packet[@"frame"], *s = frame[@"status"];
        NSString *saveRequestID=packet[@"saveRequestId"];
        if([saveRequestID isKindOfClass:NSString.class]&&saveRequestID.length&&[frame[@"visitEpoch"] isKindOfClass:NSString.class]&&[frame[@"resourceRevision"] isKindOfClass:NSNumber.class]){
            _savegameFrameAckRequestID=saveRequestID;_savegameFrameAckVisitEpoch=frame[@"visitEpoch"];_savegameFrameAckResourceRevision=frame[@"resourceRevision"];
        }
        if (_viewport.hasRuntimeCatalog || frame[@"visitEpoch"] || frame[@"registry"]) {
            NSString *error = nil;
            NSInteger applied = [_viewport applyRuntimeFrame:frame error:&error];
            if (applied < 0) {
                NSDictionary *token = _viewport.runtimeToken;
                [_viewport invalidateRuntime];
                [_host runtimePreparedFor:token ok:NO message:error];
            }
            if (applied <= 0) return;
            if (!_viewport.hasRuntimeUI) [self acknowledgeSavegameFrameIfNeeded:frame];
        } else [_viewport applyFrame:frame];
        _score.hidden=NO;
        _score.stringValue = [_scene[@"rules"][@"mode"] isEqual:@"custom"] ? @"사용자 행동" : [s[@"remaining"] isKindOfClass:NSNumber.class]
                                 ? [NSString stringWithFormat:@"%@초", s[@"remaining"]]
                                 : [NSString stringWithFormat:@"수정 %@ / %@", s[@"collected"], s[@"goal"]];
        [self status:VRString(s[@"message"])];
        if (_qa == 4 && ([frame[@"poses"] count] || frame[@"registry"])) {
            _qa = 5;
            [_play performClick:nil];
        }
        return;
    }
    if ([type isEqual:@"mesh"]) {
        if (_qa == 3 && [packet[@"parts"] count] > 1) {
            _viewport.probeScene = YES;
            __weak Studio *weak = self;
            _viewport.probe = ^(BOOL drawn) {
              [weak testedScene:drawn];
            };
        }
        __weak Studio *weak = self;
        [_viewport installLegacyParts:packet[@"parts"] completion:^(BOOL ok, NSString *message) {
            Studio *studio = weak;
            if (studio && !ok) {
                if (studio->_viewport.needsBackendRecovery) [studio->_graphicsRecovery didFail:message];
                else [studio->_host rejectMessage:message];
            }
        }];
        return;
    }
    if ([type isEqual:@"document"]) {
        [self document:VRString(packet[@"title"]) text:VRString(packet[@"text"])];
        return;
    }
    if ([type isEqual:@"notice"]) {
        [_projectAssets receiveSourceNotice:packet];
        if (![packet[@"pending"] boolValue]) {
            _importingAsset = NO;
            _placingAssetID = nil;
            _selectAddedGate = NO;
        }
        [self status:VRString(packet[@"message"])];
        return;
    }
    if (![type isEqual:@"state"])
        return;
    NSDictionary *previousScene = _scene;
    _settings = packet[@"settings"] ?: @{};
    _viewport.interactionKey = VRString(_settings[@"interactionKey"]) ?: @"KeyE";
    _scene = packet[@"scene"];
    _projectRevision = packet[@"projectRevision"] ?: @"";
    _projectFilePath = VRString(packet[@"projectFilePath"]) ?: @"";
    _projectFolderPath = VRString(packet[@"projectFolderPath"]) ?: @"";
    _recentProjects = [packet[@"recentProjects"] isKindOfClass:NSArray.class] ? packet[@"recentProjects"] : @[];
    [self refreshRecentProjectsMenu];
    BOOL wasPlaying = _playing;
    _playing = [packet[@"playing"] boolValue];
    if (!_playing) [_viewport invalidateRuntime];
    _graphicsRecovery.playing = _playing;
    NSString *level = VRString(packet[@"activeLevelId"]);
    BOOL switched = _activeLevel.length && ![_activeLevel isEqual:level];
    if (_playing && !wasPlaying) {
        _savedEditingLevel = _activeLevel;
        _savedSelection = _selection;
    }
    if (switched) {
        _selection = @"";
        _filter.stringValue = @"";
        _selectAddedGate = NO;
        _placingAssetID = nil;
        if (!_viewport.hasRuntimeCatalog) {
            [_viewport applyFrame:@{}];
            [_viewport setParts:@[]];
        }
    }
    if (wasPlaying && !_playing) {
        if ([level isEqual:_savedEditingLevel]) _selection = _savedSelection ?: @"";
        _savedEditingLevel = _savedSelection = nil;
    }
    _activeLevel = level;
    _levels = packet[@"levels"] ?: @[];
    _assetUsage = packet[@"assetUsage"] ?: @{};
    _assetDedup = packet[@"assetDedup"] ?: @{};
    _assetSourceIDs = packet[@"assetSourceIds"] ?: @[];
    _startLevel = VRString(packet[@"startLevelId"]);
    _projectName = VRString(packet[@"projectName"]);
    _projectFormat = [packet[@"projectFormat"] integerValue];
    _gameUIAvailability = VRGameUISupportSnapshot(packet);
    [self refreshLevelSwitch];
    NSString *requested = VRString(packet[@"backend"]);
    if (requested.length && ![requested isEqual:_desiredBackend]) {
        NSString *err = nil;
        if ([_viewport useBackend:requested error:&err]) { _desiredBackend = requested; _gpuError = nil; }
        else _gpuError = err;
    }
    [_gameUIDesigner setBackend:_viewport.backend];
    // Derived matrices belong to the renderer, never to the editable document.
    NSDictionary *viewportScene = _scene;
    if ([packet[@"transforms"] isKindOfClass:NSArray.class]) {
        NSMutableDictionary *display = [_scene mutableCopy];
        display[@"transforms"] = packet[@"transforms"];
        viewportScene = display;
    }
    [_viewport setScene:viewportScene playing:_playing];
    [_prefControls[@"gpu"] setEnabled:!_playing && !_viewport.hasRuntimeCatalog];
    _sceneTitle.stringValue = _projectName.length ? _projectName : VRString(_scene[@"name"]);
    _window.title = [NSString stringWithFormat:@"%@ — Vibereal Studio", _sceneTitle.stringValue];
    _engineLabel.stringValue = _viewport.backend.uppercaseString ?: @"GPU 연결 실패";
    VRActionButton *play = (VRActionButton *)_play;
    play.title = _playing ? @"중지" : @"플레이";
    play.symbol = _playing ? @"stop.fill" : @"play.fill";
    play.style = _playing ? VRStopButton : VRPlayButton;
    [play setAccessibilityLabel:_playing ? @"플레이 중지" : @"플레이"];
    if (!_playing)
        _score.stringValue = @"";
    _undo.enabled = !_playing && [packet[@"canUndo"] boolValue];
    _redo.enabled = !_playing && [packet[@"canRedo"] boolValue];
    if (_playing) {
        if (![_projection itemWithTitle:@"게임 카메라"])
            [_projection addItemWithTitle:@"게임 카메라"];
        [_projection selectItemWithTitle:@"게임 카메라"];
        [_shading selectItemAtIndex:0];
    } else {
        if ([_projection itemWithTitle:@"게임 카메라"])
            [_projection removeItemWithTitle:@"게임 카메라"];
        [_projection
            selectItemAtIndex:[_projection indexOfItemWithRepresentedObject:_viewport.projectionMode]];
        [_shading selectItemAtIndex:_viewport.wireframeEnabled ? 1 : 0];
    }
    _applyDetails.enabled = _prompt.enabled = _submit.enabled = _add.enabled = _place.enabled =
        _projection.enabled = _shading.enabled = !_playing;
    for (NSButton *button in _suggestions)
        button.enabled = !_playing;
    _providerLabel.stringValue = (@{@"local" : @"로컬 명령",
                                    @"openai" : @"OpenAI",
                                    @"ollama" : @"Ollama"})[VRString(_settings[@"provider"])]
                                     ?: @"";
    [self refreshAssetDrawer];
    if (_importingAsset) {
        NSSet *existing = [NSSet setWithArray:[previousScene[@"assets"] valueForKey:@"id"] ?: @[]];
        for (NSDictionary *asset in _scene[@"assets"]) {
            if ([existing containsObject:asset[@"id"]]) continue;
            [_projectAssets revealAsset:asset[@"id"]];
            _importingAsset = NO;
            break;
        }
    }
    [self refreshOutliner];
    NSString *placedID = nil;
    if (_placingAssetID) {
        NSSet *existing = [NSSet setWithArray:[previousScene[@"objects"] valueForKey:@"id"] ?: @[]];
        for (NSDictionary *object in _scene[@"objects"]) {
            if ([object[@"assetId"] isEqual:_placingAssetID] && ![existing containsObject:object[@"id"]]) {
                placedID = object[@"id"];
                _placingAssetID = nil;
                break;
            }
        }
    }
    if (_selectAddedGate) {
        NSSet *known = [NSSet setWithArray:[previousScene[@"objects"] valueForKey:@"id"] ?: @[]];
        for (NSDictionary *object in _scene[@"objects"]) {
            if ([object[@"type"] isEqual:@"gate"] && ![known containsObject:object[@"id"]]) {
                placedID = object[@"id"];
                _selectAddedGate = NO;
                break;
            }
        }
    }
    if([packet[@"selection"] isKindOfClass:NSString.class] && VRBehaviorDescriptor(_scene[@"objects"],packet[@"selection"]))placedID=packet[@"selection"];
    if (placedID) [self pickActor:placedID];
    else [self select:_selection];
    if (_gpuError.length)
        [self status:_gpuError];
    else if (VRString(packet[@"message"]).length)
        [self status:packet[@"message"]];
    else if (_playing)
        [self status:@"방향키 또는 WASD 이동 · Space 점프 · E 상호작용 · R 재시작 · Esc 종료"];
    else
        [self status:@"드래그 회전 · 스크롤 확대 · 클릭 선택"];
    [self flushAssociatedProjectsAfterReady];
    if (_qa == 1 && _scene) {
        if (![_settings[@"provider"] isEqual:@"local"]) {
            fprintf(stderr, "native-session requires an isolated local-provider project.\n");
            exit(2);
        }
        NSString *goal = [_fields[@"goal"] stringValue];
        [_fields[@"goal"] setStringValue:@"1.5"];
        [self apply:nil];
        if (![_status.stringValue containsString:@"정수"]) {
            fprintf(stderr, "Missing integer validation.\n");
            exit(2);
        }
        [_fields[@"goal"] setStringValue:goal];
        [self preferences:nil];
        NSWindow *sheet = _window.attachedSheet;
        if (!sheet) {
            fprintf(stderr, "Settings sheet did not open.\n");
            exit(2);
        }
        [_window endSheet:sheet returnCode:NSAlertSecondButtonReturn];
        NSString *actor = _scene[@"objects"][0][@"id"];
        NSDictionary *savedScene = _scene;
        NSString *savedSelection = _selection;
        NSSet<NSString *> *savedExpandedIDs = [_expandedOutlinerIDs copy] ?: [NSSet set];
        if (!_expandedOutlinerIDs) _expandedOutlinerIDs = [NSMutableSet set];
        [_expandedOutlinerIDs addObject:@"__world"];
        NSMutableDictionary *fixtureScene = [savedScene mutableCopy];
        fixtureScene[@"objects"] = @[
            @{@"id" : @"__world", @"name" : @"시험 루트", @"type" : @"rock"},
            @{@"id" : @"qa-child", @"name" : @"시험 자식", @"type" : @"rock", @"parentId" : @"__world"},
            @{@"id" : @"qa-match", @"name" : @"계층 검색 대상", @"type" : @"entity", @"parentId" : @"qa-child"}
        ];
        _scene = fixtureScene;
        _selection = @"";
        _filter.stringValue = @"";
        [self refreshOutliner];
        [_tree collapseItem:[self outlinerNodeForID:@"__world"]];
        _filter.stringValue = @"계층 검색 대상";
        [self refreshOutliner];
        id rootRow = _tree.numberOfRows > 1 ? [_tree itemAtRow:1] : nil;
        id childRow = _tree.numberOfRows > 2 ? [_tree itemAtRow:2] : nil;
        id matchRow = _tree.numberOfRows > 3 ? [_tree itemAtRow:3] : nil;
        if (_tree.numberOfRows != 4 || ![rootRow[@"object"][@"id"] isEqual:@"__world"] ||
            ![childRow[@"object"][@"id"] isEqual:@"qa-child"] ||
            ![matchRow[@"object"][@"id"] isEqual:@"qa-match"] ||
            ![_tree isItemExpanded:_worldItem] || ![_tree isItemExpanded:rootRow] || ![_tree isItemExpanded:childRow]) {
            fprintf(stderr, "Native hierarchy filtering or ancestor expansion failed.\n");
            exit(2);
        }
        [_tree selectRowIndexes:[NSIndexSet indexSetWithIndex:(NSUInteger)[_tree rowForItem:matchRow]] byExtendingSelection:NO];
        if (![_selection isEqual:@"qa-match"] || ![_current[@"id"] isEqual:@"qa-match"]) {
            fprintf(stderr, "Native outline row selection did not update the inspector.\n");
            exit(2);
        }
        _filter.stringValue = @"";
        [self refreshOutliner];
        id restoredRootRow = [self outlinerNodeForID:@"__world"];
        if (!restoredRootRow || [_tree isItemExpanded:restoredRootRow] || ![_tree isItemExpanded:_worldItem]) {
            fprintf(stderr, "Native hierarchy search did not restore the user's collapsed row.\n");
            exit(2);
        }
        _scene = savedScene;
        _selection = savedSelection;
        _expandedOutlinerIDs = [savedExpandedIDs mutableCopy];
        _filter.stringValue = @"";
        [self refreshOutliner];
        [self select:actor];
        _filter.stringValue = @"__no_matching_actor__";
        [self refreshOutliner];
        if (_tree.numberOfRows != 0 || _tree.selectedRow >= 0 || ![_current[@"id"] isEqual:actor]) {
            fprintf(stderr, "Filtering changed the inspected actor.\n");
            exit(2);
        }
        _filter.stringValue = @"";
        [self refreshOutliner];
        [_projection selectItemAtIndex:1];
        [self changeView:_projection];
        [_shading selectItemAtIndex:1];
        [self changeView:_shading];
        if (![_viewport.projectionMode isEqual:@"top"] || !_viewport.wireframeEnabled) {
            fprintf(stderr, "Viewport modes did not change.\n");
            exit(2);
        }
        [_projection selectItemAtIndex:0];
        [self changeView:_projection];
        [_shading selectItemAtIndex:0];
        [self changeView:_shading];
        [_drawerTab performClick:nil];
        VRActionButton *tile = _assetTiles[1];
        [tile performClick:nil];
        if (_drawer.hidden || !tile.selected || ![_chosenKind isEqual:@"rock"]) {
            fprintf(stderr, "Content selection did not open.\n");
            exit(2);
        }
        _beforeCount = [_scene[@"objects"] count];
        _qa = 7;
        [_place performClick:nil];
    } else if (_qa == 7 && [_scene[@"objects"] count] == _beforeCount + 1) {
        if (![[_scene[@"objects"] lastObject][@"type"] isEqual:@"rock"]) {
            fprintf(stderr, "Wrong placed actor.\n");
            exit(2);
        }
        NSString *filename = [NSString stringWithFormat:@"asset-%@.obj", NSUUID.UUID.UUIDString];
        _qaAssetPath = [NSTemporaryDirectory() stringByAppendingPathComponent:filename];
        NSString *obj = @"v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n";
        if (![obj writeToFile:_qaAssetPath atomically:YES encoding:NSUTF8StringEncoding error:nil])
            exit(2);
        _qa = 8;
        [self acceptImportPath:_qaAssetPath];
    } else if (_qa == 8 && _projectAssets.selectedAsset) {
        [NSFileManager.defaultManager removeItemAtPath:_qaAssetPath error:nil];
        _qaAssetPath = nil;
        if (_assetSource.selectedSegment != 1 || _projectAssets.hidden || !_place.enabled)
            exit(2);
        _beforeCount = [_scene[@"objects"] count];
        _qa = 9;
        [_place performClick:nil];
    } else if (_qa == 9 && [_scene[@"objects"] count] == _beforeCount + 1) {
        if (![_current[@"assetId"] isEqual:_projectAssets.selectedAsset[@"id"]]) {
            fprintf(stderr, "Project asset placement did not select its linked actor.\n");
            exit(2);
        }
        [_consoleTab performClick:nil];
        [_suggestions.firstObject performClick:nil];
        if (_console.hidden || !_prompt.stringValue.length) {
            fprintf(stderr,
                    "Console state after switching (hidden=%d, dock=%ld, input length=%lu, suggestion "
                    "enabled=%d).\n",
                    _console.hidden, (long)_dock, (unsigned long)_prompt.stringValue.length,
                    [_suggestions.firstObject isEnabled]);
            exit(2);
        }
        _beforeCount = [_scene[@"objects"] count];
        _qa = 2;
        dispatch_async(dispatch_get_main_queue(), ^{
          self->_prompt.stringValue = @"등불 1개를 추가해 줘";
          [self->_submit performClick:nil];
        });
    } else if (_qa == 2 && [_scene[@"objects"] count] == _beforeCount + 1)
        _qa = 3;
    else if (_qa == 5 && !_playing) {
        _qa = 6;
        fprintf(stderr,
                "native-session ok: AppKit settings, filtered outliner and details, camera/shading, content "
                "drawer placement, project OBJ import and linked actor placement, local prompt, GPU scene %s, live physics frame, stop.\n",
                _viewport.backend.UTF8String);
        [self send:@"quit"];
    }
}
- (void)testedScene:(BOOL)drawn {
    if (!drawn) {
        fprintf(stderr, "No scene pixels in GPU framebuffer.\n");
        exit(2);
    }
    if (_qa == 3) {
        _qa = 4;
        [_play performClick:nil];
    }
}
- (void)play:(id)sender {
    [self send:_playing ? @"stop" : @"play"];
}
- (void)undo:(id)sender {
    if (_undo.enabled)
        [self send:@"undo"];
}
- (void)redo:(id)sender {
    if (_redo.enabled)
        [self send:@"redo"];
}
- (void)resetCamera:(id)sender {
    [_viewport resetCamera];
}
- (void)plan:(id)sender {
    NSString *text =
        [_prompt.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
    if (!text.length || _playing)
        return;
    BOOL preview = ![(_settings[@"provider"] ?: @"local") isEqual:@"local"];
    [_host send:@{@"type" : @"plan", @"prompt" : text, @"selection" : _selection, @"preview" : @(preview)}];
    [self status:@"장면 명령을 처리하고 있습니다."];
    _prompt.stringValue = @"";
}
- (void)reviewAIPlan:(NSDictionary *)packet {
    NSString *token = VRString(packet[@"planToken"]);
    NSString *revision = VRString(packet[@"baseProjectRevision"]);
    if (_connectionFailed || _playing || _window.attachedSheet || !token.length || !revision.length || ![_projectRevision isEqual:revision]) {
        if (token.length) [_host send:@{@"type" : @"discardPlan", @"planToken" : token}];
        [self status:@"프로젝트가 변경되어 AI 변경안을 폐기했습니다. 최신 장면에서 다시 요청하세요."];
        return;
    }
    NSMutableString *details = [NSMutableString stringWithFormat:@"%@\n\n", VRString(packet[@"summary"])];
    NSArray *changes = [packet[@"changes"] isKindOfClass:NSArray.class] ? packet[@"changes"] : @[];
    for (NSDictionary *change in changes) {
        if (![change isKindOfClass:NSDictionary.class]) continue;
        [details appendFormat:@"• %@ · %@\n  이전: %@\n  제안: %@\n\n", VRString(change[@"group"]), VRString(change[@"name"]), VRString(change[@"before"]), VRString(change[@"after"])];
    }
    NSAlert *alert = [NSAlert new];
    alert.messageText = @"AI 변경안 검토";
    alert.informativeText = details;
    BOOL canRefine = [packet[@"canRefine"] boolValue];
    if (canRefine) {
        [details appendString:@"\n\n추가 요청을 선택하면 지시를 더 입력해 이 변경안에 묶을 수 있습니다. 최대 6개 요청을 한 번에 적용합니다."];
        alert.informativeText = details;
    }
    [alert addButtonWithTitle:@"변경안 적용"];
    if (canRefine) [alert addButtonWithTitle:@"추가 요청"];
    [alert addButtonWithTitle:@"폐기"];
    __weak Studio *weak = self;
    [alert beginSheetModalForWindow:_window completionHandler:^(NSModalResponse response) {
        Studio *studio = weak;
        if (!studio || studio->_connectionFailed || studio->_terminating) return;
        BOOL current = !studio->_playing && [studio->_projectRevision isEqual:revision];
        if (response == NSAlertFirstButtonReturn && current) {
            [studio->_host send:@{@"type" : @"applyPlan", @"planToken" : token, @"baseProjectRevision" : revision}];
            [studio status:@"AI 변경안을 저장하고 있습니다."];
        } else if (canRefine && response == NSAlertSecondButtonReturn && current) {
            [studio->_host send:@{@"type" : @"refinePlanReady", @"planToken" : token, @"baseProjectRevision" : revision}];
            [studio status:@"추가 요청을 입력하세요. 다음 미리보기에 기존 변경이 함께 표시됩니다."];
            [studio->_window makeFirstResponder:studio->_prompt];
        } else {
            [studio->_host send:@{@"type" : @"discardPlan", @"planToken" : token}];
            [studio status:current ? @"AI 변경안을 적용하지 않았습니다." : @"프로젝트가 변경되어 오래된 AI 변경안을 적용하지 않았습니다."];
        }
    }];
}
- (void)add:(id)sender {
    if (_playing)
        return;
    NSMenu *menu = [NSMenu new];
    for (NSString *k in VRKinds()) {
        NSMenuItem *item = [menu addItemWithTitle:VRKindTitle(k) action:@selector(addKind:) keyEquivalent:@""];
        item.target = self;
        item.representedObject = k;
    }
    NSMenuItem *entity=[menu addItemWithTitle:@"일반 엔티티" action:@selector(addEntity:) keyEquivalent:@""];
    entity.target=self;
    [menu popUpMenuPositioningItem:nil atLocation:NSMakePoint(0, 0) inView:_add];
}
- (void)addKind:(NSMenuItem *)item {
    _selectAddedGate = [item.representedObject isEqual:@"gate"];
    [_host send:@{@"type" : @"add", @"kind" : item.representedObject}];
}
- (void)removeObject:(id)sender {
    if (!_playing && _selection.length)
        [_host send:@{@"type" : @"delete", @"selection" : _selection}];
}
- (void)picker:(NSString *)type save:(BOOL)save {
    if (![self allowGameAction:type]) return;
    if (([type isEqual:@"obj"] || [type isEqual:@"open"] || [type isEqual:@"openDirectory"] || [type isEqual:@"assetImport"] || [type isEqual:@"duplicateProject"] || [type isEqual:@"archiveProject"]) && _playing)
        return;
    if ([type isEqual:@"obj"] && !_selection.length) {
        [self status:@"모델을 교체할 오브젝트를 선택하세요."];
        return;
    }
    NSString *target = [_selection copy];
    BOOL folder = [type isEqual:@"openDirectory"] || [type isEqual:@"saveDirectory"];
    NSSavePanel *panel = folder ? [NSOpenPanel openPanel] : save ? [NSSavePanel savePanel] : [NSOpenPanel openPanel];
    if (folder) {
        NSOpenPanel *directoryPanel = (NSOpenPanel *)panel;
        directoryPanel.canChooseFiles = NO;
        directoryPanel.canChooseDirectories = YES;
        directoryPanel.allowsMultipleSelection = NO;
        panel.canCreateDirectories = YES;
        panel.prompt = save ? @"폴더에 저장" : @"프로젝트 열기";
    } else {
        panel.allowedFileTypes = ([type isEqual:@"archiveProject"] || [type isEqual:@"duplicateProject"])
                                     ? @[ @"vibereal" ]
                                     : [type isEqual:@"assetImport"]
                                     ? @[ @"png", @"wav", @"obj", @"gltf", @"glb" ]
                                     : [type isEqual:@"obj"] ? @[ @"obj" ]
                                     : [type isEqual:@"export"] ? @[ @"html" ] : @[ @"vibereal", @"json" ];
    }
    if (save && !folder) {
        NSString *baseName = _projectName.length ? _projectName : @"Vibereal";
        if ([type isEqual:@"duplicateProject"]) baseName = [baseName stringByAppendingString:@" 복사본"];
        if ([type isEqual:@"archiveProject"]) baseName = [baseName stringByAppendingString:@" 보관본"];
        panel.nameFieldStringValue = [NSString stringWithFormat:@"%@.%@", baseName,
                                      [type isEqual:@"export"] ? @"html" : @"vibereal"];
        if ([type isEqual:@"duplicateProject"]) panel.prompt = @"복제본 만들기";
        if ([type isEqual:@"archiveProject"]) panel.prompt = @"보관 파일 만들기";
    }
    [panel beginSheetModalForWindow:_window
                  completionHandler:^(NSModalResponse result) {
                    if (result != NSModalResponseOK || !panel.URL || ![self allowGameAction:type]) return;
                    if ([type isEqual:@"saveDirectory"]) {
                        NSAlert *alert = [NSAlert new];
                        alert.alertStyle = NSAlertStyleWarning;
                        alert.messageText = @"현재 프로젝트를 선택한 폴더에 저장할까요?";
                        alert.informativeText = @"폴더에 기존 Vibereal 프로젝트가 있으면 그 프로젝트 폴더 전체를 교체합니다. 다른 파일이 있는 폴더는 저장되지 않습니다.";
                        [alert addButtonWithTitle:@"폴더에 저장"];
                        [alert addButtonWithTitle:@"취소"];
                        if ([alert runModal] != NSAlertFirstButtonReturn) return;
                    }
                    if ([type isEqual:@"assetImport"]) {
                        [self acceptImportPath:panel.URL.path];
                    } else {
                        [self->_host send:@{@"type" : type, @"path" : panel.URL.path, @"selection" : target}];
                    }
                  }];
}
- (void)openProject:(id)sender {
    [self picker:@"open" save:NO];
}
- (void)openProjectDirectory:(id)sender {
    [self picker:@"openDirectory" save:NO];
}
- (void)saveProject:(id)sender {
    if (![self allowGameAction:@"save"]) return;
    if (_projectFilePath.length || _projectFolderPath.length) [_host send:@{@"type" : @"save"}];
    else [self picker:@"save" save:YES];
}
- (void)saveProjectAs:(id)sender {
    [self picker:@"save" save:YES];
}
- (void)duplicateProject:(id)sender {
    [self picker:@"duplicateProject" save:YES];
}
- (void)archiveProject:(id)sender {
    [self picker:@"archiveProject" save:YES];
}
- (void)openRecentProject:(NSMenuItem *)item {
    NSDictionary *project = [item.representedObject isKindOfClass:NSDictionary.class] ? item.representedObject : nil;
    NSString *path = VRString(project[@"path"]);
    if (!path.length || ![self allowGameAction:@"open"]) return;
    NSString *type = [project[@"directory"] boolValue] ? @"openDirectory" : @"open";
    if (_playing) return;
    [_host send:@{@"type" : type, @"path" : path}];
}
- (void)saveProjectDirectory:(id)sender {
    [self picker:@"saveDirectory" save:YES];
}
- (void)exportGame:(id)sender {
    [self picker:@"export" save:YES];
}
- (void)acceptImportPath:(NSString *)path {
    _assetSource.selectedSegment = 1;
    [self showDock:2];
    _importingAsset = YES;
    [_host send:@{@"type":@"assetImport", @"path":path}];
    [self status:@"프로젝트 에셋을 가져오는 중입니다."];
}
- (void)importAsset:(id)sender {
    [self picker:@"assetImport" save:NO];
}
- (void)importModel:(id)sender {
    [self picker:@"obj" save:NO];
}
- (void)newProject:(id)sender {
    if (_playing)
        return;
    NSAlert *alert = [NSAlert new];
    alert.messageText = @"새 프로젝트";
    alert.informativeText = @"현재 프로젝트의 레벨과 공용 에셋을 보관하려면 먼저 프로젝트 파일로 저장하세요.";
    NSPopUpButton *templates = [[NSPopUpButton alloc] initWithFrame:NSMakeRect(0, 0, 230, 27) pullsDown:NO];
    [templates addItemsWithTitles:@[ @"솔바람 섬", @"노을 고개", @"서리 등대", @"물리 놀이터" ]];
    alert.accessoryView = templates;
    [alert addButtonWithTitle:@"만들기"];
    [alert addButtonWithTitle:@"취소"];
    [alert beginSheetModalForWindow:_window
                  completionHandler:^(NSModalResponse r) {
                    if (r == NSAlertFirstButtonReturn)
                        [self->_host send:@{
                            @"type" : @"new",
                            @"template" :
                                @[ @"grove", @"dusk", @"frost", @"physics" ][templates.indexOfSelectedItem]
                        }];
                  }];
}
- (void)field:(NSString *)key title:(NSString *)title value:(id)value inGrid:(NSMutableArray *)rows {
    NSArray *options = choices(key);
    NSControl *control;
    if ([key isEqual:@"parentId"]) {
        NSPopUpButton *pop = [[NSPopUpButton alloc] initWithFrame:NSZeroRect pullsDown:NO];
        NSMutableDictionary *objects = [NSMutableDictionary dictionary];
        for (NSDictionary *object in _scene[@"objects"]) objects[object[@"id"]] = object;
        NSMutableArray *parents = [NSMutableArray arrayWithObject:@{@"id":@"", @"name":@"없음 · 월드 기준"}];
        for (NSDictionary *object in _scene[@"objects"]) {
            NSString *identifier = object[@"id"];
            NSMutableSet *visited = [NSMutableSet set];
            BOOL allowed = YES;
            while (identifier.length) {
                if ([identifier isEqual:_current[@"id"]] || [visited containsObject:identifier]) {
                    allowed = NO;
                    break;
                }
                [visited addObject:identifier];
                identifier = objects[identifier][@"parentId"];
            }
            if (allowed) [parents addObject:object];
        }
        for (NSDictionary *object in parents) {
            NSString *title = [object[@"id"] length] ?
                [NSString stringWithFormat:@"%@ · %@", object[@"name"], object[@"id"]] : object[@"name"];
            NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:title action:nil keyEquivalent:@""];
            item.representedObject = object[@"id"];
            [pop.menu addItem:item];
            if ([item.representedObject isEqual:value ?: @""]) [pop selectItem:item];
        }
        pop.controlSize = NSControlSizeSmall;
        pop.font = [NSFont systemFontOfSize:12];
        pop.bezelStyle = NSBezelStyleTexturedRounded;
        pop.cell.lineBreakMode = NSLineBreakByTruncatingTail;
        [pop setContentCompressionResistancePriority:250 forOrientation:NSLayoutConstraintOrientationHorizontal];
        pop.toolTip = @"부모가 있으면 위치·회전·크기는 부모 기준입니다. 부모를 바꿀 때 현재 로컬 값을 유지합니다.";
        control = pop;
    } else if (options) {
        NSPopUpButton *pop = [[NSPopUpButton alloc] initWithFrame:NSZeroRect pullsDown:NO];
        for (NSString *option in options) {
            [pop addItemWithTitle:choiceTitle(option)];
            pop.lastItem.representedObject = option;
        }
        NSInteger idx = [options indexOfObject:value];
        if (idx != NSNotFound)
            [pop selectItemAtIndex:idx];
        pop.controlSize = NSControlSizeSmall;
        pop.font = [NSFont systemFontOfSize:12];
        pop.bezelStyle = NSBezelStyleTexturedRounded;
        control = pop;
    } else {
        NSTextField *field = [NSTextField textFieldWithString:value ? [value description] : @""];
        field.controlSize = NSControlSizeSmall;
        field.font = [NSFont systemFontOfSize:12];
        field.bezelStyle = NSTextFieldRoundedBezel;
        field.textColor = VRText();
        control = field;
    }
    control.identifier = key;
    if ([@[@"rx", @"ry", @"rz"] containsObject:key])
        control.toolTip = @"로컬 XYZ 오일러 회전각(도), −360~360. 적용 버튼으로 저장합니다.";
    if ([@[@"sx", @"sy", @"sz"] containsObject:key])
        control.toolTip = @"균일 크기에 곱하는 축별 배율, 0.05~20. 기본값은 1입니다.";
    [control setAccessibilityLabel:title];
    control.enabled = !_playing;
    _fields[key] = control;
    NSTextField *caption = VRLabel(title, 12, NSFontWeightRegular);
    caption.textColor = VRMuted();
    [rows addObject:@[ caption, control ]];
}
- (void)section:(NSString *)title fields:(NSArray *)pairs values:(NSDictionary *)values {
    NSStackView *section = VRStack(NSUserInterfaceLayoutOrientationVertical, 6);
    [_inspector addArrangedSubview:section];
    [section.widthAnchor constraintEqualToAnchor:_inspector.widthAnchor constant:-24].active = YES;
    NSStackView *header = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 6);
    [section addArrangedSubview:header];
    VRFullWidth(header, section);
    NSTextField *heading = VRLabel(title, 11, NSFontWeightSemibold);
    heading.textColor = VRMuted();
    [header addArrangedSubview:heading];
    NSView *rule = VRDivider(NO);
    [header addArrangedSubview:rule];
    [rule setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    NSMutableArray *rows = [NSMutableArray array];
    for (NSArray *pair in pairs)
        [self field:pair[0] title:pair[1] value:values[pair[0]] inGrid:rows];
    NSGridView *grid = [NSGridView gridViewWithViews:rows];
    grid.rowSpacing = 4;
    grid.columnSpacing = 8;
    [grid columnAtIndex:0].width = 63;
    [grid columnAtIndex:0].xPlacement = NSGridCellPlacementLeading;
    [grid columnAtIndex:1].xPlacement = NSGridCellPlacementFill;
    [section addArrangedSubview:grid];
    VRFullWidth(grid, section);
}
- (void)renderInspector {
    for (NSView *v in [_inspector.arrangedSubviews copy]) {
        [_inspector removeArrangedSubview:v];
        [v removeFromSuperview];
    }
    _fields = [NSMutableDictionary dictionary];
    _current = nil;
    for (NSDictionary *obj in _scene[@"objects"]) {
        if ([obj[@"id"] isEqual:_selection]) {
            _current = obj;
            break;
        }
    }
    if (!_scene)
        return;
    NSString *type = VRString(_current[@"type"]);
    NSString *displayKind = VRDisplayKind(_current);
    NSStackView *identity = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 9);
    unsigned color = _current ? 0x303a43 : 0x293a4c;
    NSView *badge = VRPanel(color);
    badge.layer.cornerRadius = 4;
    [badge.widthAnchor constraintEqualToConstant:30].active = YES;
    [badge.heightAnchor constraintEqualToConstant:30].active = YES;
    VRFill(VRIconView(_current ? VRActorSymbol(displayKind) : @"globe", 15, _current ? VRActorColor(displayKind) : VRBlue(),
                    20),
         badge, NSEdgeInsetsMake(5, 5, 5, 5));
    [identity addArrangedSubview:badge];
    NSStackView *captions = VRStack(NSUserInterfaceLayoutOrientationVertical, 1);
    [captions addArrangedSubview:VRLabel(_current ? VRString(_current[@"name"]) : VRString(_scene[@"name"]), 14,
                                       NSFontWeightSemibold)];
    NSTextField *subtitle = VRLabel(_current ? VRKindTitle(displayKind) : @"월드 설정", 10, NSFontWeightRegular);
    subtitle.textColor = VRMuted();
    [captions addArrangedSubview:subtitle];
    [identity addArrangedSubview:captions];
    [_inspector addArrangedSubview:identity];
    [self addPrefabInspector];
    if (_current) {
        if ([type isEqual:@"entity"]) {
            NSButton *components=[self action:@"컴포넌트 편집…" symbol:@"square.stack.3d.up" style:VRSubtleButton
                target:@selector(editComponents:) hint:@"표시·충돌·감지 영역·플레이어 조작 구성"];
            components.identifier=@"edit-components";components.enabled=!_playing && _componentCatalog!=nil;
            [_inspector addArrangedSubview:components];
        }
        if ([type isEqual:@"gate"]) [self addPortalControlsForGate:_current];
        [self section:@"액터" fields:@[ @[ @"name", @"이름" ], @[ @"color", @"색상" ] ] values:_current];
        NSMutableDictionary *transform = [_current mutableCopy];
        NSArray *rotation = [_current[@"rotation"] count] == 3 ? _current[@"rotation"] : @[@0,@0,@0];
        NSArray *scale3 = [_current[@"scale3"] count] == 3 ? _current[@"scale3"] : @[@1,@1,@1];
        for (NSUInteger i = 0; i < 3; ++i) {
            transform[@[@"rx",@"ry",@"rz"][i]] = rotation[i];
            transform[@[@"sx",@"sy",@"sz"][i]] = scale3[i];
        }
        [self section:@"트랜스폼 · 부모 기준"
               fields:@[
                   @[ @"parentId", @"부모" ], @[ @"x", @"위치 X" ], @[ @"y", @"위치 Y" ],
                   @[ @"z", @"위치 Z" ], @[ @"scale", @"균일 크기" ]
               ]
               values:transform];
        [self section:@"회전 · 도"
               fields:@[@[@"rx",@"회전 X"],@[@"ry",@"회전 Y"],@[@"rz",@"회전 Z"]]
               values:transform];
        [self section:@"축별 크기 · 배율"
               fields:@[@[@"sx",@"크기 X"],@[@"sy",@"크기 Y"],@[@"sz",@"크기 Z"]]
               values:transform];
        NSTextField *transformHelp = [NSTextField wrappingLabelWithString:
            @"회전·축별 크기·부모가 있는 장면은 강체 물리로 실행합니다. 설정한 중력이 없으면 9.81을 사용합니다."];
        transformHelp.font = [NSFont systemFontOfSize:10];
        transformHelp.textColor = VRMuted();
        [_inspector addArrangedSubview:transformHelp];
        [transformHelp.widthAnchor constraintEqualToAnchor:_inspector.widthAnchor constant:-24].active = YES;
        if ([@[ @"tree", @"rock", @"platform", @"lamp" ] containsObject:type]) {
            NSDictionary *body = _current[@"body"] ?: @{
                @"kind" : @"none",
                @"shape" : @"box",
                @"mass" : @1,
                @"friction" : @.5,
                @"bounce" : @.2
            };
            [self section:@"물리"
                   fields:@[
                       @[ @"kind", @"강체" ], @[ @"shape", @"충돌 모양" ], @[ @"mass", @"질량" ],
                       @[ @"friction", @"마찰" ], @[ @"bounce", @"반발력" ]
                   ]
                   values:body];
        }
        NSString *modelName = VRString(_current[@"model"][@"name"]);
        if (_current[@"assetId"]) {
            for (NSDictionary *asset in _scene[@"assets"]) {
                if ([asset[@"id"] isEqual:_current[@"assetId"]]) {
                    modelName = [NSString stringWithFormat:@"프로젝트 에셋 · %@", VRString(asset[@"name"])];
                    break;
                }
            }
        }
        if (modelName.length)
            [_inspector addArrangedSubview:VRLabel(modelName, 11, NSFontWeightRegular)];
        VRActionButton *import = [self action:@"OBJ 모델 가져오기…"
                                       symbol:@"square.and.arrow.down"
                                        style:VRSubtleButton
                                       target:@selector(importModel:)
                                         hint:@"선택한 액터의 외형 교체"];
        import.enabled = !_playing;
        [_inspector addArrangedSubview:import];
        if (_current[@"model"] || _current[@"assetId"]) {
            NSButton *reset = [self action:@"기본 모델 복원"
                                    symbol:@"arrow.uturn.backward"
                                     style:VRSubtleButton
                                    target:@selector(resetModel:)
                                      hint:@"기본 모델 복원"];
            reset.enabled = !_playing;
            [_inspector addArrangedSubview:reset];
        }
        NSButton *remove = [self action:@"액터 삭제"
                                 symbol:@"trash"
                                  style:VRSubtleButton
                                 target:@selector(removeObject:)
                                   hint:@"선택한 액터 삭제"];
        NSDictionary *components = [_current[@"components"] isKindOfClass:NSDictionary.class] ? _current[@"components"] : @{};
        NSDictionary *gameplay = [components[@"gameplay"] isKindOfClass:NSDictionary.class] ? components[@"gameplay"] : @{};
        BOOL controller = [type isEqual:@"player"] || [components[@"controller"] isKindOfClass:NSDictionary.class];
        BOOL exit = [type isEqual:@"gate"] || [gameplay[@"role"] isEqual:@"exit"];
        BOOL custom = [_scene[@"rules"][@"mode"] isEqual:@"custom"];
        NSArray *objects = [_scene[@"objects"] isKindOfClass:NSArray.class] ? _scene[@"objects"] : @[];
        NSUInteger exitCount = 0;
        for (NSDictionary *candidate in objects) {
            if (![candidate isKindOfClass:NSDictionary.class]) continue;
            NSDictionary *candidateComponents = [candidate[@"components"] isKindOfClass:NSDictionary.class] ? candidate[@"components"] : @{};
            NSDictionary *candidateGameplay = [candidateComponents[@"gameplay"] isKindOfClass:NSDictionary.class] ? candidateComponents[@"gameplay"] : @{};
            if ([candidate[@"type"] isEqual:@"gate"] || [candidateGameplay[@"role"] isEqual:@"exit"]) exitCount++;
        }
        remove.enabled = !_playing && objects.count > 1 && (custom || !controller) && (custom || !exit || exitCount > 1);
        [_inspector addArrangedSubview:remove];
    } else {
        NSButton *behavior=[self action:@"레벨 행동·변수…" symbol:@"arrow.triangle.branch" style:VRSubtleButton
            target:@selector(editLogic:) hint:@"이벤트·조건·행동과 게임·레벨·엔티티 변수 편집"];
        behavior.identifier=@"edit-logic";behavior.enabled=!_playing && _componentCatalog!=nil;
        [_inspector addArrangedSubview:behavior];
        NSNumber *speed=_scene[@"speed"] ?: @4;
        for(NSDictionary *actor in _scene[@"objects"])
            if(actor[@"components"][@"controller"]) speed=actor[@"components"][@"controller"][@"speed"] ?: speed;
        NSDictionary *data = @{
            @"name" : _scene[@"name"] ?: @"",
            @"theme" : _scene[@"theme"] ?: @"grove",
            @"mode" : _scene[@"rules"][@"mode"] ?: @"collect",
            @"seconds" : _scene[@"rules"][@"seconds"] ?: @60,
            @"goal" : _scene[@"goal"] ?: @0,
            @"speed" : speed,
            @"gravity" : _scene[@"physics"][@"gravity"] ?: @""
        };
        [self section:@"레벨" fields:@[ @[ @"name", @"이름" ], @[ @"theme", @"테마" ] ] values:data];
        [self section:@"게임 규칙"
               fields:@[
                   @[ @"mode", @"모드" ], @[ @"seconds", @"제한 시간" ], @[ @"goal", @"수집 목표" ],
                   @[ @"speed", @"이동 속도" ]
               ]
               values:data];
        [self section:@"물리" fields:@[ @[ @"gravity", @"중력" ] ] values:data];
    }
}
- (void)resetModel:(id)sender {
    if (_playing || !_current)
        return;
    [_host send:@{@"type" : @"resetModel", @"selection" : _current[@"id"]}];
}
- (void)apply:(id)sender {
    if (_playing)
        return;
    NSMutableDictionary *values = [NSMutableDictionary dictionary];
    for (NSString *key in _fields) {
        NSControl *field = _fields[key];
        if ([field isKindOfClass:NSPopUpButton.class]) {
            values[key] = [(NSPopUpButton *)field selectedItem].representedObject;
            continue;
        }
        NSString *v = [field.stringValue
            stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
        if ([key isEqual:@"name"] || [key isEqual:@"color"]) {
            values[key] = v;
            continue;
        }
        if (!v.length && [key isEqual:@"gravity"])
            continue;
        NSScanner *scan = [NSScanner scannerWithString:v];
        double n;
        if (![scan scanDouble:&n] || !scan.isAtEnd || !isfinite(n)) {
            [self status:[NSString stringWithFormat:@"%@ 값을 숫자로 입력하세요.", field.accessibilityLabel]];
            return;
        }
        if ([key isEqual:@"seconds"] || [key isEqual:@"goal"]) {
            NSInteger min = [key isEqual:@"seconds"] ? 5 : 0;
            NSInteger max = [key isEqual:@"seconds"] ? 600 : 0;
            if ([key isEqual:@"goal"])
                for (NSDictionary *o in _scene[@"objects"])
                    if ([o[@"type"] isEqual:@"crystal"])
                        max++;
            if (n != trunc(n) || n < min || n > max) {
                [self status:[NSString stringWithFormat:@"%@ 값을 %ld~%ld 사이 정수로 입력하세요.",
                                                        field.accessibilityLabel, (long)min, (long)max]];
                return;
            }
        }
        values[key] = @(n);
    }
    if (!_current) {
        values[@"type"] = @"project";
        [_host send:values];
        return;
    }
    NSMutableDictionary *obj = [_current mutableCopy];
    for (NSString *key in @[ @"name", @"x", @"y", @"z", @"scale" ])
        obj[key] = values[key];
    NSArray *rotation = @[values[@"rx"],values[@"ry"],values[@"rz"]];
    NSArray *scale3 = @[values[@"sx"],values[@"sy"],values[@"sz"]];
    if ([rotation[0] doubleValue] || [rotation[1] doubleValue] || [rotation[2] doubleValue])
        obj[@"rotation"] = rotation;
    else
        [obj removeObjectForKey:@"rotation"];
    if ([scale3[0] doubleValue] != 1 || [scale3[1] doubleValue] != 1 || [scale3[2] doubleValue] != 1)
        obj[@"scale3"] = scale3;
    else
        [obj removeObjectForKey:@"scale3"];
    if ([values[@"parentId"] length])
        obj[@"parentId"] = values[@"parentId"];
    else
        [obj removeObjectForKey:@"parentId"];
    if ([values[@"color"] length])
        obj[@"color"] = values[@"color"];
    else
        [obj removeObjectForKey:@"color"];
    if (!values[@"kind"] || [values[@"kind"] isEqual:@"none"])
        [obj removeObjectForKey:@"body"];
    else
        obj[@"body"] = @{
            @"kind" : values[@"kind"],
            @"shape" : values[@"shape"],
            @"mass" : values[@"mass"],
            @"friction" : values[@"friction"],
            @"bounce" : values[@"bounce"]
        };
    [_host send:@{@"type" : @"update", @"object" : obj}];
}
- (NSPopUpButton *)popup:(NSArray *)labels keys:(NSArray *)keys value:(NSString *)value {
    NSPopUpButton *p = [[NSPopUpButton alloc] initWithFrame:NSZeroRect pullsDown:NO];
    for (NSUInteger i = 0; i < keys.count; i++) {
        [p addItemWithTitle:labels[i]];
        p.lastItem.representedObject = keys[i];
        if ([keys[i] isEqual:value])
            [p selectItem:p.lastItem];
    }
    return p;
}
- (void)preferences:(id)sender {
    if (_window.attachedSheet)
        return;
    NSAlert *alert = [NSAlert new];
    alert.messageText = @"스튜디오 설정";
    alert.informativeText =
        @"OpenAI Responses/Chat Completions와 Mistral JSON Schema Chat Completions를 사용할 수 있습니다. 키는 macOS 키체인에 공급자별로 저장되고, 요청과 해당 키는 표시한 주소로 전송됩니다. 공식 주소 외 사용자 지정 서버는 주소별 키 전송 허용이 필요하며 원격 서버는 HTTPS를 사용하세요. localhost HTTP는 개발용으로 허용됩니다. 전체 프로젝트 범위는 선택한 경우에만 전송하며 모델 정점·면과 PNG 원본은 제외합니다. 장면·규칙은 현재 레벨·공용 함수에 적용하고, Game UI는 프로젝트의 별도 대상으로 저장합니다.";
    NSPopUpButton *provider = [self popup:@[ @"로컬 명령", @"OpenAI", @"Mistral", @"Ollama" ]
                                     keys:@[ @"local", @"openai", @"mistral", @"ollama" ]
                                    value:VRString(_settings[@"provider"])];
    NSTextField *model = [NSTextField textFieldWithString:VRString(_settings[@"model"])];
    model.placeholderString = @"예: gpt-4.1-mini 또는 llama3.2";
    NSTextField *endpoint = [NSTextField textFieldWithString:VRString(_settings[@"endpoint"])];
    endpoint.placeholderString = @"http://localhost:11434";
    endpoint.delegate = self;
    NSString *savedAPIProtocol = VRString(_settings[@"apiProtocol"]);
    if (!savedAPIProtocol.length) savedAPIProtocol = @"responses";
    NSPopUpButton *apiProtocol = [self popup:@[ @"Responses API", @"Chat Completions API" ]
                                        keys:@[ @"responses", @"chat_completions" ]
                                       value:savedAPIProtocol];
    NSButton *endpointTrust = [NSButton checkboxWithTitle:@"이 주소로 공급자 API 키 전송 허용" target:self action:@selector(endpointTrustChanged:)];
    NSTextField *trustedEndpoint = [NSTextField textFieldWithString:VRString(_settings[@"trustedEndpoint"])];
    if (![trustedEndpoint.stringValue isEqualToString:endpoint.stringValue]) trustedEndpoint.stringValue = @"";
    endpointTrust.state = trustedEndpoint.stringValue.length ? NSControlStateValueOn : NSControlStateValueOff;
    NSPopUpButton *contextScope = [self popup:@[ @"현재 레벨 + 요약", @"전체 프로젝트" ]
                                         keys:@[ @"current", @"project" ]
                                        value:VRString(_settings[@"contextScope"]) ?: @"current"];
    contextScope.toolTip = @"전체 프로젝트를 선택하면 모든 레벨의 장면·규칙과 에셋 사용 위치를 추가로 보냅니다. ‘단계 나눠 검증’과 함께 쓰면 요청된 레벨을 여러 개 골라 변경할 수 있습니다. 추가 프로젝트 문맥은 512 KiB까지이며 모델 정점·면과 PNG 원본은 보내지 않습니다.";
    NSPopUpButton *agentMode = [self popup:@[ @"한 번에 변경", @"단계 나눠 검증" ]
                                       keys:@[ @"single", @"agent" ]
                                      value:[_settings[@"agentMode"] boolValue] ? @"agent" : @"single"];
    agentMode.toolTip = @"요청을 최대 4단계로 나누고 매 단계마다 임시 프로젝트에서 검증합니다. 전체 프로젝트 범위에서는 여러 레벨의 장면 변경과 요청한 공용 함수·Game UI 변경을 각각 미리 보고, 제작자가 승인하면 한 번에 저장해 한 번에 되돌릴 수 있습니다. 실제 플레이 검사는 포함하지 않으며 선택한 전송 범위의 문맥이 단계마다 전송되어 요청 횟수와 비용이 늘 수 있습니다.";
    NSSecureTextField *secret = [NSSecureTextField new];
    BOOL hasProviderKey = [_settings[@"hasKeys"][provider] boolValue] ||
                         ([_settings[@"provider"] isEqual:provider] && [_settings[@"hasKey"] boolValue]);
    secret.placeholderString = hasProviderKey ? @"기존 키를 유지하려면 비워 두세요" : @"새 공급자 API 키";
    NSButton *clear = [NSButton checkboxWithTitle:@"저장된 키 삭제" target:nil action:nil];
    NSPopUpButton *gpu = [self popup:@[ @"자동", @"Metal", @"OpenGL" ]
                                keys:@[ @"auto", @"metal", @"opengl" ]
                               value:_desiredBackend.lowercaseString];
    NSMutableArray *interactionCodes = [NSMutableArray array], *interactionLabels = [NSMutableArray array];
    for (char c = 'A'; c <= 'Z'; ++c) {
        if (c == 'W' || c == 'A' || c == 'S' || c == 'D' || c == 'R') continue;
        NSString *letter = [NSString stringWithFormat:@"%c", c];
        [interactionCodes addObject:[@"Key" stringByAppendingString:letter]];
        [interactionLabels addObject:letter];
    }
    for (char c = '0'; c <= '9'; ++c) {
        NSString *digit = [NSString stringWithFormat:@"%c", c];
        [interactionCodes addObject:[@"Digit" stringByAppendingString:digit]];
        [interactionLabels addObject:digit];
    }
    NSPopUpButton *interactionKey = [self popup:interactionLabels
                                            keys:interactionCodes
                                           value:VRString(_settings[@"interactionKey"]) ?: @"KeyE"];
    interactionKey.toolTip = @"플레이 중 상호작용에 사용할 키입니다. 숫자는 키보드 상단 줄과 숫자 키패드 모두 인식합니다. 이동·점프·재시작 키는 사용할 수 없습니다.";
    gpu.enabled = !_playing && !_viewport.hasRuntimeCatalog;
    gpu.toolTip = @"플레이와 메시 준비를 마친 뒤 그래픽 API를 바꿀 수 있습니다.";
    if (!gpu.enabled) alert.informativeText = [alert.informativeText stringByAppendingString:
        @"\n그래픽 API는 플레이와 메시 준비를 마친 뒤 바꿀 수 있습니다."];
    NSButton *test = [self button:@"저장된 연결 확인" action:@selector(testSettings:)];
    NSButton *probe = [self button:@"구조화 출력 시험 · 토큰 사용" action:@selector(probeSettings:)];
    probe.toolTip = @"저장된 AI 설정으로 짧은 시험 요청 하나를 보냅니다. 프로젝트·장면·편집 상태는 보내지 않으며 제공자 요금이 발생할 수 있습니다. 설정을 바꿨다면 저장 후 다시 열어 시험하세요.";
    NSStackView *connectionButtons = [NSStackView stackViewWithViews:@[ test, probe ]];
    connectionButtons.orientation = NSUserInterfaceLayoutOrientationHorizontal;
    connectionButtons.spacing = 8;
    _prefStatus = VRLabel(@"", 11, NSFontWeightRegular);
    _prefStatus.maximumNumberOfLines = 2;
    _prefStatus.lineBreakMode = NSLineBreakByWordWrapping;
    _prefControls = @{
        @"provider" : provider,
        @"model" : model,
        @"endpoint" : endpoint,
        @"apiProtocol" : apiProtocol,
        @"endpointTrust" : endpointTrust,
        @"trustedEndpoint" : trustedEndpoint,
        @"contextScope" : contextScope,
        @"agentMode" : agentMode,
        @"secret" : secret,
        @"clear" : clear,
        @"gpu" : gpu,
        @"interactionKey" : interactionKey,
        @"probe" : probe
    };
    provider.target = self;
    provider.action = @selector(providerChanged:);
    [self providerChanged:nil];
    NSGridView *grid = [NSGridView gridViewWithViews:@[
        @[ VRLabel(@"AI 제공자", 12, NSFontWeightMedium), provider ],
        @[ VRLabel(@"모델", 12, NSFontWeightMedium), model ],
        @[ VRLabel(@"서버 주소", 12, NSFontWeightMedium), endpoint ],
        @[ VRLabel(@"OpenAI 호환 API", 12, NSFontWeightMedium), apiProtocol ],
        @[ [NSGridCell emptyContentView], endpointTrust ],
        @[ VRLabel(@"AI 전송 범위", 12, NSFontWeightMedium), contextScope ],
        @[ VRLabel(@"AI 실행 방식", 12, NSFontWeightMedium), agentMode ],
        @[ VRLabel(@"API 키", 12, NSFontWeightMedium), secret ], @[ [NSGridCell emptyContentView], clear ],
        @[ VRLabel(@"플레이 상호작용 키", 12, NSFontWeightMedium), interactionKey ],
        @[ VRLabel(@"그래픽 API", 12, NSFontWeightMedium), gpu ], @[ [NSGridCell emptyContentView], connectionButtons ],
        @[ [NSGridCell emptyContentView], _prefStatus ]
    ]];
    grid.rowSpacing = 8;
    grid.columnSpacing = 12;
    grid.frame = NSMakeRect(0, 0, 415, 420);
    [grid columnAtIndex:1].xPlacement = NSGridCellPlacementFill;
    alert.accessoryView = grid;
    [alert addButtonWithTitle:@"저장"];
    [alert addButtonWithTitle:@"취소"];
    [alert beginSheetModalForWindow:_window
                  completionHandler:^(NSModalResponse r) {
                    if (r == NSAlertFirstButtonReturn)
                        [self->_host send:@{
                            @"type" : @"settings",
                            @"provider" : provider.selectedItem.representedObject,
                            @"model" : model.stringValue,
                            @"endpoint" : endpoint.stringValue,
                            @"apiProtocol" : apiProtocol.selectedItem.representedObject,
                            @"trustedEndpoint" : endpointTrust.state == NSControlStateValueOn ? endpoint.stringValue : @"",
                            @"contextScope" : contextScope.selectedItem.representedObject,
                            @"agentMode" : @([agentMode.selectedItem.representedObject isEqual:@"agent"]),
                            @"apiKey" : secret.stringValue,
                            @"clearKey" : @(clear.state == NSControlStateValueOn),
                            @"backend" : gpu.selectedItem.representedObject,
                            @"interactionKey" : interactionKey.selectedItem.representedObject
                        }];
                    secret.stringValue = @"";
                    self->_prefControls = nil;
                    self->_prefStatus = nil;
                  }];
}
- (void)providerChanged:(id)sender {
    NSString *provider = [(NSPopUpButton *)_prefControls[@"provider"] selectedItem].representedObject;
    BOOL openAI = [provider isEqual:@"openai"], mistral = [provider isEqual:@"mistral"];
    BOOL cloud = openAI || mistral, local = [provider isEqual:@"local"];
    NSTextField *model = _prefControls[@"model"], *endpoint = _prefControls[@"endpoint"],
                *secret = _prefControls[@"secret"], *trustedEndpoint = _prefControls[@"trustedEndpoint"];
    NSButton *endpointTrust = _prefControls[@"endpointTrust"];
    NSPopUpButton *contextScope = _prefControls[@"contextScope"];
    NSPopUpButton *apiProtocol = _prefControls[@"apiProtocol"];
    NSPopUpButton *agentMode = _prefControls[@"agentMode"];
    NSButton *clear = _prefControls[@"clear"];
    NSButton *probe = _prefControls[@"probe"];
    BOOL hasProviderKey = [_settings[@"hasKeys"][provider] boolValue] ||
                          ([_settings[@"provider"] isEqual:provider] && [_settings[@"hasKey"] boolValue]);
    model.enabled = !local;
    endpoint.enabled = !local;
    apiProtocol.enabled = openAI;
    contextScope.enabled = !local;
    agentMode.enabled = !local;
    secret.enabled = clear.enabled = cloud;
    secret.placeholderString = hasProviderKey ? @"기존 키를 유지하려면 비워 두세요" : @"새 공급자 API 키";
    endpointTrust.enabled = cloud && !VRIsDefaultKeyEndpoint(provider, endpoint.stringValue);
    endpointTrust.hidden = !cloud || VRIsDefaultKeyEndpoint(provider, endpoint.stringValue);
    probe.enabled = !local;
    if (sender) {
        BOOL same = [provider isEqual:_settings[@"provider"]];
        if (!same) {
            secret.stringValue = @"";
            clear.state = NSControlStateValueOff;
        }
        model.stringValue = same    ? VRString(_settings[@"model"])
                            : openAI ? @"gpt-4o-mini"
                            : mistral ? @"mistral-small-latest"
                            : local ? @""
                                     : @"qwen2.5:7b";
        endpoint.stringValue = same    ? VRString(_settings[@"endpoint"])
                               : openAI ? @"https://api.openai.com/v1"
                               : mistral ? @"https://api.mistral.ai/v1"
                               : local ? @""
                                       : @"http://127.0.0.1:11434";
        NSString *protocolValue = same && openAI ? VRString(_settings[@"apiProtocol"]) : @"";
        if (!protocolValue.length) protocolValue = @"responses";
        for (NSMenuItem *item in apiProtocol.itemArray) {
            if ([item.representedObject isEqual:protocolValue]) {
                [apiProtocol selectItem:item];
                break;
            }
        }
        NSString *savedTrust = same ? VRString(_settings[@"trustedEndpoint"]) : @"";
        trustedEndpoint.stringValue = [savedTrust isEqualToString:endpoint.stringValue] ? savedTrust : @"";
        endpointTrust.state = trustedEndpoint.stringValue.length ? NSControlStateValueOn : NSControlStateValueOff;
        endpointTrust.enabled = cloud && !VRIsDefaultKeyEndpoint(provider, endpoint.stringValue);
        endpointTrust.hidden = !cloud || VRIsDefaultKeyEndpoint(provider, endpoint.stringValue);
    }
    if (!cloud) {
        secret.stringValue = @"";
        clear.state = NSControlStateValueOff;
    }
}
- (void)help:(id)sender {
    [self send:@"help"];
}
- (void)licenses:(id)sender {
    [self send:@"licenses"];
}
- (void)document:(NSString *)title text:(NSString *)content {
    if (!_documentWindow) {
        _documentWindow =
            [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 670, 590)
                                        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
                                                  NSWindowStyleMaskResizable
                                          backing:NSBackingStoreBuffered
                                            defer:NO];
        _documentWindow.releasedWhenClosed = NO;
        [_documentWindow center];
        NSScrollView *sc = [NSScrollView new];
        sc.hasVerticalScroller = YES;
        VRFill(sc, _documentWindow.contentView, NSEdgeInsetsZero);
        NSTextView *text = [[NSTextView alloc] initWithFrame:NSMakeRect(0, 0, 650, 550)];
        text.editable = NO;
        text.selectable = YES;
        text.richText = NO;
        text.font = [NSFont systemFontOfSize:14];
        text.textContainerInset = NSMakeSize(18, 18);
        text.autoresizingMask = NSViewWidthSizable;
        text.verticallyResizable = YES;
        text.horizontallyResizable = NO;
        text.textContainer.widthTracksTextView = YES;
        sc.documentView = text;
    }
    NSScrollView *sc = _documentWindow.contentView.subviews.firstObject;
    NSTextView *text = (NSTextView *)sc.documentView;
    text.string = content;
    [text scrollRangeToVisible:NSMakeRange(0, 0)];
    _documentWindow.title = title;
    [_documentWindow makeKeyAndOrderFront:nil];
}
- (void)testSettings:(id)sender {
    [self send:@"testSettings"];
    [self status:@"저장된 연결을 확인하고 있습니다."];
}
- (void)probeSettings:(id)sender {
    [self send:@"probeSettings"];
    [self status:@"짧은 구조화 출력 시험을 보냅니다. 프로젝트 내용은 포함되지 않습니다."];
}
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)sender {
    return YES;
}
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender {
    if(_releaseEditor && ![_releaseEditor closeIfPermitted])return NSTerminateCancel;
    if(_gameUIDesigner && ![_gameUIDesigner closeIfPermitted])return NSTerminateCancel;
    if(_connectionFailed || _smoke)return NSTerminateNow;
    if(_projectGenerationsEditor){[_projectGenerationsEditor.window performClose:nil];if(_projectGenerationsEditor)return NSTerminateCancel;}
    if(!_terminating) {
        _terminating=YES;
        [_graphicsRecovery close];
        [_viewport closeRuntime];
        _viewport.inputChanged=nil;[_viewport clearKeys:YES];
        [_host finish:^{[NSApp replyToApplicationShouldTerminate:YES];}];
    }
    return NSTerminateLater;
}
- (void)windowWillClose:(NSNotification *)n {
    if(n.object==_window)[NSApp terminate:nil];
}
- (BOOL)windowShouldClose:(NSWindow *)sender {
    if(sender==_window && _releaseEditor && ![_releaseEditor closeIfPermitted])return NO;
    if(sender==_window && !_connectionFailed && _projectGenerationsEditor){[_projectGenerationsEditor.window performClose:nil];if(_projectGenerationsEditor)return NO;}
    return sender!=_window || !_gameUIDesigner || [_gameUIDesigner closeIfPermitted];
}
- (void)windowDidResignKey:(NSNotification *)n {
    [_viewport clearKeys:YES];
}
- (void)windowDidBecomeKey:(NSNotification *)n {
    [_viewport clearKeys:NO];
}
- (void)windowDidResize:(NSNotification *)notification {
    if (notification.object != _window || !_workspaceRightWidth || !_workspaceOutlinerHeight) return;
    NSSize size = _window.contentView.bounds.size;
    _workspaceRightWidth.constant = MIN(MAX(_workspaceRightWidth.constant, 247), MIN(560, size.width * .55));
    CGFloat dock = MAX(0, _dockHeight.constant);
    CGFloat maxOutliner = MAX(120, size.height - 150 - dock);
    _workspaceOutlinerHeight.constant = MIN(MAX(_workspaceOutlinerHeight.constant, 120), maxOutliner);
    CGFloat maxDock = MAX(80, size.height - 44 - 32 - 180);
    if (_dock == 1) {
        _workspaceConsoleDockHeight = MIN(MAX(_workspaceConsoleDockHeight, 80), maxDock);
        _dockHeight.constant = _workspaceConsoleDockHeight;
    } else if (_dock == 2) {
        BOOL levels = _assetSource.selectedSegment == 2;
        CGFloat drawerMinimum = _assetSource.selectedSegment != 0 ? 184 : 136;
        CGFloat *preferred = levels ? &_workspaceLevelsDockHeight : &_workspaceDrawerDockHeight;
        *preferred = MIN(MAX(*preferred, drawerMinimum), maxDock);
        _dockHeight.constant = MAX(*preferred, drawerMinimum);
        _drawerHeight.constant = _dockHeight.constant;
    }
    [_window.contentView layoutSubtreeIfNeeded];
}
- (void)smoke {
    if (!_viewport.backend) {
        fprintf(stdout, "{\"type\":\"smoke\",\"window\":true,\"drawn\":false}\n");
        fflush(stdout);
        exit(1);
    }
    NSString *backend = _viewport.backend;
    _viewport.probe = ^(BOOL passed) {
      printf("{\"type\":\"smoke\",\"backend\":\"%s\",\"window\":true,\"drawn\":%s}\n", backend.UTF8String,
             passed ? "true" : "false");
      fflush(stdout);
      exit(passed ? 0 : 1);
    };
    const float vertices[] = {-20, 0, -15, 1, 0, 0, 20, 0, -15, 1, 0, 0, 0, 0, 25, 1, 0, 0};
    NSData *tri = [NSData dataWithBytes:vertices length:sizeof(vertices)];
    [_viewport setParts:@[ @{@"id" : @"", @"bytes" : tri} ]];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 10 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
      fprintf(stderr, "Native viewport readback timed out.\n");
      exit(2);
    });
}
@end
