#import "StudioInternal.h"

@implementation Studio (ProjectGenerationsEditing)
- (void)showProjectGenerations:(id)sender {
    if (_projectGenerationsEditor) { [_projectGenerationsEditor.window makeKeyAndOrderFront:nil]; return; }
    if (_connectionFailed || _terminating || _playing || _window.attachedSheet || !_projectGenerationsState) return;
    _projectGenerationsEditor = [[VRProjectGenerationsEditor alloc] initWithPacket:_projectGenerationsState];
    __weak Studio *weak = self;
    _projectGenerationsEditor.sendCommand = ^NSString *(NSDictionary *command) {
        Studio *studio = weak;
        if (!studio || studio->_connectionFailed || studio->_terminating) return @"호스트 연결이 끊겼습니다.";
        [studio->_host send:command]; return nil;
    };
    _projectGenerationsEditor.closed = ^{ Studio *studio = weak; if (studio) studio->_projectGenerationsEditor = nil; };
    [_projectGenerationsEditor start];
    [_projectGenerationsEditor.window center]; [_projectGenerationsEditor.window makeKeyAndOrderFront:nil];
}
- (void)receiveProjectGenerationsPacket:(NSDictionary *)packet {
    NSString *type = packet[@"type"];
    if (![@[@"state", @"projectGenerations", @"notice", @"connectionError"] containsObject:type]) return;
    NSMutableDictionary *filtered = [NSMutableDictionary dictionaryWithObject:type ?: @"" forKey:@"type"];
    if ([type isEqual:@"state"]) {
        for (NSString *key in @[@"projectRevision", @"projectGenerations", @"projectGenerationRestoreRequestId", @"message"])
            if (packet[key]) filtered[key] = packet[key];
        _projectGenerationsState = filtered;
    } else if ([type isEqual:@"projectGenerations"]) {
        for (NSString *key in @[@"generations", @"currentProjectUnavailable", @"projectGenerationRequestId"])
            if (packet[key]) filtered[key] = packet[key];
        _projectGenerationsState = filtered;
    } else {
        for (NSString *key in @[@"message", @"projectGenerationRestoreRequestId", @"projectGenerationRequestId"])
            if (packet[key]) filtered[key] = packet[key];
    }
    [_projectGenerationsEditor receive:filtered];
    if (!_projectGenerationsEditor && [type isEqual:@"projectGenerations"] &&
        [filtered[@"currentProjectUnavailable"] boolValue] && [filtered[@"generations"] count] > 0) {
        [self showProjectGenerations:nil];
    }
}
@end
