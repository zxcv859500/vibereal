#import "StudioInternal.h"

@implementation Studio (NativeExport)
- (void)exportNative:(id)sender {
    if (![self allowGameAction:@"exportNative"]) return;
    if (!_scene || _window.attachedSheet) return;
    NSAlert *formats = [NSAlert new];
    formats.messageText = @"네이티브 게임 내보내기";
    formats.informativeText = @"게임을 실행할 컴퓨터를 고르세요. 시작 레벨, 모든 레벨과 사용하는 에셋이 포함됩니다.";
    NSPopUpButton *target = [[NSPopUpButton alloc] initWithFrame:NSMakeRect(0, 0, 330, 28)];
    [target setAccessibilityLabel:@"게임 배포 대상"];
    for (NSArray *option in @[@[@"macOS · Apple Silicon / Intel (.zip)", @"macos-universal"],
                              @[@"Windows · Intel / AMD 64비트 (.exe)", @"windows-amd64"],
                              @[@"Windows · ARM64 (.exe)", @"windows-arm64"]]) {
        [target addItemWithTitle:option[0]];
        target.lastItem.representedObject = option[1];
    }
    formats.accessoryView = target;
    [formats addButtonWithTitle:@"다음"];
    [formats addButtonWithTitle:@"취소"];
    [formats beginSheetModalForWindow:_window completionHandler:^(NSModalResponse result) {
        if (result != NSAlertFirstButtonReturn || ![self allowGameAction:@"exportNative"]) return;
        NSString *platform = target.selectedItem.representedObject;
        BOOL mac = [platform isEqual:@"macos-universal"];
        NSSavePanel *panel = [NSSavePanel savePanel];
        panel.title = @"네이티브 게임 저장";
        panel.message = mac ? @"ZIP을 풀면 게임 앱을 실행할 수 있습니다." : @"이 실행 파일 하나로 게임을 배포할 수 있습니다.";
        panel.allowedFileTypes = @[mac ? @"zip" : @"exe"];
        NSString *releaseTitle=VRString(self->_releaseState[@"gameRelease"][@"effectiveTitle"]);
        panel.nameFieldStringValue = [NSString stringWithFormat:@"%@-%@.%@", releaseTitle.length ? releaseTitle : self->_projectName.length ? self->_projectName : @"Game",
                                       mac ? @"macOS" : [platform isEqual:@"windows-amd64"] ? @"Windows-x64" : @"Windows-ARM64", mac ? @"zip" : @"exe"];
        [panel beginSheetModalForWindow:self->_window completionHandler:^(NSModalResponse saved) {
            if (saved != NSModalResponseOK || !panel.URL || ![self allowGameAction:@"exportNative"]) return;
            [self->_host send:@{@"type":@"exportNative", @"target":platform, @"path":panel.URL.path}];
        }];
    }];
}
@end
