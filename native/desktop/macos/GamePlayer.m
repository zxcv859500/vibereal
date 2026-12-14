#import "GamePlayer.h"
#import "HostBridge.h"
#import "ConnectionFailure.h"
#import "Viewport.h"
#import "WorkspaceChrome.h"
#import "GraphicsRecovery.h"
#import "GamePlayerIcon.h"
#import "SavegameSlotsEditor.h"
#import "RuntimeAudio.h"
#import "../shared/player_window_settings.hpp"
#import "../shared/player_graphics_quality.hpp"
#import <AppKit/AppKit.h>
#import <CoreFoundation/CoreFoundation.h>
#import <math.h>
#import <string.h>

static NSString *VRInteractionKeyLabel(NSString *code) {
    if ([code hasPrefix:@"Key"] && code.length == 4) {
        unichar key = [code characterAtIndex:3];
        if ((key >= 'A' && key <= 'Z') && !strchr("WASDR", (int)key))
            return [NSString stringWithFormat:@"%C", key];
    }
    if ([code hasPrefix:@"Digit"] && code.length == 6) {
        unichar digit = [code characterAtIndex:5];
        if (digit >= '0' && digit <= '9')
            return [NSString stringWithFormat:@"%C", digit];
    }
    return @"E";
}

@interface GamePlayer ()
- (void)updateGameStatus:(NSDictionary *)status;
- (void)applyWindowPreset:(uint32_t)preset;
- (void)applyWindowMode:(uint32_t)mode;
- (void)persistWindowPreset;
- (void)persistWindowMode;
- (NSString *)windowPreferenceKeyForState:(NSDictionary *)state;
- (void)configureWindowPreferencesForState:(NSDictionary *)state;
- (void)showWindowSettings:(id)sender;
- (void)applyWindowSettings:(id)sender;
@end

@implementation GamePlayer {
    NSWindow *_window, *_licensesWindow, *_audioSettingsWindow, *_windowSettingsWindow;
    HostBridge *_host;
    VRSavegameSlotsEditor *_savegameSlotsEditor;
    VRViewport *_viewport;
    VRGraphicsRecovery *_graphicsRecovery;
    NSTextField *_title, *_level, *_score, *_status, *_controls;
    NSTextField *_audioMusicValue, *_audioEffectsValue;
    NSSlider *_audioMusicSlider, *_audioEffectsSlider;
    NSPopUpButton *_windowSizePopup;
    VRActionButton *_pause;
    NSString *_backend, *_activeLevel, *_message, *_gameResultMode;
    NSString *_savegameFrameAckRequestID, *_savegameFrameAckVisitEpoch;
    NSString *_checkpointSaveRequestID;
    NSNumber *_savegameFrameAckResourceRevision;
    NSDictionary *_scene, *_displayScene, *_savegameSlotsState;
    NSMutableArray<NSMutableDictionary *> *_runtimeSounds;
    NSDictionary *_lastAudioFrame;
    NSString *_audioSettingsKey;
    NSString *_windowSettingsKey;
    NSString *_windowSettingsDialogKey;
    uint32_t _windowPreset;
    uint32_t _creatorWindowPreset,_windowMode,_creatorWindowMode;
    uint32_t _creatorGraphicsQuality;
    NSInteger _musicVolume, _effectsVolume;
    NSString *_audioVisitEpoch;
    uint64_t _lastAudioSequence;
    BOOL _audioPaused,_applyingWindowMode;
    BOOL _running, _manualPaused, _inactive, _smoke, _pixels, _frame, _finishing, _connectionFailed, _terminating, _recoveryHostReady;
}
- (instancetype)initWithBackend:(NSString *)backend {
    if ((self = [super init])) {
        _backend = backend;
        _host = [[HostBridge alloc] initWithRole:@"player"];
        _smoke = [NSProcessInfo.processInfo.arguments containsObject:@"--smoke-game"];
        _runtimeSounds = [NSMutableArray array];
        _musicVolume = _effectsVolume = 100;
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
                             @[@"소리 설정…", @"showAudioSettings:", @""],
                             @[@"창 크기 설정…", @"showWindowSettings:", @""],
                             @[@"메뉴로 돌아가기", @"stopGame:", @""], @[@"다시 시작", @"restart:", @"r"],
                             @[@"일시 정지 / 계속", @"pause:", @"p"], @[@"전체 화면", @"fullscreen:", @"f"]]) {
        NSMenuItem *item = [game.submenu addItemWithTitle:entry[0] action:NSSelectorFromString(entry[1]) keyEquivalent:entry[2]];
        item.target = self;
    }
}
- (BOOL)validateMenuItem:(NSMenuItem *)item {
    if (_connectionFailed || _terminating) return NO;
    if (item.action == @selector(showWindowSettings:)) return _windowSettingsKey.length > 0;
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
    id creatorPreset=NSBundle.mainBundle.infoDictionary[@"ViberealDefaultWindowPreset"];
    if([creatorPreset isKindOfClass:NSNumber.class]&&CFGetTypeID((__bridge CFTypeRef)creatorPreset)!=CFBooleanGetTypeID()&&
       !CFNumberIsFloatType((__bridge CFNumberRef)creatorPreset)&&[creatorPreset longLongValue]>=0&&[creatorPreset longLongValue]<VRPlayerWindowPresetCount)
        _creatorWindowPreset=(uint32_t)[creatorPreset longLongValue];
    id creatorMode=NSBundle.mainBundle.infoDictionary[@"ViberealDefaultWindowMode"];
    if([creatorMode isKindOfClass:NSNumber.class]&&CFGetTypeID((__bridge CFTypeRef)creatorMode)!=CFBooleanGetTypeID()&&
       !CFNumberIsFloatType((__bridge CFNumberRef)creatorMode)&&[creatorMode longLongValue]>=0&&[creatorMode longLongValue]<VRPlayerWindowModeCount)
        _creatorWindowMode=(uint32_t)[creatorMode longLongValue];
    id creatorQuality=NSBundle.mainBundle.infoDictionary[@"ViberealDefaultGraphicsQuality"];
    if([creatorQuality isKindOfClass:NSNumber.class]&&CFGetTypeID((__bridge CFTypeRef)creatorQuality)!=CFBooleanGetTypeID()&&
       !CFNumberIsFloatType((__bridge CFNumberRef)creatorQuality)&&[creatorQuality longLongValue]>=0&&[creatorQuality longLongValue]<VRPlayerGraphicsQualityCount)
        _creatorGraphicsQuality=(uint32_t)[creatorQuality longLongValue];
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
    id creatorInteractionKey=NSBundle.mainBundle.infoDictionary[@"ViberealDefaultInteractionKey"];
    NSString *interactionCode=[creatorInteractionKey isKindOfClass:NSString.class]?creatorInteractionKey:@"KeyE";
    _viewport.interactionKey=interactionCode;
    _viewport.alphaValue = 0;
    [_viewport.heightAnchor constraintGreaterThanOrEqualToConstant:250].active = YES;
    _status = VRLabel(@"게임을 준비하고 있습니다.", 12, NSFontWeightMedium);
    _status.lineBreakMode = NSLineBreakByTruncatingTail;
    NSString *interactionLabel=VRInteractionKeyLabel(interactionCode);
    NSTextField *controls = _controls = VRLabel([NSString stringWithFormat:@"WASD / 방향키 이동 · Space 점프 · %@/화면 클릭 상호작용 · R 다시 시작 · Esc 일시 정지", interactionLabel], 10, NSFontWeightRegular);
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
    [_viewport setRequestedGraphicsQuality:_creatorGraphicsQuality];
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
    for (NSDictionary *voice in _runtimeSounds) {
        VRRuntimeAudioPlayback *playback = voice[@"playback"];
        [playback stop];
    }
    [_runtimeSounds removeAllObjects];
}
- (void)stopRuntimeAudioSession {
    [self stopRuntimeAudioPlayback];
    _audioVisitEpoch=nil;_lastAudioSequence=0;_audioPaused=NO;_lastAudioFrame=nil;
}
- (void)updateRuntimeAudioPauseState:(NSDictionary *)frame {
    NSString *phase=frame[@"ui"][@"phase"];
    BOOL paused=_manualPaused||_inactive||[phase isEqual:@"paused"]||(_viewport.hasRuntimeUI&&[_viewport.runtimeUIPhase isEqual:@"paused"]);
    if(_audioPaused==paused)return;
    _audioPaused=paused;
    for(NSDictionary *voice in _runtimeSounds) { VRRuntimeAudioPlayback *sound=voice[@"playback"];if(paused)[sound pause];else [sound resume]; }
}
- (void)configureAudioPreferencesForState:(NSDictionary *)state {
    NSDictionary *saveState=[state[@"projectSave"] isKindOfClass:NSDictionary.class]?state[@"projectSave"]:@{};
    NSString *gameID=[saveState[@"gameId"] isKindOfClass:NSString.class]?saveState[@"gameId"]:@"";
    NSString *projectName=[state[@"projectName"] isKindOfClass:NSString.class]?state[@"projectName"]:@"Vibereal";
    NSString *scope=gameID.length&&gameID.length<=128?[@"game:" stringByAppendingString:gameID]:[@"name:" stringByAppendingString:projectName];
    NSString *key=[@"vibereal.audio.v1." stringByAppendingString:scope];
    if([_audioSettingsKey isEqual:key])return;
    _audioSettingsKey=key;
    NSDictionary *saved=[[NSUserDefaults standardUserDefaults] dictionaryForKey:key];
    NSNumber *music=[saved[@"music"] isKindOfClass:NSNumber.class]?saved[@"music"]:nil;
    NSNumber *effects=[saved[@"effects"] isKindOfClass:NSNumber.class]?saved[@"effects"]:nil;
    NSInteger m=music.integerValue,e=effects.integerValue;
    _musicVolume=music&&m>=0&&m<=100?m:100;
    _effectsVolume=effects&&e>=0&&e<=100?e:100;
    _audioMusicSlider.integerValue=_musicVolume;_audioEffectsSlider.integerValue=_effectsVolume;
    _audioMusicValue.stringValue=[NSString stringWithFormat:@"%ld%%",(long)_musicVolume];
    _audioEffectsValue.stringValue=[NSString stringWithFormat:@"%ld%%",(long)_effectsVolume];
    [self updateRuntimeAudioVolumes];
}
- (NSString *)windowPreferenceKeyForState:(NSDictionary *)state {
    NSDictionary *saveState=[state[@"projectSave"] isKindOfClass:NSDictionary.class]?state[@"projectSave"]:@{};
    NSString *gameID=[saveState[@"gameId"] isKindOfClass:NSString.class]?saveState[@"gameId"]:@"";
    NSString *projectName=[state[@"projectName"] isKindOfClass:NSString.class]?state[@"projectName"]:@"Vibereal";
    NSString *scope=gameID.length&&gameID.length<=128?[@"game:" stringByAppendingString:gameID]:[@"name:" stringByAppendingString:projectName];
    return [@"vibereal.window.v1." stringByAppendingString:scope];
}
- (void)configureWindowPreferencesForState:(NSDictionary *)state {
    NSString *key=[self windowPreferenceKeyForState:state];
    if([_windowSettingsKey isEqual:key])return;
    _windowSettingsKey=key;
    NSDictionary *saved=[[NSUserDefaults standardUserDefaults] dictionaryForKey:key];
    NSNumber *value=[saved[@"preset"] isKindOfClass:NSNumber.class]?saved[@"preset"]:nil;
    const BOOL hasSaved=value&&CFGetTypeID((__bridge CFTypeRef)value)!=CFBooleanGetTypeID()&&
        !CFNumberIsFloatType((__bridge CFNumberRef)value)&&value.longLongValue>=0&&value.longLongValue<VRPlayerWindowPresetCount;
    _windowPreset=vrPlayerWindowInitialPreset(_creatorWindowPreset,hasSaved,hasSaved?(uint32_t)value.longLongValue:VRPlayerWindowPlatformDefault);
    [self applyWindowPreset:_windowPreset];
    NSNumber *mode=[saved[@"mode"] isKindOfClass:NSNumber.class]?saved[@"mode"]:nil;
    const BOOL hasSavedMode=mode&&CFGetTypeID((__bridge CFTypeRef)mode)!=CFBooleanGetTypeID()&&
        !CFNumberIsFloatType((__bridge CFNumberRef)mode)&&mode.longLongValue>=0&&mode.longLongValue<VRPlayerWindowModeCount;
    _windowMode=vrPlayerWindowInitialMode(_creatorWindowMode,hasSavedMode,hasSavedMode?(uint32_t)mode.longLongValue:VRPlayerWindowModeWindowed);
    [self applyWindowMode:_windowMode];
    if(_windowSettingsWindow){
        _windowSettingsDialogKey=[key copy];
        [_windowSizePopup selectItemAtIndex:(NSInteger)_windowPreset];
    }
}
- (void)applyWindowPreset:(uint32_t)preset {
    if(!_window)return;
    _windowPreset=vrPlayerWindowNormalizedPreset(preset);
    if((_window.styleMask&NSWindowStyleMaskFullScreen)!=0){return;}
    const VRPlayerWindowSize size=vrPlayerWindowResolve(_windowPreset,(VRPlayerWindowSize){1120,740});
    NSRect content=NSMakeRect(0,0,size.width,size.height),frame=[_window frameRectForContentRect:content],old=_window.frame;
    NSScreen *screen=_window.screen?:NSScreen.mainScreen;NSRect visible=screen.visibleFrame;
    frame.size.width=MIN(frame.size.width,visible.size.width);frame.size.height=MIN(frame.size.height,visible.size.height);
    frame.origin.x=NSMidX(old)-frame.size.width/2;frame.origin.y=NSMidY(old)-frame.size.height/2;
    frame.origin.x=MAX(visible.origin.x,MIN(frame.origin.x,NSMaxX(visible)-frame.size.width));
    frame.origin.y=MAX(visible.origin.y,MIN(frame.origin.y,NSMaxY(visible)-frame.size.height));
    [_window setFrame:frame display:YES animate:YES];
}
- (void)persistWindowPreset {
    if(!_windowSettingsKey.length)return;
    NSMutableDictionary *saved=[[[NSUserDefaults standardUserDefaults] dictionaryForKey:_windowSettingsKey] mutableCopy]?:[NSMutableDictionary dictionary];
    saved[@"preset"]=@(_windowPreset);[[NSUserDefaults standardUserDefaults] setObject:saved forKey:_windowSettingsKey];
}
- (void)applyWindowMode:(uint32_t)mode {
    if(!_window)return;
    _windowMode=vrPlayerWindowNormalizedMode(mode);
    const BOOL current=(_window.styleMask&NSWindowStyleMaskFullScreen)!=0;
    const BOOL desired=_windowMode==VRPlayerWindowModeFullscreen;
    if(current==desired)return;
    _applyingWindowMode=YES;
    [_window toggleFullScreen:nil];
}
- (void)persistWindowMode {
    if(!_windowSettingsKey.length)return;
    NSMutableDictionary *saved=[[[NSUserDefaults standardUserDefaults] dictionaryForKey:_windowSettingsKey] mutableCopy]?:[NSMutableDictionary dictionary];
    saved[@"mode"]=@(_windowMode);[[NSUserDefaults standardUserDefaults] setObject:saved forKey:_windowSettingsKey];
}
- (void)showWindowSettings:(id)sender {
    if(!_windowSettingsKey.length)return;
    if(_windowSettingsWindow){[_windowSettingsWindow makeKeyAndOrderFront:nil];return;}
    _windowSettingsDialogKey=[_windowSettingsKey copy];
    NSWindow *window=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,440,205) styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable backing:NSBackingStoreBuffered defer:NO];
    window.title=@"게임 창 크기";window.releasedWhenClosed=NO;window.delegate=self;window.appearance=_window.appearance;window.backgroundColor=VRColor(0x171c22);_windowSettingsWindow=window;
    NSView *content=window.contentView;
    NSTextField *note=[NSTextField wrappingLabelWithString:@"창 크기는 이 게임의 현재 사용자 계정에 저장됩니다. 전체 화면에서 적용하면 창 모드로 돌아올 때 선택한 크기를 사용합니다."];
    note.frame=NSMakeRect(22,143,396,42);note.textColor=VRMuted();note.font=[NSFont systemFontOfSize:12];[content addSubview:note];
    NSTextField *label=[NSTextField labelWithString:@"창 크기"];label.frame=NSMakeRect(24,98,84,24);label.textColor=VRColor(0xe7ecef);[content addSubview:label];
    _windowSizePopup=[[NSPopUpButton alloc] initWithFrame:NSMakeRect(108,94,286,30) pullsDown:NO];
    for(NSString *title in @[@"플랫폼 기본 크기",@"컴팩트 · 960 × 600",@"HD · 1280 × 720",@"대형 · 1600 × 900"])[_windowSizePopup addItemWithTitle:title];
    [_windowSizePopup selectItemAtIndex:(NSInteger)_windowPreset];[content addSubview:_windowSizePopup];
    NSButton *apply=[NSButton buttonWithTitle:@"적용" target:self action:@selector(applyWindowSettings:)];apply.keyEquivalent=@"\r";apply.frame=NSMakeRect(248,25,75,32);[content addSubview:apply];
    NSButton *close=[NSButton buttonWithTitle:@"닫기" target:window action:@selector(close)];close.frame=NSMakeRect(333,25,75,32);[content addSubview:close];
    [window center];[window makeKeyAndOrderFront:nil];[NSApp activateIgnoringOtherApps:YES];
}
- (void)applyWindowSettings:(id)sender {
    if(![_windowSettingsDialogKey isEqualToString:_windowSettingsKey])return;
    _windowPreset=(uint32_t)MAX(0,MIN((NSInteger)VRPlayerWindowPresetCount-1,_windowSizePopup.indexOfSelectedItem));
    [self applyWindowPreset:_windowPreset];[self persistWindowPreset];
}
- (void)windowDidEnterFullScreen:(NSNotification *)notification {
    if(notification.object!=_window)return;
    _windowMode=VRPlayerWindowModeFullscreen;
    if(_applyingWindowMode)_applyingWindowMode=NO;else [self persistWindowMode];
}
- (void)windowDidExitFullScreen:(NSNotification *)notification {
    if(notification.object!=_window)return;
    _windowMode=VRPlayerWindowModeWindowed;
    if(_applyingWindowMode)_applyingWindowMode=NO;else [self persistWindowMode];
    [self applyWindowPreset:_windowPreset];
}
- (void)windowDidFailToEnterFullScreen:(NSWindow *)window {
    if(window!=_window)return;
    _applyingWindowMode=NO;
    _windowMode=(_window.styleMask&NSWindowStyleMaskFullScreen)?VRPlayerWindowModeFullscreen:VRPlayerWindowModeWindowed;
}
- (void)windowDidFailToExitFullScreen:(NSWindow *)window {
    if(window!=_window)return;
    _applyingWindowMode=NO;
    _windowMode=(_window.styleMask&NSWindowStyleMaskFullScreen)?VRPlayerWindowModeFullscreen:VRPlayerWindowModeWindowed;
}
- (NSArray<NSNumber *> *)validAudioPosition:(id)value {
    if(![value isKindOfClass:NSArray.class]||[value count]!=3)return nil;
    for(id coordinate in value)if(![coordinate isKindOfClass:NSNumber.class]||!isfinite([coordinate doubleValue])||fabs([coordinate doubleValue])>1.0e6)return nil;
    return value;
}
- (NSArray<NSNumber *> *)audioPositionForActor:(NSString *)actorID frame:(NSDictionary *)frame {
    if(!actorID.length||![frame[@"poses"] isKindOfClass:NSArray.class])return nil;
    for(NSDictionary *pose in frame[@"poses"])if([pose[@"id"] isEqual:actorID]){
        return [self validAudioPosition:pose[@"p"]];
    }
    return nil;
}
- (float)audioGainForBus:(NSString *)bus sourcePosition:(NSArray<NSNumber *> *)source frame:(NSDictionary *)frame {
    float gain=(float)(([bus isEqual:@"music"]?_musicVolume:_effectsVolume)/100.0);
    if(![bus isEqual:@"music"]&&source){
        NSArray *listener=nil;
        NSDictionary *camera=[frame[@"camera"] isKindOfClass:NSDictionary.class]?frame[@"camera"]:@{};
        listener=[self validAudioPosition:camera[@"focus"]];
        if(!listener){NSDictionary *controllerState=[camera[@"controller"] isKindOfClass:NSDictionary.class]?camera[@"controller"]:@{};NSString *controller=[controllerState[@"actorId"] isKindOfClass:NSString.class]?controllerState[@"actorId"]:@"";listener=[self audioPositionForActor:controller frame:frame];}
        if(!listener)listener=@[@0,@0,@0];
        NSNumber *lx=listener[0],*ly=listener[1],*lz=listener[2];
        NSNumber *sx=source[0],*sy=source[1],*sz=source[2];
        gain*=VRRuntimeAudioDistanceGain(lx.floatValue,ly.floatValue,lz.floatValue,sx.floatValue,sy.floatValue,sz.floatValue);
    }
    return gain;
}
- (void)updateRuntimeAudioVolumes {
    for(NSMutableDictionary *voice in _runtimeSounds){
        NSString *actorID=voice[@"sourceActorID"];
        NSArray *source=[self audioPositionForActor:actorID frame:_lastAudioFrame?:@{}];
        if(source)voice[@"sourcePosition"]=source;
        VRRuntimeAudioPlayback *sound=voice[@"playback"];
        [sound refreshOutputRoute];
        [sound setVolume:[self audioGainForBus:voice[@"bus"] sourcePosition:voice[@"sourcePosition"] frame:_lastAudioFrame?:@{}]];
    }
}
- (void)persistAudioSettings {
    if(!_audioSettingsKey.length)return;
    [[NSUserDefaults standardUserDefaults] setObject:@{@"music":@(_musicVolume),@"effects":@(_effectsVolume)} forKey:_audioSettingsKey];
}
- (void)showAudioSettings:(id)sender {
    if(_audioSettingsWindow){[_audioSettingsWindow makeKeyAndOrderFront:nil];return;}
    NSWindow *window=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,430,250) styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable backing:NSBackingStoreBuffered defer:NO];
    window.title=@"게임 소리 설정";window.releasedWhenClosed=NO;window.delegate=self;window.appearance=_window.appearance;window.backgroundColor=VRColor(0x171c22);_audioSettingsWindow=window;
    NSView *content=window.contentView;
    NSTextField *note=[NSTextField wrappingLabelWithString:@"음악과 효과음 음량은 이 게임의 현재 사용자 계정에 저장됩니다. 효과음은 발생 위치에서 멀어질수록 작아집니다."];
    note.frame=NSMakeRect(22,195,386,38);note.textColor=VRMuted();note.font=[NSFont systemFontOfSize:12];[content addSubview:note];
    NSTextField *(^label)(NSString *,NSRect)=^NSTextField *(NSString *text,NSRect frame){NSTextField *value=[NSTextField labelWithString:text];value.frame=frame;value.textColor=VRColor(0xe7ecef);[content addSubview:value];return value;};
    label(@"음악",NSMakeRect(24,151,80,24));label(@"효과음",NSMakeRect(24,99,80,24));
    _audioMusicSlider=[NSSlider sliderWithValue:_musicVolume minValue:0 maxValue:100 target:self action:@selector(audioVolumeChanged:)];_audioMusicSlider.tag=1;_audioMusicSlider.frame=NSMakeRect(104,150,250,26);_audioMusicSlider.continuous=YES;_audioMusicSlider.accessibilityLabel=@"음악 음량";[content addSubview:_audioMusicSlider];
    _audioEffectsSlider=[NSSlider sliderWithValue:_effectsVolume minValue:0 maxValue:100 target:self action:@selector(audioVolumeChanged:)];_audioEffectsSlider.tag=2;_audioEffectsSlider.frame=NSMakeRect(104,98,250,26);_audioEffectsSlider.continuous=YES;_audioEffectsSlider.accessibilityLabel=@"효과음 음량";[content addSubview:_audioEffectsSlider];
    _audioMusicValue=label([NSString stringWithFormat:@"%ld%%",(long)_musicVolume],NSMakeRect(358,151,48,24));
    _audioEffectsValue=label([NSString stringWithFormat:@"%ld%%",(long)_effectsVolume],NSMakeRect(358,99,48,24));
    NSButton *reset=[NSButton buttonWithTitle:@"기본값 복원" target:self action:@selector(resetAudioSettings:)];reset.frame=NSMakeRect(22,25,112,32);[content addSubview:reset];
    NSButton *close=[NSButton buttonWithTitle:@"닫기" target:window action:@selector(close)];close.keyEquivalent=@"\r";close.frame=NSMakeRect(333,25,75,32);[content addSubview:close];
    [window center];[window makeKeyAndOrderFront:nil];[NSApp activateIgnoringOtherApps:YES];
}
- (void)audioVolumeChanged:(NSSlider *)sender {
    NSInteger value=MAX(0,MIN(100,sender.integerValue));
    if(sender.tag==1){_musicVolume=value;_audioMusicValue.stringValue=[NSString stringWithFormat:@"%ld%%",(long)value];}
    else if(sender.tag==2){_effectsVolume=value;_audioEffectsValue.stringValue=[NSString stringWithFormat:@"%ld%%",(long)value];}
    [self persistAudioSettings];[self updateRuntimeAudioVolumes];
}
- (void)resetAudioSettings:(id)sender {
    _musicVolume=_effectsVolume=100;_audioMusicSlider.integerValue=100;_audioEffectsSlider.integerValue=100;
    _audioMusicValue.stringValue=@"100%";_audioEffectsValue.stringValue=@"100%";[self persistAudioSettings];[self updateRuntimeAudioVolumes];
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
    _lastAudioFrame=frame;
    [self updateRuntimeAudioVolumes];
    for(NSInteger i=(NSInteger)_runtimeSounds.count-1;i>=0;i--){
        VRRuntimeAudioPlayback *playback=_runtimeSounds[(NSUInteger)i][@"playback"];
        if(![playback isPlaying]){[playback stop];[_runtimeSounds removeObjectAtIndex:(NSUInteger)i];}
    }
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
        while(_runtimeSounds.count>=8){VRRuntimeAudioPlayback *oldest=_runtimeSounds.firstObject[@"playback"];[oldest stop];[_runtimeSounds removeObjectAtIndex:0];}
        NSString *bus=[@[@"effects",@"music"] containsObject:event[@"bus"]]?event[@"bus"]:@"effects";
        NSString *sourceActorID=[event[@"sourceActorId"] isKindOfClass:NSString.class]?event[@"sourceActorId"]:@"";
        NSArray *sourcePosition=[self audioPositionForActor:sourceActorID frame:frame];
        float gain=[self audioGainForBus:bus sourcePosition:sourcePosition frame:frame];
        VRRuntimeAudioPlayback *sound=[[VRRuntimeAudioPlayback alloc] initWithWAVData:data looping:[event[@"loop"] boolValue] volume:gain];
        if(!sound||![sound start]){[sound stop];continue;}
        NSMutableDictionary *voice=[@{@"playback":sound,@"bus":bus,@"sourceActorID":sourceActorID} mutableCopy];
        if(sourcePosition)voice[@"sourcePosition"]=sourcePosition;
        [_runtimeSounds addObject:voice];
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
        [self configureAudioPreferencesForState:packet];
        [self configureWindowPreferencesForState:packet];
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
        NSArray *audioEvents=[frame[@"audioEvents"] isKindOfClass:NSArray.class]?frame[@"audioEvents"]:@[];
        [self consumeRuntimeAudioEvents:audioEvents frame:frame];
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
    if(note.object!=_window&&note.object!=_audioSettingsWindow)return;
    _inactive = YES;
    [self updateRuntimeAudioPauseState:nil];
    [_viewport clearKeys:YES];
    [self showStatus];
}
- (void)windowDidBecomeKey:(NSNotification *)note {
    if(note.object!=_window&&note.object!=_audioSettingsWindow)return;
    _inactive = NO;
    [self updateRuntimeAudioPauseState:nil];
    if(note.object==_window)[_viewport clearKeys:!_viewport.hasRuntimeUI&&_manualPaused];
    [self showStatus];
}
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)sender { return YES; }
- (void)windowWillClose:(NSNotification *)note {
    if(note.object==_windowSettingsWindow){_windowSettingsWindow=nil;_windowSizePopup=nil;_windowSettingsDialogKey=nil;return;}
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
