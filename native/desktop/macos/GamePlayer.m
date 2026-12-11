#import "GamePlayer.h"
#import "HostBridge.h"
#import "ConnectionFailure.h"
#import "Viewport.h"
#import "WorkspaceChrome.h"
#import "GraphicsRecovery.h"
#import "GamePlayerIcon.h"
#import "SavegameSlotsEditor.h"
#import "RuntimeAudio.h"
#import <AppKit/AppKit.h>

@interface GamePlayer ()
- (void)updateGameStatus:(NSDictionary *)status;
@end

@implementation GamePlayer {
    NSWindow *_window, *_licensesWindow;
    HostBridge *_host;
    VRSavegameSlotsEditor *_savegameSlotsEditor;
    VRViewport *_viewport;
    VRGraphicsRecovery *_graphicsRecovery;
    NSTextField *_title, *_level, *_score, *_status, *_controls;
    VRActionButton *_pause;
    NSString *_backend, *_activeLevel, *_message, *_gameResultMode;
    NSString *_savegameFrameAckRequestID, *_savegameFrameAckVisitEpoch;
    NSString *_checkpointSaveRequestID;
    NSNumber *_savegameFrameAckResourceRevision;
    NSDictionary *_scene, *_displayScene, *_savegameSlotsState;
    NSMutableArray<VRRuntimeAudioPlayback *> *_runtimeSounds;
    NSString *_audioVisitEpoch;
    uint64_t _lastAudioSequence;
    BOOL _audioPaused;
    BOOL _running, _manualPaused, _inactive, _smoke, _pixels, _frame, _finishing, _connectionFailed, _terminating, _recoveryHostReady;
}
- (instancetype)initWithBackend:(NSString *)backend {
    if ((self = [super init])) {
        _backend = backend;
        _host = [[HostBridge alloc] initWithRole:@"player"];
        _smoke = [NSProcessInfo.processInfo.arguments containsObject:@"--smoke-game"];
        _runtimeSounds = [NSMutableArray array];
    }
    return self;
}
- (void)menus {
    NSMenu *main = [NSMenu new];
    NSApp.mainMenu = main;
    NSMenuItem *app = [main addItemWithTitle:@"게임" action:nil keyEquivalent:@""];
    app.submenu = [[NSMenu alloc] initWithTitle:@"게임"];
    NSMenuItem *quit = [app.submenu addItemWithTitle:@"게임 종료" action:@selector(terminate:) keyEquivalent:@"q"];
    quit.target = NSApp;
    NSMenuItem *licenses = [app.submenu addItemWithTitle:@"오픈소스 라이선스…" action:@selector(licenses:) keyEquivalent:@""];
    licenses.target = self;
    NSMenuItem *game = [main addItemWithTitle:@"플레이" action:nil keyEquivalent:@""];
    game.submenu = [[NSMenu alloc] initWithTitle:@"플레이"];
    for (NSArray *entry in @[@[@"이어 하기", @"continueGame:", @""], @[@"새 게임", @"newGame:", @""], @[@"현재 지점 저장", @"saveCurrentCheckpoint:", @""], @[@"세이브 슬롯…", @"showSavegameSlots:", @""],
                             @[@"메뉴로 돌아가기", @"stopGame:", @""], @[@"다시 시작", @"restart:", @"r"],
                             @[@"일시 정지 / 계속", @"pause:", @"p"], @[@"전체 화면", @"fullscreen:", @"f"]]) {
        NSMenuItem *item = [game.submenu addItemWithTitle:entry[0] action:NSSelectorFromString(entry[1]) keyEquivalent:entry[2]];
        item.target = self;
    }
}
- (BOOL)validateMenuItem:(NSMenuItem *)item {
    if (_connectionFailed || _terminating) return NO;
    if (item.action == @selector(newGame:)) return !_running && !_savegameSlotsEditor;
    if (item.action == @selector(continueGame:))
        return !_running && !_savegameSlotsEditor && [_savegameSlotsState[@"savegameContinueAvailable"] boolValue];
    if (item.action == @selector(saveCurrentCheckpoint:))
        return _running && !_savegameSlotsEditor && !_checkpointSaveRequestID.length &&
            [_savegameSlotsState[@"projectSave"][@"saveEnabled"] boolValue];
    if (item.action == @selector(showSavegameSlots:))
        return _savegameSlotsEditor != nil || [_savegameSlotsState[@"projectSave"][@"saveEnabled"] boolValue];
    if (item.action == @selector(stopGame:)) return _running;
    return YES;
}
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    [self menus];
    // The separate GameUI executable must use the exported app's icon as well
    // as its Finder bundle. This is an authored resource, not an editor asset.
    NSString *iconPath=nil,*iconError=nil;BOOL iconRequested=NO;
    BOOL iconArgumentOK=VRGamePlayerIconArgument(NSProcessInfo.processInfo.arguments,&iconPath,&iconRequested,&iconError);
    NSData *iconData=iconArgumentOK&&iconRequested?VRGamePlayerIconData(iconPath,&iconError):nil;
    NSImage *gameIcon=iconData?[[NSImage alloc] initWithData:iconData]:nil;
    if(!iconArgumentOK||(iconRequested&&(!gameIcon||!gameIcon.isValid))){
        NSDictionary *failure=@{@"type":@"game-icon-error",@"message":iconError?:@"게임 아이콘 이미지를 읽을 수 없습니다."};
        NSData *json=[NSJSONSerialization dataWithJSONObject:failure options:0 error:nil];
        if(json){fwrite(json.bytes,1,json.length,stderr);fputc('\n',stderr);}exit(1);
    }
    if(!iconRequested){NSString *fallback=[NSBundle.mainBundle pathForResource:@"Game" ofType:@"icns"];if(fallback)gameIcon=[[NSImage alloc] initWithContentsOfFile:fallback];}
    if (gameIcon) NSApp.applicationIconImage = gameIcon;
    _window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 1120, 740)
                                        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
                                                  NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
                                          backing:NSBackingStoreBuffered defer:NO];
    _window.title = @"게임 준비 중";
    if (gameIcon) _window.miniwindowImage = gameIcon;
    _window.delegate = self;
    _window.contentMinSize = NSMakeSize(700, 420);
    _window.collectionBehavior = NSWindowCollectionBehaviorFullScreenPrimary;
    _window.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
    _window.backgroundColor = VRColor(0x171c22);
    [_window center];
    NSStackView *layout = VRStack(NSUserInterfaceLayoutOrientationVertical, 0);
    VRFill(layout, _window.contentView, NSEdgeInsetsZero);
    NSView *header = VRPanel(0x21272e), *footer = VRPanel(0x21272e);
    [header.heightAnchor constraintEqualToConstant:56].active = YES;
    [footer.heightAnchor constraintEqualToConstant:46].active = YES;
    NSStackView *bar = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 12);
    VRFill(bar, header, NSEdgeInsetsMake(7, 16, 7, 12));
    NSStackView *names = VRStack(NSUserInterfaceLayoutOrientationVertical, 2);
    names.alignment = NSLayoutAttributeLeading;
    _title = VRLabel(@"게임 준비 중", 15, NSFontWeightSemibold);
    _level = VRLabel(@"", 11, NSFontWeightRegular);
    _level.textColor = VRMuted();
    for (NSTextField *name in @[_title, _level]) {
        name.lineBreakMode = NSLineBreakByTruncatingTail;
        [name setContentCompressionResistancePriority:250 forOrientation:NSLayoutConstraintOrientationHorizontal];
        [names addArrangedSubview:name];
    }
    _score = VRLabel(@"", 13, NSFontWeightMedium);
    _score.textColor = VRColor(0xabdec0);
    _pause = [VRActionButton button:@"일시 정지" symbol:@"pause.fill" style:VRSubtleButton target:self action:@selector(pause:)];
    _pause.identifier = @"game-pause";
    _pause.toolTip = @"일시 정지 / 계속  Esc";
    VRActionButton *restart = [VRActionButton button:@"다시 시작" symbol:@"arrow.clockwise" style:VRSubtleButton target:self action:@selector(restart:)];
    restart.identifier = @"game-restart";
    restart.toolTip = @"시작 레벨에서 다시 시작  R";
    VRActionButton *full = [VRActionButton button:@"" symbol:@"arrow.up.left.and.arrow.down.right" style:VRSubtleButton target:self action:@selector(fullscreen:)];
    full.toolTip = @"전체 화면";
    [full setAccessibilityLabel:@"전체 화면"];
    for (NSView *v in @[names, VRSpacer(), _score, _pause, restart, full]) [bar addArrangedSubview:v];
    _viewport = [[VRViewport alloc] initWithFrame:NSZeroRect];
    _viewport.alphaValue = 0;
    [_viewport.heightAnchor constraintGreaterThanOrEqualToConstant:250].active = YES;
    _status = VRLabel(@"게임을 준비하고 있습니다.", 12, NSFontWeightMedium);
    _status.lineBreakMode = NSLineBreakByTruncatingTail;
    NSTextField *controls = _controls = VRLabel(@"WASD / 방향키 이동 · Space 점프 · E/화면 클릭 상호작용 · R 다시 시작 · Esc 일시 정지", 10, NSFontWeightRegular);
    controls.textColor = VRMuted();
    NSStackView *feedback = VRStack(NSUserInterfaceLayoutOrientationVertical, 3);
    feedback.alignment = NSLayoutAttributeLeading;
    VRFill(feedback, footer, NSEdgeInsetsMake(6, 16, 6, 16));
    [feedback addArrangedSubview:_status];
    [feedback addArrangedSubview:controls];
    for (NSView *v in @[header, _viewport, footer]) {
        [layout addArrangedSubview:v];
        VRFullWidth(v, layout);
    }
    __weak GamePlayer *weak = self;
    _viewport.inputChanged = ^(NSArray *keys, NSInteger jumps, NSInteger interacts, BOOL paused) {
        [weak input:keys jumps:jumps interacts:interacts paused:paused];
    };
    _viewport.runtimeUISend=^(NSDictionary *packet){GamePlayer *player=weak;if(player&&!player->_connectionFailed&&!player->_terminating)[player->_host send:packet];};
    _viewport.runtimeUIPresented=^(NSDictionary *frame){GamePlayer *player=weak;if(!player||!player->_running)return;
        [player acknowledgeSavegameFrameIfNeeded:frame];
        player->_viewport.alphaValue=1;
        NSDictionary *status=[frame[@"status"] isKindOfClass:NSDictionary.class]?frame[@"status"]:@{};
        [player updateGameStatus:status];
        [player updateRuntimeAudioPauseState:frame];
        NSString *failure=[frame[@"ui"][@"failure"] isKindOfClass:NSString.class]?frame[@"ui"][@"failure"]:@"";
        if(failure.length)player->_message=failure;
        [player showStatus];
    };
    if(_smoke)_viewport.runtimeUIProbe=^(BOOL passed,NSDictionary *frame){
        GamePlayer *player=weak;if(!player||!player->_running||player->_finishing||player->_connectionFailed||player->_terminating)return;
        if(!passed){fprintf(stderr,"native game UI smoke failed: no safe opaque-solid sample or GPU readback mismatch\n");exit(2);}
        player->_pixels=YES;player->_frame=YES;[player completeSmoke];
    };
    _viewport.replay = ^{ [weak restart:nil]; };
    _viewport.stop = ^{ [weak pause:nil]; };
    _viewport.runtimeFailed = ^(NSDictionary *token, NSString *message) {
        GamePlayer *player = weak;
        if (!player || player->_connectionFailed || player->_terminating) return;
        [player->_host runtimePreparedFor:token ok:NO message:message];
        if (player->_recoveryHostReady) [player->_graphicsRecovery didFail:message];
    };
    _graphicsRecovery = [[VRGraphicsRecovery alloc] initAutomatic:NO
        recover:^BOOL(NSString **error) {
            GamePlayer *player = weak;
            return player && [player->_viewport recoverBackend:error];
        }
        ready:^{
            GamePlayer *player = weak;
            if (player) [player->_host send:@{@"type":@"ready"}];
        }
        restart:^{ [weak restartPrepared]; }
        stop:^{
            GamePlayer *player = weak;
            if (player && player->_recoveryHostReady) [player->_host send:@{@"type":@"stop"}];
        }
        status:^(NSString *message) {
            GamePlayer *player = weak;
            if (player) {
                player->_message = [message stringByAppendingString:@" 다시 시작 또는 R로 복구를 시도하세요. 계속 실패하면 앱을 다시 실행하세요."];
                [player showStatus];
            }
        }
        schedule:nil];
    _viewport.graphicsFailed = ^(NSString *message) {
        GamePlayer *player = weak;
        if (player && player->_recoveryHostReady && !player->_connectionFailed && !player->_terminating)
            [player->_graphicsRecovery didFail:message];
    };
    [_window makeKeyAndOrderFront:nil];
    [_window makeFirstResponder:_viewport];
    [NSApp activateIgnoringOtherApps:YES];
    NSString *error = nil;
    if (![_viewport useBackend:_backend error:&error] && ![_viewport useBackend:@"auto" error:&error]) {
        _status.stringValue = error ?: @"그래픽 장치를 시작할 수 없습니다.";
        if (_smoke) exit(2);
    }
    [_host start:^(NSDictionary *packet) { [weak receive:packet]; }
          closed:^{
        GamePlayer *player = weak;
        if (player) { [player stopRuntimeAudioSession]; [player->_graphicsRecovery close]; [player->_viewport closeRuntime]; }
        if (player && !player->_finishing && !player->_connectionFailed) {
            if (player->_smoke) exit(2);
            player->_running = NO;
            player->_pause.enabled = NO;
            player->_status.stringValue = @"게임 실행 연결이 종료되었습니다. 창을 닫고 게임을 다시 실행하세요.";
        }
    }];
    [_host send:@{@"type":@"ready"}];
    _recoveryHostReady = YES;
    if (!_viewport.backend) [_viewport recordBackendFailure:error requestedBackend:_backend];
    if (_viewport.needsBackendRecovery) [_graphicsRecovery didFail:error ?: @"그래픽 장치를 시작하지 못했습니다."];
    if (_smoke) dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 25 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
        if (!self->_finishing) { fprintf(stderr, "native game timed out\n"); exit(2); }
    });
}
- (void)showStatus {
    if(_connectionFailed)return;
    BOOL ui=_viewport.hasRuntimeUI;BOOL paused=ui?[_viewport.runtimeUIPhase isEqual:@"paused"]:_manualPaused;
    _score.hidden=ui&&!_gameResultMode.length;_controls.hidden=ui;
    _pause.title = paused ? @"계속" : @"일시 정지";
    _pause.symbol = paused ? @"play.fill" : @"pause.fill";
    _pause.enabled = _running&&(!ui||[_viewport.runtimeUIPhase isEqual:@"playing"]||paused);
    _status.stringValue = _graphicsRecovery.faulted ? (_message ?: @"다시 시작을 눌러 그래픽 장치를 복구하세요.") :
        !ui&&paused ? @"일시 정지 · Esc 또는 계속을 눌러 플레이하세요." :
        !ui&&_inactive && _running ? @"일시 정지 · 게임 창으로 돌아오면 계속됩니다." : _message ?: @"";
}
- (void)updateGameStatus:(NSDictionary *)status {
    NSString *mode=VRString(status[@"mode"]);
    BOOL won=[mode isEqual:@"won"],lost=[mode isEqual:@"lost"],terminal=won||lost;
    _gameResultMode=terminal?mode:@"";
    if(terminal){
        _score.stringValue=won?@"목표 달성":@"다시 도전";
        _score.textColor=won?VRColor(0xabdec0):VRColor(0xffb3a7);
        _score.hidden=NO;
    }else{
        _score.hidden=_viewport.hasRuntimeUI;
        _score.textColor=VRColor(0xabdec0);
        if([_scene[@"rules"][@"mode"] isEqual:@"custom"])_score.stringValue=@"";
        else if([status[@"remaining"] isKindOfClass:NSNumber.class])_score.stringValue=[NSString stringWithFormat:@"남은 시간 %@초",status[@"remaining"]];
        else _score.stringValue=[NSString stringWithFormat:@"수정 %@ / %@",status[@"collected"],status[@"goal"]];
    }
    _message=VRString(status[@"message"]);
}
- (void)armRuntimeSmokeProbe {
    if (!_smoke || _pixels || _viewport.probe) return;
    _viewport.probeScene = YES;
    __weak GamePlayer *weak = self;
    _viewport.probe = ^(BOOL passed) {
        if (!passed) { fprintf(stderr, "native game GPU did not render the runtime catalog\n"); exit(2); }
        GamePlayer *player = weak;
        if (!player) return;
        player->_pixels = YES; [player completeSmoke];
    };
}
- (void)input:(NSArray *)keys jumps:(NSInteger)jumps interacts:(NSInteger)interacts paused:(BOOL)paused {
    if (!_running) return;
    BOOL frozen = paused || (!_viewport.hasRuntimeUI&&_manualPaused) || _inactive;
    [_host send:@{@"type":@"input", @"keys":frozen ? @[] : keys, @"jump":@(jumps), @"interact":@(interacts), @"paused":@(frozen)}];
}
- (void)stopRuntimeAudioPlayback {
    for (VRRuntimeAudioPlayback *sound in _runtimeSounds) [sound stop];
    [_runtimeSounds removeAllObjects];
}
- (void)stopRuntimeAudioSession {
    [self stopRuntimeAudioPlayback];
    _audioVisitEpoch=nil;_lastAudioSequence=0;_audioPaused=NO;
}
- (void)updateRuntimeAudioPauseState:(NSDictionary *)frame {
    NSString *phase=frame[@"ui"][@"phase"];
    BOOL paused=_manualPaused||_inactive||[phase isEqual:@"paused"]||(_viewport.hasRuntimeUI&&[_viewport.runtimeUIPhase isEqual:@"paused"]);
    if(_audioPaused==paused)return;
    _audioPaused=paused;
    for(VRRuntimeAudioPlayback *sound in _runtimeSounds) { if(paused)[sound pause];else [sound resume]; }
}
- (NSDictionary *)runtimeAudioAsset:(NSString *)assetID {
    for(NSDictionary *asset in _scene[@"assets"])
        if([asset[@"id"] isEqual:assetID]&&[asset[@"kind"] isEqual:@"audio"])return asset;
    return nil;
}
- (void)consumeRuntimeAudioEvents:(NSArray *)events frame:(NSDictionary *)frame {
    NSString *epoch=frame[@"visitEpoch"];
    if([epoch isKindOfClass:NSString.class]&&epoch.length&&![_audioVisitEpoch isEqual:epoch]){
        [self stopRuntimeAudioSession];_audioVisitEpoch=epoch;
    }
    for(NSInteger i=(NSInteger)_runtimeSounds.count-1;i>=0;i--)if(![_runtimeSounds[(NSUInteger)i] isPlaying])[_runtimeSounds removeObjectAtIndex:(NSUInteger)i];
    for(NSDictionary *event in events){
        uint64_t sequence=[event[@"seq"] unsignedLongLongValue];
        if(sequence<=_lastAudioSequence)continue;
        _lastAudioSequence=sequence;
        if([event[@"type"] isEqual:@"stop"]){[self stopRuntimeAudioPlayback];continue;}
        if(![event[@"type"] isEqual:@"play"])continue;
        NSDictionary *asset=[self runtimeAudioAsset:event[@"assetId"]];
        NSString *encoded=[asset[@"audioWav"] isKindOfClass:NSString.class]?asset[@"audioWav"]:@"";
        NSData *data=encoded.length<=((8*1024*1024+2)/3)*4?[[NSData alloc] initWithBase64EncodedString:encoded options:0]:nil;
        if(!data.length||data.length>8*1024*1024)continue;
        while(_runtimeSounds.count>=8){[_runtimeSounds.firstObject stop];[_runtimeSounds removeObjectAtIndex:0];}
        VRRuntimeAudioPlayback *sound=[[VRRuntimeAudioPlayback alloc] initWithWAVData:data looping:[event[@"loop"] boolValue]];
        if(!sound||![sound start]){[sound stop];continue;}
        [_runtimeSounds addObject:sound];
        if(_audioPaused||_manualPaused||_inactive||[frame[@"ui"][@"phase"] isEqual:@"paused"])[sound pause];
    }
    if(![frame[@"status"][@"mode"] isEqual:@"play"])[self stopRuntimeAudioPlayback];
    [self updateRuntimeAudioPauseState:frame];
}
- (void)continueGame:(id)sender {
    if (_running || _connectionFailed || _terminating || _savegameSlotsEditor ||
        ![_savegameSlotsState[@"savegameContinueAvailable"] boolValue]) return;
    [_host send:@{@"type":@"continueGame"}];
}
- (void)saveCurrentCheckpoint:(id)sender {
    if (!_running || _connectionFailed || _terminating || _savegameSlotsEditor || _checkpointSaveRequestID.length ||
        ![_savegameSlotsState[@"projectSave"][@"saveEnabled"] boolValue]) return;
    _checkpointSaveRequestID=[@"checkpoint_" stringByAppendingString:NSUUID.UUID.UUIDString];
    [_host send:@{@"type":@"checkpointSave", @"saveRequestId":_checkpointSaveRequestID}];
}
- (void)newGame:(id)sender { if (!_running && !_connectionFailed && !_terminating) [_host send:@{@"type":@"newGame"}]; }
- (void)stopGame:(id)sender {
    if (!_running || _connectionFailed || _terminating) return;
    _savegameFrameAckRequestID=nil;_savegameFrameAckVisitEpoch=nil;_savegameFrameAckResourceRevision=nil;
    [_host send:@{@"type":@"stop"}];
}
- (void)showSavegameSlots:(id)sender {
    if (_savegameSlotsEditor) { [_savegameSlotsEditor showWindow:nil]; return; }
    if (![_savegameSlotsState[@"projectSave"][@"saveEnabled"] boolValue]) return;
    __weak GamePlayer *weak=self;
    VRSavegameSlotsEditor *editor=[[VRSavegameSlotsEditor alloc] initWithState:_savegameSlotsState];
    editor.sendCommand=^NSString *(NSDictionary *command){GamePlayer *player=weak;if(!player||player->_connectionFailed||player->_terminating)return @"게임 호스트 연결이 없습니다.";[player->_host send:command];return nil;};
    editor.closed=^{GamePlayer *player=weak;if(player)player->_savegameSlotsEditor=nil;};
    _savegameSlotsEditor=editor;[editor showWindow:nil];[editor start];
}
- (void)acknowledgeSavegameFrameIfNeeded:(NSDictionary *)frame {
    if (!_savegameFrameAckRequestID.length || ![_savegameFrameAckVisitEpoch isEqual:frame[@"visitEpoch"]] ||
        ![_savegameFrameAckResourceRevision isEqual:frame[@"resourceRevision"]]) return;
    [_host send:@{@"type":@"runtimeFrameAccepted", @"saveRequestId":_savegameFrameAckRequestID,
                  @"visitEpoch":_savegameFrameAckVisitEpoch, @"resourceRevision":_savegameFrameAckResourceRevision}];
    _savegameFrameAckRequestID=nil;_savegameFrameAckVisitEpoch=nil;_savegameFrameAckResourceRevision=nil;
}
- (void)pause:(id)sender {
    if (!_running) return;
    if(_viewport.hasRuntimeUI){[_viewport runtimeUIIntent:[_viewport.runtimeUIPhase isEqual:@"paused"]?@"resume":@"pause"];return;}
    _manualPaused = !_manualPaused;
    [self updateRuntimeAudioPauseState:nil];
    [_viewport clearKeys:_manualPaused || _inactive];
    [self showStatus];
    [_window makeFirstResponder:_viewport];
}
- (void)restart:(id)sender {
    if(_connectionFailed)return;
    _gameResultMode=@"";
    _score.stringValue=@"";
    [self showStatus];
    if(_viewport.hasRuntimeUI&&!_graphicsRecovery.faulted){[_viewport runtimeUIIntent:@"restart"];return;}
    [_graphicsRecovery requestRestart];
}
- (void)restartPrepared {
    if (_connectionFailed || _terminating) return;
    _manualPaused = NO;
    _gameResultMode=@"";
    _score.stringValue=@"";
    _message = @"게임을 다시 시작합니다.";
    [_viewport resetInputCounters];
    if (_viewport.hasRuntimeCatalog) [_viewport invalidateRuntime];
    else {
        _viewport.alphaValue = 0;
        [_viewport setScene:_displayScene ?: _scene playing:NO];
        [_viewport setScene:_displayScene ?: _scene playing:YES];
    }
    [_host send:@{@"type":@"playGame"}];
    [self showStatus];
    [_window makeFirstResponder:_viewport];
}
- (void)fullscreen:(id)sender { [_window toggleFullScreen:sender]; }
- (void)licenses:(id)sender { [_host send:@{@"type":@"licenses"}]; }
- (void)showLicenses:(NSString *)text {
    if (!_licensesWindow) {
        _licensesWindow = [[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,680,520)
                                                     styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskResizable
                                                       backing:NSBackingStoreBuffered defer:NO];
        _licensesWindow.releasedWhenClosed = NO;
        _licensesWindow.title = @"오픈소스 라이선스";
        NSScrollView *scroll = [[NSScrollView alloc] initWithFrame:_licensesWindow.contentView.bounds];
        scroll.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
        scroll.hasVerticalScroller = YES;
        NSTextView *body = [[NSTextView alloc] initWithFrame:scroll.bounds];
        body.editable = NO;
        body.font = [NSFont monospacedSystemFontOfSize:11 weight:NSFontWeightRegular];
        body.textContainerInset = NSMakeSize(12,12);
        body.autoresizingMask = NSViewWidthSizable;
        body.textContainer.widthTracksTextView = YES;
        scroll.documentView = body;
        [_licensesWindow.contentView addSubview:scroll];
        [_licensesWindow center];
    }
    NSScrollView *scroll = _licensesWindow.contentView.subviews.firstObject;
    ((NSTextView *)scroll.documentView).string = text;
    [_licensesWindow makeKeyAndOrderFront:nil];
}
- (void)receive:(NSDictionary *)packet {
    if(_connectionFailed || _terminating)return;
    NSString *type = packet[@"type"];
    if([type isEqual:@"connectionError"]) {
        _checkpointSaveRequestID=nil;
        if (_savegameSlotsEditor) [_savegameSlotsEditor receive:packet];
        _connectionFailed=YES;_running=NO;_pause.enabled=NO;
        [self stopRuntimeAudioSession];
        [_graphicsRecovery close];
        [_viewport closeRuntime];
        _viewport.inputChanged=nil;_viewport.replay=nil;_viewport.stop=nil;_viewport.runtimeUISend=nil;_viewport.runtimeUIPresented=nil;_viewport.runtimeUIProbe=nil;
        [_viewport clearKeys:YES];
        NSString *message=VRString(packet[@"message"]);
        _status.stringValue=message;
        fprintf(stderr,"native game connection failed: %s\n",message.UTF8String);
        if(_smoke)exit(2);
        VRShowConnectionFailure(_window,message);
        return;
    }
    if (_savegameSlotsEditor) [_savegameSlotsEditor receive:packet];
    if ([type isEqual:@"runtimePrepare"]) {
        _savegameFrameAckRequestID=nil;_savegameFrameAckVisitEpoch=nil;_savegameFrameAckResourceRevision=nil;
        __weak GamePlayer *weak = self;
        [_viewport prepareRuntime:packet completion:^(BOOL ok, NSString *message) {
            GamePlayer *player = weak;
            if (!player || player->_connectionFailed || player->_terminating) return;
            [player->_host runtimePreparedFor:packet ok:ok message:message uiViewport:ok?player->_viewport.runtimeUIViewport:nil];
            if(ok&&player->_viewport.hasRuntimeUI){player->_message=@"";[player showStatus];}
            if (!ok) {
                if (player->_viewport.needsBackendRecovery) [player->_graphicsRecovery didFail:message];
                else { player->_message = message; [player showStatus]; }
            }
        }];
        return;
    }
    if([type isEqual:@"runtimeUIAck"]){NSString *error=nil;if(![_viewport runtimeUIAck:packet error:&error])[_host rejectMessage:error];else [self showStatus];return;}
    if ([type isEqual:@"runtimeCancel"]) {
        _savegameFrameAckRequestID=nil;_savegameFrameAckVisitEpoch=nil;_savegameFrameAckResourceRevision=nil;
        NSString *error = nil;
        if (![_viewport cancelRuntime:packet error:&error]) [_host rejectMessage:error];
        return;
    }
    if ([type isEqual:@"state"]) {
        _savegameSlotsState=packet;
        NSDictionary *receipt=packet[@"savegameSlotReceipt"];
        if([receipt[@"requestId"] isEqual:_checkpointSaveRequestID])_checkpointSaveRequestID=nil;
        NSDictionary *scene = packet[@"scene"];
        _scene = scene;
        _displayScene = scene;
        if ([packet[@"transforms"] isKindOfClass:NSArray.class]) {
            NSMutableDictionary *display = [scene mutableCopy];
            display[@"transforms"] = packet[@"transforms"];
            _displayScene = display;
        }
        NSString *previousLevel=_activeLevel;
        NSString *level = VRString(packet[@"activeLevelId"]);
        if (_activeLevel.length && ![_activeLevel isEqual:level] && !_viewport.hasRuntimeCatalog) {
            _viewport.alphaValue = 0;
            [_viewport applyFrame:@{}];
            [_viewport setParts:@[]];
        }
        _activeLevel = level;
        BOOL wasRunning = _running;
        _running = [packet[@"playing"] boolValue];
        if(wasRunning&&(!_running||![previousLevel isEqual:level]))[self stopRuntimeAudioSession];
        if (!_running) [_viewport invalidateRuntime];
        _graphicsRecovery.playing = _running;
        _title.stringValue = VRString(packet[@"projectName"]);
        _window.title = _title.stringValue;
        _level.stringValue = VRString(scene[@"name"]);
        if (!_graphicsRecovery.faulted) _message = VRString(packet[@"message"]);
        // A game always uses the follow camera, including loading and recovery.
        [_viewport setScene:_displayScene playing:YES];
        if (!wasRunning && _running && ((!_viewport.hasRuntimeUI&&_manualPaused) || _inactive)) [_viewport clearKeys:YES];
        [self showStatus];
        return;
    }
    if ([type isEqual:@"mesh"]) {
        if (_smoke && !_pixels) {
            _viewport.probeScene = YES;
            __weak GamePlayer *weak = self;
            _viewport.probe = ^(BOOL passed) {
                if (!passed) { fprintf(stderr, "native game GPU did not render the scene\n"); exit(2); }
                GamePlayer *player = weak;
                if (!player) return;
                player->_pixels = YES;
                [player completeSmoke];
            };
        }
        __weak GamePlayer *weak = self;
        [_viewport installLegacyParts:packet[@"parts"] completion:^(BOOL ok, NSString *message) {
            GamePlayer *player = weak;
            if (player && !ok) {
                if (player->_viewport.needsBackendRecovery) [player->_graphicsRecovery didFail:message];
                else [player->_host rejectMessage:message];
            }
        }];
        return;
    }
    if ([type isEqual:@"frame"] && _running && !_graphicsRecovery.faulted) {
        NSDictionary *frame = packet[@"frame"], *status = frame[@"status"];
        if([frame[@"audioEvents"] isKindOfClass:NSArray.class])[self consumeRuntimeAudioEvents:frame[@"audioEvents"] frame:frame];
        NSString *saveRequestID=packet[@"saveRequestId"];
        if([saveRequestID isKindOfClass:NSString.class]&&saveRequestID.length&&[frame[@"visitEpoch"] isKindOfClass:NSString.class]&&[frame[@"resourceRevision"] isKindOfClass:NSNumber.class]){
            _savegameFrameAckRequestID=saveRequestID;_savegameFrameAckVisitEpoch=frame[@"visitEpoch"];_savegameFrameAckResourceRevision=frame[@"resourceRevision"];
        }
        BOOL runtime = _viewport.hasRuntimeCatalog || frame[@"visitEpoch"] || frame[@"registry"];
        if (runtime) {
            NSString *error = nil;
            NSInteger applied = [_viewport applyRuntimeFrame:frame error:&error];
            if (applied < 0) {
                _savegameFrameAckRequestID=nil;_savegameFrameAckVisitEpoch=nil;_savegameFrameAckResourceRevision=nil;
                NSDictionary *token = _viewport.runtimeToken;
                [_viewport invalidateRuntime];
                [_host runtimePreparedFor:token ok:NO message:error];
            }
            if (applied <= 0) return;
            if (!_viewport.hasRuntimeUI) [self acknowledgeSavegameFrameIfNeeded:frame];
            [self armRuntimeSmokeProbe];
        } else [_viewport applyFrame:frame];
        _viewport.alphaValue = 1;
        [self updateGameStatus:status];
        [self showStatus];
        _frame = runtime || [frame[@"poses"] count] > 0;
        [self completeSmoke];
        return;
    }
    if ([type isEqual:@"notice"] && [packet[@"saveRequestId"] isEqual:_checkpointSaveRequestID] && [packet[@"pending"] isKindOfClass:NSNumber.class] && ![packet[@"pending"] boolValue])
        _checkpointSaveRequestID=nil;
    if ([type isEqual:@"notice"] && !_graphicsRecovery.faulted) {
        _message = VRString(packet[@"message"]);
        [self showStatus];
    }
    if ([type isEqual:@"document"]) [self showLicenses:VRString(packet[@"text"])];
}
- (void)completeSmoke {
    if (!_smoke || !_pixels || !_frame || _finishing) return;
    _finishing = YES;
    fprintf(stderr, "native game passed: %s, level %s, GPU pixels and live frame\n", _viewport.backend.UTF8String, _activeLevel.UTF8String);
    if(_viewport.hasRuntimeUI)fprintf(stderr,"UI smoke scope: authored opaque solid readback and same displayed world/UI pair; text/image appearance not verified\n");
    [_host send:@{@"type":@"quit"}];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, NSEC_PER_SEC / 10), dispatch_get_main_queue(), ^{ [NSApp terminate:nil]; });
}
- (void)windowDidResignKey:(NSNotification *)note {
    _inactive = YES;
    [self updateRuntimeAudioPauseState:nil];
    [_viewport clearKeys:YES];
    [self showStatus];
}
- (void)windowDidBecomeKey:(NSNotification *)note {
    _inactive = NO;
    [self updateRuntimeAudioPauseState:nil];
    [_viewport clearKeys:!_viewport.hasRuntimeUI&&_manualPaused];
    [self showStatus];
}
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)sender { return YES; }
- (void)windowWillClose:(NSNotification *)note {
    if (note.object == _window) [NSApp terminate:nil];
}
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender {
    if(_connectionFailed || _smoke)return NSTerminateNow;
    if(_savegameSlotsEditor){[_savegameSlotsEditor.window performClose:nil];if(_savegameSlotsEditor)return NSTerminateCancel;}
    if(!_terminating) {
        _terminating=YES;_finishing=YES;
        [self stopRuntimeAudioSession];
        [_graphicsRecovery close];
        [_viewport closeRuntime];
        _viewport.runtimeUIProbe=nil;_viewport.inputChanged=nil;[_viewport clearKeys:YES];
        [_host finish:^{[NSApp replyToApplicationShouldTerminate:YES];}];
    }
    return NSTerminateLater;
}
@end
