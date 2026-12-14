#import "Studio.h"
#import "GamePlayer.h"
#include <errno.h>
#include <signal.h>
#include <unistd.h>

static BOOL isPackagedEditor(void) {
    return [NSBundle.mainBundle.bundleIdentifier isEqualToString:@"studio.vibereal.editor"];
}

static NSString *packagedEditorHostPath(void) {
    return [NSBundle.mainBundle.bundlePath stringByAppendingPathComponent:
            @"Contents/Helpers/ViberealHost"];
}

static BOOL shouldForwardToGoCLI(NSArray<NSString *> *arguments) {
    for (NSUInteger i = 1; i < arguments.count; i++) {
        NSString *argument = arguments[i];
        if ([argument isEqualToString:@"--backend"] || [argument isEqualToString:@"--game-icon-source"]) {
            i++;
            continue;
        }
        if ([argument hasPrefix:@"--backend="] || [argument isEqualToString:@"--smoke"] ||
            [argument isEqualToString:@"--game"] || [argument isEqualToString:@"--smoke-session"] ||
            [argument isEqualToString:@"--smoke-game"] || [argument hasPrefix:@"-psn_"])
            continue;
        if ([argument hasPrefix:@"-"])
            return YES;
    }
    return NO;
}

static BOOL runPackagedEditorCLI(NSArray<NSString *> *arguments, int *status, NSError **error) {
    NSString *hostPath = packagedEditorHostPath();
    if (![NSFileManager.defaultManager isExecutableFileAtPath:hostPath]) {
        if (error) *error = [NSError errorWithDomain:@"ViberealStudio" code:1
            userInfo:@{NSLocalizedDescriptionKey : @"Vibereal Studio 앱에서 Go 호스트를 찾지 못했습니다."}];
        return NO;
    }
    NSTask *command = [NSTask new];
    command.executableURL = [NSURL fileURLWithPath:hostPath];
    command.arguments = [arguments subarrayWithRange:NSMakeRange(1, arguments.count - 1)];
    command.standardInput = NSFileHandle.fileHandleWithStandardInput;
    command.standardOutput = NSFileHandle.fileHandleWithStandardOutput;
    command.standardError = NSFileHandle.fileHandleWithStandardError;
    if (![command launchAndReturnError:error])
        return NO;
    [command waitUntilExit];
    *status = (int)command.terminationStatus;
    return YES;
}

static BOOL launchPackagedEditorHost(NSTask **taskOut, NSError **error) {
    NSArray *arguments = NSProcessInfo.processInfo.arguments;
    if (!isPackagedEditor() || [arguments containsObject:@"--game"] || [arguments containsObject:@"--smoke"])
        return YES;
    NSString *hostPath = packagedEditorHostPath();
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
        NSArray *args = NSProcessInfo.processInfo.arguments;
        if (isPackagedEditor() && shouldForwardToGoCLI(args)) {
            NSError *cliError = nil;
            int status = 1;
            if (runPackagedEditorCLI(args, &status, &cliError))
                return status;
            fprintf(stderr, "Vibereal Studio: %s\n", cliError.localizedDescription.UTF8String ?: "호스트 실행에 실패했습니다.");
            return 1;
        }
        NSString *backend = @"auto";
        BOOL smoke = NO;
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
