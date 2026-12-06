#import "ProjectGenerationsEditor.h"
#import "../shared/project_generations_model.hpp"

using projectgenerations::Json;
static NSString *VRGenerationRequestID(void) {
    static unsigned long long serial = 0;
    return [NSString stringWithFormat:@"generation-recovery-%llu", ++serial];
}

static Json VRGenerationsJSON(NSDictionary *dictionary) {
    NSData *data = [NSJSONSerialization dataWithJSONObject:dictionary options:NSJSONWritingFragmentsAllowed error:nil];
    if (!data) throw std::runtime_error("복구 지점 응답을 읽을 수 없습니다.");
    return Json::parse(static_cast<const char *>(data.bytes), static_cast<const char *>(data.bytes) + data.length);
}
static NSDictionary *VRGenerationsDictionary(const Json &value) {
    const std::string source = value.dump();
    NSData *data = [NSData dataWithBytes:source.data() length:source.size()];
    id result = [NSJSONSerialization JSONObjectWithData:data options:NSJSONReadingFragmentsAllowed error:nil];
    if (![result isKindOfClass:NSDictionary.class]) throw std::runtime_error("복구 지점 요청을 만들지 못했습니다.");
    return result;
}

@interface VRProjectGenerationsEditor ()
- (void)render;
- (void)finish;
@end

@implementation VRProjectGenerationsEditor {
    projectgenerations::Model _model;
    NSPopUpButton *_generation;
    NSTextField *_details, *_feedback;
    NSString *_hostMessage, *_pendingRequestID, *_pendingOperationID;
    NSButton *_restore, *_refresh, *_saveCheckpoint, *_deleteCheckpoint;
    BOOL _finished, _restorePending, _operationPending;
}
- (instancetype)initWithPacket:(NSDictionary *)packet {
    NSWindow *window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 700, 390)
        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable backing:NSBackingStoreBuffered defer:NO];
    if ((self = [super initWithWindow:window])) {
        window.title = @"프로젝트 복구 지점"; window.delegate = self; window.releasedWhenClosed = NO;
        NSView *content = window.contentView;
        NSTextField *note = [NSTextField wrappingLabelWithString:@"자동 저장 세대와 이름 있는 복구 지점을 관리합니다. 복구 전에 현재 프로젝트도 자동 보관합니다."];
        note.frame = NSMakeRect(20, 335, 660, 32); [content addSubview:note];
        NSTextField *label = [NSTextField labelWithString:@"복구 지점"];
        label.frame = NSMakeRect(20, 287, 90, 25); [content addSubview:label];
        _generation = [[NSPopUpButton alloc] initWithFrame:NSMakeRect(115, 282, 565, 30) pullsDown:NO];
        _generation.target = self; _generation.action = @selector(selectionChanged:); [content addSubview:_generation];
        _details = [NSTextField wrappingLabelWithString:@""];
        _details.frame = NSMakeRect(20, 200, 660, 70); _details.font = [NSFont systemFontOfSize:12]; [content addSubview:_details];
        _feedback = [NSTextField wrappingLabelWithString:@""];
        _feedback.frame = NSMakeRect(20, 144, 660, 42); _feedback.font = [NSFont systemFontOfSize:11]; [content addSubview:_feedback];
        _saveCheckpoint = [self button:@"현재 상태 이름 저장…" action:@selector(saveCheckpoint:) frame:NSMakeRect(20, 96, 185, 32)];
        _deleteCheckpoint = [self button:@"이름 지점 삭제…" action:@selector(deleteCheckpoint:) frame:NSMakeRect(215, 96, 150, 32)];
        _refresh = [self button:@"새로고침" action:@selector(refresh:) frame:NSMakeRect(20, 24, 105, 32)];
        _restore = [self button:@"선택 지점 복구…" action:@selector(restore:) frame:NSMakeRect(415, 24, 130, 32)];
        NSButton *close = [self button:@"닫기" action:@selector(close:) frame:NSMakeRect(565, 24, 115, 32)]; close.keyEquivalent = @"\e";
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
    NSDictionary *selected = _generation.selectedItem.representedObject;
    NSString *selectedID = selected[@"id"], *selectedKind = selected[@"kind"];
    [_generation removeAllItems];
    for (const auto &item : _model.generations()) {
        NSString *identifier = [NSString stringWithUTF8String:item.id.c_str()];
        NSString *kind = [NSString stringWithUTF8String:item.kind.c_str()];
        NSString *name = [NSString stringWithUTF8String:item.name.c_str()];
        NSString *label = [NSString stringWithUTF8String:item.label.c_str()];
        NSString *when = [NSString stringWithUTF8String:item.createdAt.c_str()];
        NSString *title = [kind isEqual:@"checkpoint"]
            ? [NSString stringWithFormat:@"이름 지점 · %@  ·  %@", label.length ? label : (name.length ? name : @"이름 확인 필요"), when]
            : [NSString stringWithFormat:@"자동 저장 · %@  ·  %@", name.length ? name : @"이름 없는 프로젝트", when];
        [_generation addItemWithTitle:title];
        _generation.lastItem.representedObject = @{ @"id": identifier, @"kind": kind };
        if ([identifier isEqualToString:selectedID] && [kind isEqualToString:selectedKind]) [_generation selectItem:_generation.lastItem];
    }
    if (!_generation.selectedItem && _generation.numberOfItems) [_generation selectItemAtIndex:0];
    NSDictionary *choice = _generation.selectedItem.representedObject;
    NSString *generationID = choice[@"id"], *generationKind = choice[@"kind"];
    const auto *item = generationID && generationKind
        ? _model.generation(generationID.UTF8String ?: "", generationKind.UTF8String ?: "") : nullptr;
    if (!item) {
        _details.stringValue = _model.currentProjectUnavailable()
            ? @"현재 프로젝트 파일을 열 수 없습니다. 자동 저장 세대나 이름 있는 복구 지점이 있는지 새로고침하세요."
            : @"복구 지점이 없습니다. 현재 프로젝트에서 이름 있는 복구 지점을 만들 수 있습니다.";
    } else {
        NSString *kindName = [generationKind isEqual:@"checkpoint"] ? @"이름 있는 복구 지점" : @"자동 저장 세대";
        NSString *checkpoint = [NSString stringWithUTF8String:item->label.c_str()];
        _details.stringValue = [NSString stringWithFormat:@"종류: %@%@\n프로젝트: %@\n저장 시각: %@ · 크기: %.2f MiB",
            kindName, checkpoint.length ? [NSString stringWithFormat:@" · %@", checkpoint] : @"",
            item->name.length() ? [NSString stringWithUTF8String:item->name.c_str()] : @"이름 없음",
            [NSString stringWithUTF8String:item->createdAt.c_str()], double(item->sizeBytes) / (1024.0 * 1024.0)];
    }
    _feedback.stringValue = _hostMessage.length ? _hostMessage : [NSString stringWithUTF8String:_model.message().c_str()];
    _generation.enabled = !_restorePending && !_operationPending && _model.hasCandidates();
    _refresh.enabled = !_restorePending && !_operationPending;
    _restore.enabled = !_restorePending && !_operationPending && item != nullptr;
    _saveCheckpoint.enabled = !_restorePending && !_operationPending && _model.canCreateCheckpoint();
    _deleteCheckpoint.enabled = !_restorePending && !_operationPending && item && generationKind && [generationKind isEqual:@"checkpoint"];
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
- (void)refresh:(id)sender {
    if (_restorePending || _operationPending) return;
    _hostMessage = nil; try { [self send:_model.listRequest()]; }
    catch (const std::exception &error) { _feedback.stringValue = [NSString stringWithUTF8String:error.what()]; }
}
- (BOOL)confirm:(NSString *)message {
    NSAlert *alert = [NSAlert new]; alert.messageText = @"프로젝트 복구 지점"; alert.informativeText = message;
    [alert addButtonWithTitle:@"취소"]; [alert addButtonWithTitle:@"계속"];
    return [alert runModal] == NSAlertSecondButtonReturn;
}
- (void)saveCheckpoint:(id)sender {
    if (_operationPending || !_model.canCreateCheckpoint()) return;
    NSAlert *alert = [NSAlert new]; alert.messageText = @"이름 있는 복구 지점 저장";
    alert.informativeText = @"현재 프로젝트를 자동 저장과 별도로 보관합니다. 최대 10개까지 유지됩니다.";
    NSTextField *name = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 320, 25)];
    name.placeholderString = @"예: 첫 보스 전"; alert.accessoryView = name;
    [alert addButtonWithTitle:@"취소"]; [alert addButtonWithTitle:@"저장"];
    if ([alert runModal] != NSAlertSecondButtonReturn) return;
    try {
        _pendingOperationID = VRGenerationRequestID();
        Json command = _model.createRequest(name.stringValue.UTF8String ?: "", _pendingOperationID.UTF8String ?: "");
        NSString *failure = self.sendCommand ? self.sendCommand(VRGenerationsDictionary(command)) : @"호스트 연결이 없습니다.";
        if (failure) { _pendingOperationID = nil; _hostMessage = failure; [self render]; return; }
        _operationPending = YES; _hostMessage = @"복구 지점을 저장하고 있습니다…"; [self render];
    } catch (const std::exception &error) {
        _pendingOperationID = nil; _operationPending = NO; _hostMessage = [NSString stringWithUTF8String:error.what()]; [self render];
    }
}
- (void)deleteCheckpoint:(id)sender {
    if (_operationPending) return;
    NSDictionary *choice = _generation.selectedItem.representedObject;
    NSString *identifier = choice[@"id"], *kind = choice[@"kind"];
    if (![kind isEqual:@"checkpoint"] || ![self confirm:@"선택한 이름 있는 복구 지점을 삭제할까요?"]) return;
    try {
        _pendingOperationID = VRGenerationRequestID();
        Json command = _model.deleteRequest(identifier.UTF8String ?: "", kind.UTF8String ?: "", _pendingOperationID.UTF8String ?: "");
        NSString *failure = self.sendCommand ? self.sendCommand(VRGenerationsDictionary(command)) : @"호스트 연결이 없습니다.";
        if (failure) { _pendingOperationID = nil; _hostMessage = failure; [self render]; return; }
        _operationPending = YES; _hostMessage = @"복구 지점을 삭제하고 있습니다…"; [self render];
    } catch (const std::exception &error) {
        _pendingOperationID = nil; _operationPending = NO; _hostMessage = [NSString stringWithUTF8String:error.what()]; [self render];
    }
}
- (void)restore:(id)sender {
    NSDictionary *choice = _generation.selectedItem.representedObject;
    NSString *generationID = choice[@"id"], *generationKind = choice[@"kind"];
    if (![generationID isKindOfClass:NSString.class] || ![self confirm:@"선택한 복구 지점으로 현재 프로젝트를 바꾸고 다시 여시겠습니까?"]) return;
    try {
        _pendingRequestID = VRGenerationRequestID();
        NSDictionary *command = VRGenerationsDictionary(_model.restoreRequest(generationID.UTF8String ?: "", generationKind.UTF8String ?: "", _pendingRequestID.UTF8String ?: ""));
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
        try {
            _model.receive(VRGenerationsJSON(packet));
            NSString *responseID = [NSString stringWithUTF8String:_model.responseRequestID().c_str()];
            if (_operationPending && [responseID isEqualToString:_pendingOperationID]) {
                _operationPending = NO; _pendingOperationID = nil;
            }
        } catch (const std::exception &error) { _hostMessage = [NSString stringWithUTF8String:error.what()]; }
    } else if ([packet[@"type"] isEqual:@"notice"] || [packet[@"type"] isEqual:@"connectionError"]) {
        if (_restorePending && [packet[@"projectGenerationRestoreRequestId"] isEqualToString:_pendingRequestID]) {
            _restorePending = NO; _pendingRequestID = nil;
        }
        if (_operationPending && [packet[@"projectGenerationRequestId"] isEqualToString:_pendingOperationID]) {
            _operationPending = NO; _pendingOperationID = nil;
        }
        if (packet[@"message"]) _hostMessage = packet[@"message"];
    } else if ([packet[@"type"] isEqual:@"state"] && _restorePending &&
               [packet[@"projectGenerationRestoreRequestId"] isEqualToString:_pendingRequestID]) {
        [self finish]; return;
    }
    [self render];
}
- (void)finish { if (_finished) return; _finished = YES; [self.window orderOut:nil]; [super close]; if (self.closed) self.closed(); }
- (void)close:(id)sender { if (_restorePending || _operationPending) { _feedback.stringValue = @"복구 작업 결과를 확인하는 동안에는 닫을 수 없습니다."; return; } [self finish]; }
- (BOOL)windowShouldClose:(NSWindow *)sender { if (_restorePending || _operationPending) return NO; [self finish]; return NO; }
@end
