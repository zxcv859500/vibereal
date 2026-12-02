#import "ConnectionFailure.h"
void VRShowConnectionFailure(NSWindow *window, NSString *message) {
    if (window.attachedSheet)
        [window endSheet:window.attachedSheet returnCode:NSModalResponseAbort];
    for (NSWindow *other in NSApp.windows)
        if (other != window)
            [other orderOut:nil];
    NSView *surface = [[NSView alloc] initWithFrame:window.contentView.bounds];
    window.contentView = surface;
    NSStackView *stack = [NSStackView new];
    stack.orientation = NSUserInterfaceLayoutOrientationVertical;
    stack.spacing = 18;
    stack.translatesAutoresizingMaskIntoConstraints = NO;
    [surface addSubview:stack];
    NSTextField *title = [NSTextField labelWithString:@"연결이 종료되었습니다"];
    title.font = [NSFont boldSystemFontOfSize:20];
    NSScrollView *scroll = [[NSScrollView alloc] initWithFrame:NSMakeRect(0, 0, 600, 160)];
    scroll.hasVerticalScroller = YES;
    scroll.drawsBackground = NO;
    NSTextView *body = [[NSTextView alloc] initWithFrame:scroll.bounds];
    body.identifier = @"connection-error";
    body.editable = NO;
    body.selectable = YES;
    body.drawsBackground = NO;
    body.font = [NSFont systemFontOfSize:14];
    body.textColor = NSColor.labelColor;
    body.string = message ?: @"호스트에 연결할 수 없습니다.";
    body.autoresizingMask = NSViewWidthSizable;
    body.textContainer.widthTracksTextView = YES;
    scroll.documentView = body;
    NSTextField *help =
        [NSTextField wrappingLabelWithString:@"편집과 플레이를 중지했습니다. 저장된 프로젝트는 그대로 "
                                             @"유지됩니다. 이 창을 닫고 같은 배포본의 앱을 다시 실행하세요."];
    help.textColor = NSColor.secondaryLabelColor;
    NSButton *close = [NSButton buttonWithTitle:@"창 닫기" target:NSApp action:@selector(terminate:)];
    for (NSView *view in @[ title, scroll, help, close ])
        [stack addArrangedSubview:view];
    [NSLayoutConstraint activateConstraints:@[
        [stack.centerXAnchor constraintEqualToAnchor:surface.centerXAnchor],
        [stack.centerYAnchor constraintEqualToAnchor:surface.centerYAnchor],
        [stack.widthAnchor constraintLessThanOrEqualToConstant:620],
        [stack.leadingAnchor constraintGreaterThanOrEqualToAnchor:surface.leadingAnchor constant:30],
        [stack.trailingAnchor constraintLessThanOrEqualToAnchor:surface.trailingAnchor constant:-30],
        [scroll.widthAnchor constraintEqualToAnchor:stack.widthAnchor],
        [scroll.heightAnchor constraintEqualToConstant:160]
    ]];
    NSLayoutConstraint *width = [stack.widthAnchor constraintEqualToConstant:600];
    width.priority = 750;
    width.active = YES;
    [window makeFirstResponder:close];
    [window makeKeyAndOrderFront:nil];
}
