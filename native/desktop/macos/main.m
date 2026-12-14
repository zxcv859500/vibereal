#import "Studio.h"
#import "GamePlayer.h"
#include <errno.h>
#include <signal.h>
#include <unistd.h>

static BOOL launchPackagedEditorHost(NSTask **taskOut, NSError **error) {
    if (![NSBundle.mainBundle.bundleIdentifier isEqualToString:@"studio.vibereal.editor"])
        return YES;
    NSString *hostPath = [NSBundle.mainBundle.bundlePath stringByAppendingPathComponent:
                          @"Contents/Helpers/ViberealHost"];
    if (![NSFileManager.defaultManager isExecutableFileAtPath:hostPath]) {
        if (error) *error = [NSError errorWithDomain:@"ViberealStudio" code:1
            userInfo:@{NSLocalizedDescriptionKey : @"Vibereal Studio 앱에서 Go 호스트를 찾지 못했습니다. 앱 파일이 완전한지 확인하세요."}];
        return NO;
    }
    NSPipe *hostInput = [NSPipe pipe];
    NSPipe *hostOutput = [NSPipe pipe];
    NSTask *host = [NSTask new];
    host.executableURL = [NSURL fileURLWithPath:hostPath];
    host.arguments = @[@"--desktop-pipe"];
    host.standardInput = hostInput.fileHandleForReading;
    host.standardOutput = hostOutput.fileHandleForWriting;
    host.standardError = NSFileHandle.fileHandleWithStandardError;
    if (![host launchAndReturnError:error])
        return NO;
    [hostInput.fileHandleForReading closeFile];
    [hostOutput.fileHandleForWriting closeFile];
    if (dup2(hostOutput.fileHandleForReading.fileDescriptor, STDIN_FILENO) < 0 ||
        dup2(hostInput.fileHandleForWriting.fileDescriptor, STDOUT_FILENO) < 0) {
        if (error) *error = [NSError errorWithDomain:NSPOSIXErrorDomain code:errno
            userInfo:@{NSLocalizedDescriptionKey : @"Go 호스트 통신 파이프를 연결하지 못했습니다."}];
        [host terminate];
        return NO;
    }
    *taskOut = host;
    return YES;
}

int main(int argc, char **argv) {
    @autoreleasepool {
        signal(SIGPIPE, SIG_IGN);
        NSString *backend = @"auto";
        BOOL smoke = NO;
        NSArray *args = NSProcessInfo.processInfo.arguments;
        for (NSUInteger i = 1; i < args.count; i++) {
            if ([args[i] isEqual:@"--backend"] && i + 1 < args.count)
                backend = args[++i];
            else if ([args[i] hasPrefix:@"--backend="])
                backend = [args[i] substringFromIndex:10];
            else if ([args[i] isEqual:@"--smoke"])
                smoke = YES;
        }
        NSApplication *app = NSApplication.sharedApplication;
        [app setActivationPolicy:NSApplicationActivationPolicyRegular];
        __attribute__((objc_precise_lifetime)) id<NSApplicationDelegate> studio =
            [args containsObject:@"--game"] ? [[GamePlayer alloc] initWithBackend:backend]
                                           : [[Studio alloc] initWithBackend:backend smoke:smoke];
        app.delegate = studio;
        __attribute__((objc_precise_lifetime)) NSTask *host = nil;
        NSError *launchError = nil;
        if (!launchPackagedEditorHost(&host, &launchError)) {
            NSAlert *alert = [NSAlert new];
            alert.messageText = @"Vibereal Studio를 시작하지 못했습니다.";
            alert.informativeText = launchError.localizedDescription ?: @"앱 파일을 확인하세요.";
            [alert runModal];
            return 1;
        }
        [app run];
        (void)studio;
        (void)host;
    }
    return 0;
}
