#import "Studio.h"
#import "GamePlayer.h"
#include <signal.h>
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
        [app run];
        (void)studio;
    }
    return 0;
}
