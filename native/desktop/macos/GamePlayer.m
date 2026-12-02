#import "GamePlayer.h"
#import "HostBridge.h"
#import "ConnectionFailure.h"
#import "Viewport.h"
#import "WorkspaceChrome.h"

@implementation GamePlayer {
    NSWindow *_window, *_licensesWindow;
    HostBridge *_host;
    VRViewport *_viewport;
    NSTextField *_title, *_level, *_score, *_status;
    VRActionButton *_pause;
    NSString *_backend, *_activeLevel, *_message;
    NSDictionary *_scene, *_displayScene;
    BOOL _running, _manualPaused, _inactive, _smoke, _pixels, _frame, _finishing, _connectionFailed, _terminating;
}
- (instancetype)initWithBackend:(NSString *)backend {
    if ((self = [super init])) {
        _backend = backend;
        _host = [[HostBridge alloc] initWithRole:@"player"];
        _smoke = [NSProcessInfo.processInfo.arguments containsObject:@"--smoke-game"];
    }
    return self;
}
- (BOOL)validateMenuItem:(NSMenuItem *)item {return !_connectionFailed && !_terminating;}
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
    for (NSArray *entry in @[@[@"다시 시작", @"restart:", @"r"], @[@"일시 정지 / 계속", @"pause:", @"p"],
                             @[@"전체 화면", @"fullscreen:", @"f"]]) {
        NSMenuItem *item = [game.submenu addItemWithTitle:entry[0] action:NSSelectorFromString(entry[1]) keyEquivalent:entry[2]];
        item.target = self;
    }
}
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    [self menus];
    _window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 1120, 740)
                                        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
                                                  NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
                                          backing:NSBackingStoreBuffered defer:NO];
    _window.title = @"게임 준비 중";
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
    NSTextField *controls = VRLabel(@"WASD / 방향키 이동 · Space 점프 · E 상호작용 · R 다시 시작 · Esc 일시 정지", 10, NSFontWeightRegular);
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
    _viewport.inputChanged = ^(NSArray *keys, NSInteger jumps, BOOL paused) {
        [weak input:keys jumps:jumps paused:paused];
    };
    _viewport.replay = ^{ [weak restart:nil]; };
    _viewport.stop = ^{ [weak pause:nil]; };
    [_window makeKeyAndOrderFront:nil];
    [_window makeFirstResponder:_viewport];
    [NSApp activateIgnoringOtherApps:YES];
    NSString *error = nil;
    if (![_viewport useBackend:_backend error:&error] && ![_viewport useBackend:@"auto" error:&error]) {
        _status.stringValue = error ?: @"그래픽 장치를 시작할 수 없습니다.";
        if (_smoke) exit(2);
        return;
    }
    [_host start:^(NSDictionary *packet) { [weak receive:packet]; }
          closed:^{
        GamePlayer *player = weak;
        if (player && !player->_finishing && !player->_connectionFailed) {
            if (player->_smoke) exit(2);
            player->_running = NO;
            player->_pause.enabled = NO;
            player->_status.stringValue = @"게임 실행 연결이 종료되었습니다. 창을 닫고 게임을 다시 실행하세요.";
        }
    }];
    [_host send:@{@"type":@"ready"}];
    if (_smoke) dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 25 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
        if (!self->_finishing) { fprintf(stderr, "native game timed out\n"); exit(2); }
    });
}
- (void)showStatus {
    if(_connectionFailed)return;
    _pause.title = _manualPaused ? @"계속" : @"일시 정지";
    _pause.symbol = _manualPaused ? @"play.fill" : @"pause.fill";
    _pause.enabled = _running;
    _status.stringValue = _manualPaused ? @"일시 정지 · Esc 또는 계속을 눌러 플레이하세요." :
        _inactive && _running ? @"일시 정지 · 게임 창으로 돌아오면 계속됩니다." : _message ?: @"";
}
- (void)input:(NSArray *)keys jumps:(NSInteger)jumps paused:(BOOL)paused {
    if (!_running) return;
    BOOL frozen = paused || _manualPaused || _inactive;
    [_host send:@{@"type":@"input", @"keys":frozen ? @[] : keys, @"jump":@(jumps), @"paused":@(frozen)}];
}
- (void)pause:(id)sender {
    if (!_running) return;
    _manualPaused = !_manualPaused;
    [_viewport clearKeys:_manualPaused || _inactive];
    [self showStatus];
    [_window makeFirstResponder:_viewport];
}
- (void)restart:(id)sender {
    if(_connectionFailed)return;
    _manualPaused = NO;
    _message = @"게임을 다시 시작합니다.";
    _viewport.alphaValue = 0;
    [_viewport setScene:_displayScene ?: _scene playing:NO];
    [_viewport setScene:_displayScene ?: _scene playing:YES];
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
        _connectionFailed=YES;_running=NO;_pause.enabled=NO;
        _viewport.inputChanged=nil;_viewport.replay=nil;_viewport.stop=nil;
        [_viewport clearKeys:YES];
        NSString *message=VRString(packet[@"message"]);
        _status.stringValue=message;
        fprintf(stderr,"native game connection failed: %s\n",message.UTF8String);
        if(_smoke)exit(2);
        VRShowConnectionFailure(_window,message);
        return;
    }
    if ([type isEqual:@"state"]) {
        NSDictionary *scene = packet[@"scene"];
        _scene = scene;
        _displayScene = scene;
        if ([packet[@"transforms"] isKindOfClass:NSArray.class]) {
            NSMutableDictionary *display = [scene mutableCopy];
            display[@"transforms"] = packet[@"transforms"];
            _displayScene = display;
        }
        NSString *level = VRString(packet[@"activeLevelId"]);
        if (_activeLevel.length && ![_activeLevel isEqual:level]) {
            _viewport.alphaValue = 0;
            [_viewport applyFrame:@{}];
            [_viewport setParts:@[]];
        }
        _activeLevel = level;
        BOOL wasRunning = _running;
        _running = [packet[@"playing"] boolValue];
        _title.stringValue = VRString(packet[@"projectName"]);
        _window.title = _title.stringValue;
        _level.stringValue = VRString(scene[@"name"]);
        _message = VRString(packet[@"message"]);
        // A game always uses the follow camera, including loading and recovery.
        [_viewport setScene:_displayScene playing:YES];
        if (!wasRunning && _running && (_manualPaused || _inactive)) [_viewport clearKeys:YES];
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
        [_viewport setParts:packet[@"parts"]];
        return;
    }
    if ([type isEqual:@"frame"] && _running) {
        NSDictionary *frame = packet[@"frame"], *status = frame[@"status"];
        [_viewport applyFrame:frame];
        _viewport.alphaValue = 1;
        _score.stringValue = [_scene[@"rules"][@"mode"] isEqual:@"custom"] ? @"" : [status[@"remaining"] isKindOfClass:NSNumber.class]
            ? [NSString stringWithFormat:@"남은 시간 %@초", status[@"remaining"]]
            : [NSString stringWithFormat:@"수정 %@ / %@", status[@"collected"], status[@"goal"]];
        _message = VRString(status[@"message"]);
        [self showStatus];
        _frame = [frame[@"poses"] count] > 0;
        [self completeSmoke];
        return;
    }
    if ([type isEqual:@"notice"]) {
        _message = VRString(packet[@"message"]);
        [self showStatus];
    }
    if ([type isEqual:@"document"]) [self showLicenses:VRString(packet[@"text"])];
}
- (void)completeSmoke {
    if (!_smoke || !_pixels || !_frame || _finishing) return;
    _finishing = YES;
    fprintf(stderr, "native game passed: %s, level %s, GPU pixels and live frame\n", _viewport.backend.UTF8String, _activeLevel.UTF8String);
    [_host send:@{@"type":@"quit"}];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, NSEC_PER_SEC / 10), dispatch_get_main_queue(), ^{ [NSApp terminate:nil]; });
}
- (void)windowDidResignKey:(NSNotification *)note {
    _inactive = YES;
    [_viewport clearKeys:YES];
    [self showStatus];
}
- (void)windowDidBecomeKey:(NSNotification *)note {
    _inactive = NO;
    [_viewport clearKeys:_manualPaused];
    [self showStatus];
}
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)sender { return YES; }
- (void)windowWillClose:(NSNotification *)note {
    if (note.object == _window) [NSApp terminate:nil];
}
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender {
    if(_connectionFailed || _smoke)return NSTerminateNow;
    if(!_terminating) {
        _terminating=YES;_finishing=YES;
        _viewport.inputChanged=nil;[_viewport clearKeys:YES];
        [_host finish:^{[NSApp replyToApplicationShouldTerminate:YES];}];
    }
    return NSTerminateLater;
}
@end
