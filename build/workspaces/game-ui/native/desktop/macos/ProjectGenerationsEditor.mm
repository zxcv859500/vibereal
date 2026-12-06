#import "ProjectGenerationsEditor.h"
#import "../shared/project_generations_model.hpp"

using projectgenerations::Json;
static NSString *VRGenerationRequestID(void) {
    static unsigned long long serial = 0;
    return [NSString stringWithFormat:@"generation-recovery-%llu", ++serial];
}

static Json VRGenerationsJSON(NSDictionary *dictionary) {
    NSData *data = [NSJSONSerialization dataWithJSONObject:dictionary options:NSJSONWritingFragmentsAllowed error:nil];
    if (!data) throw std::runtime_error("자동 저장 세대 응답을 읽을 수 없습니다.");
    return Json::parse(static_cast<const char *>(data.bytes), static_cast<const char *>(data.bytes) + data.length);
}
static NSDictionary *VRGenerationsDictionary(const Json &value) {
    const std::string source = value.dump();
    NSData *data = [NSData dataWithBytes:source.data() length:source.size()];
    id result = [NSJSONSerialization JSONObjectWithData:data options:NSJSONReadingFragmentsAllowed error:nil];
    if (![result isKindOfClass:NSDictionary.class]) throw std::runtime_error("자동 저장 세대 요청을 만들지 못했습니다.");
    return result;
}

@interface VRProjectGenerationsEditor ()
- (void)render;
- (void)send:(Json)command;
- (void)finish;
@end

@implementation VRProjectGenerationsEditor {
    projectgenerations::Model _model;
    NSPopUpButton *_generation;
    NSTextField *_details, *_feedback;
    NSString *_hostMessage;
    NSString *_pendingRequestID;
    NSButton *_restore, *_refresh;
    BOOL _finished, _restorePending;
}
- (instancetype)initWithPacket:(NSDictionary *)packet {
    NSWindow *window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 660, 330)
        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable backing:NSBackingStoreBuffered defer:NO];
    if ((self = [super initWithWindow:window])) {
        window.title = @"프로젝트 자동 복구"; window.delegate = self; window.releasedWhenClosed = NO;
        NSView *content = window.contentView;
        NSTextField *note = [NSTextField wrappingLabelWithString:@"복구할 프로젝트 세대를 선택하세요. 복구 전에 현재 프로젝트도 자동 보관합니다."];
        note.frame = NSMakeRect(20, 275, 620, 32); [content addSubview:note];
        NSTextField *label = [NSTextField labelWithString:@"복구 세대"]; label.frame = NSMakeRect(20, 232, 90, 25); [content addSubview:label];
        _generation = [[NSPopUpButton alloc] initWithFrame:NSMakeRect(115, 227, 525, 30) pullsDown:NO];
        _generation.target = self; _generation.action = @selector(selectionChanged:); [content addSubview:_generation];
        _details = [NSTextField wrappingLabelWithString:@""]; _details.frame = NSMakeRect(20, 142, 620, 70);
        _details.font = [NSFont systemFontOfSize:12]; [content addSubview:_details];
        _feedback = [NSTextField wrappingLabelWithString:@""]; _feedback.frame = NSMakeRect(20, 95, 620, 42);
        _feedback.font = [NSFont systemFontOfSize:11]; [content addSubview:_feedback];
        _refresh = [self button:@"새로고침" action:@selector(refresh:) frame:NSMakeRect(20, 24, 105, 32)];
        _restore = [self button:@"선택 세대 복구…" action:@selector(restore:) frame:NSMakeRect(415, 24, 130, 32)];
        NSButton *close = [self button:@"닫기" action:@selector(close:) frame:NSMakeRect(555, 24, 85, 32)]; close.keyEquivalent = @"\e";
        if ([packet[@"type"] isEqual:@"projectGenerations"]) {
            try { _model.receive(VRGenerationsJSON(packet)); } catch (const std::exception &error) {
                _feedback.stringValue = [NSString stringWithUTF8String:error.what()];
            }
        }
        [self render];
    }
    return self;
}
- (NSButton *)button:(NSString *)title action:(SEL)action frame:(NSRect)frame {
    NSButton *button = [NSButton buttonWithTitle:title target:self action:action]; button.frame = frame;
    [self.window.contentView addSubview:button]; return button;
}
- (void)render {
    if (_finished) return;
    NSString *selected = _generation.selectedItem.representedObject;
    [_generation removeAllItems];
    for (const auto &item : _model.generations()) {
        NSString *name = [NSString stringWithUTF8String:item.name.c_str()];
        NSString *when = [NSString stringWithUTF8String:item.createdAt.c_str()];
        NSString *title = [NSString stringWithFormat:@"%@  ·  %@", name.length ? name : @"이름 없는 세대", when];
        [_generation addItemWithTitle:title]; _generation.lastItem.representedObject = [NSString stringWithUTF8String:item.id.c_str()];
        if (selected && item.id == (selected.UTF8String ?: "")) [_generation selectItem:_generation.lastItem];
    }
    if (!_generation.selectedItem && _generation.numberOfItems) [_generation selectItemAtIndex:0];
    NSString *generationID = _generation.selectedItem.representedObject;
    const auto *item = generationID ? _model.generation(generationID.UTF8String ?: "") : nullptr;
    if (!item) {
        _details.stringValue = _model.currentProjectUnavailable() ? @"현재 프로젝트 파일을 열 수 없습니다. 유효한 자동 저장 세대가 있는지 새로고침하세요." : @"복구할 자동 저장 세대가 없습니다.";
    } else {
        _details.stringValue = [NSString stringWithFormat:@"프로젝트: %@\n저장 시각: %@\n크기: %.2f MiB",
            item->name.length() ? [NSString stringWithUTF8String:item->name.c_str()] : @"이름 없음",
            [NSString stringWithUTF8String:item->createdAt.c_str()], double(item->sizeBytes) / (1024.0 * 1024.0)];
    }
    _feedback.stringValue = _hostMessage.length ? _hostMessage : [NSString stringWithUTF8String:_model.message().c_str()];
    _generation.enabled = !_restorePending && _model.hasCandidates();
    _refresh.enabled = !_restorePending;
    _restore.enabled = !_restorePending && item != nullptr;
}
- (void)send:(Json)command {
    NSString *failure = self.sendCommand ? self.sendCommand(VRGenerationsDictionary(command)) : @"호스트 연결이 없습니다.";
    if (failure) _feedback.stringValue = failure;
    [self render];
}
- (void)start {
    if (!_model.hasCandidates()) { _hostMessage = nil; try { [self send:_model.listRequest()]; } catch (const std::exception &error) {
        _feedback.stringValue = [NSString stringWithUTF8String:error.what()];
    } }
}
- (void)selectionChanged:(id)sender { [self render]; }
- (void)refresh:(id)sender { if (!_restorePending) [self start]; }
- (BOOL)confirm:(NSString *)message {
    NSAlert *alert = [NSAlert new]; alert.messageText = @"프로젝트 자동 복구"; alert.informativeText = message;
    [alert addButtonWithTitle:@"취소"]; [alert addButtonWithTitle:@"복구"];
    return [alert runModal] == NSAlertSecondButtonReturn;
}
- (void)restore:(id)sender {
    NSString *generationID = _generation.selectedItem.representedObject;
    if (![generationID isKindOfClass:NSString.class] || ![self confirm:@"선택한 세대로 현재 프로젝트를 바꾸고 다시 여시겠습니까?"]) return;
    try {
        _pendingRequestID = VRGenerationRequestID();
        NSDictionary *command = VRGenerationsDictionary(_model.restoreRequest(generationID.UTF8String ?: "", _pendingRequestID.UTF8String ?: ""));
        NSString *failure = self.sendCommand ? self.sendCommand(command) : @"호스트 연결이 없습니다.";
        if (failure) { _pendingRequestID = nil; _hostMessage = failure; [self render]; return; }
        _restorePending = YES; [self render]; _feedback.stringValue = @"프로젝트를 복구하고 있습니다…";
    } catch (const std::exception &error) {
        _restorePending = NO; _pendingRequestID = nil; _hostMessage = [NSString stringWithUTF8String:error.what()]; [self render];
    }
}
- (void)receive:(NSDictionary *)packet {
    if (_finished) return;
    if ([packet[@"type"] isEqual:@"projectGenerations"]) {
        _hostMessage = nil;
        try { _model.receive(VRGenerationsJSON(packet)); }
        catch (const std::exception &error) { _hostMessage = [NSString stringWithUTF8String:error.what()]; }
    } else if ([packet[@"type"] isEqual:@"notice"] || [packet[@"type"] isEqual:@"connectionError"]) {
        if (_restorePending && [packet[@"projectGenerationRestoreRequestId"] isEqualToString:_pendingRequestID]) {
            _restorePending = NO; _pendingRequestID = nil;
        }
        if (packet[@"message"]) _hostMessage = packet[@"message"];
    } else if ([packet[@"type"] isEqual:@"state"] && _restorePending &&
               [packet[@"projectGenerationRestoreRequestId"] isEqualToString:_pendingRequestID]) {
        [self finish]; return;
    }
    [self render];
}
- (void)finish { if (_finished) return; _finished = YES; [self.window orderOut:nil]; [super close]; if (self.closed) self.closed(); }
- (void)close:(id)sender { if (_restorePending) { _feedback.stringValue = @"복구 결과를 확인하는 동안에는 닫을 수 없습니다."; return; } [self finish]; }
- (BOOL)windowShouldClose:(NSWindow *)sender { if (_restorePending) return NO; [self finish]; return NO; }
@end
