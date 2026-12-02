// See native_transport_ui_macos.py. Product Studio/GamePlayer and bridge, real AppKit.
#import "../native/desktop/macos/GamePlayer.h"
#import "../native/desktop/macos/HostBridge.h"
#import "../native/desktop/macos/Studio.h"
#import <signal.h>
@interface NSObject (TransportTest)
- (void)receive:(NSDictionary *)packet;
- (BOOL)validateMenuItem:(NSMenuItem *)item;
@end
static void inspect(id app, NSDictionary *packet) {
    if (![packet[@"type"] isEqual:@"connectionError"])
        return;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 400 * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
      NSWindow *window = [app valueForKey:@"_window"];
      NSCAssert([[app valueForKey:@"_connectionFailed"] boolValue], @"failure state set");
      NSCAssert(window.visible, @"failure window remains open after closed callback");
      NSMutableArray *todo = [NSMutableArray arrayWithObject:window.contentView];
      NSTextView *error = nil;
      NSButton *close = nil;
      while (todo.count) {
          NSView *view = todo.lastObject;
          [todo removeLastObject];
          [todo addObjectsFromArray:view.subviews];
          if ([view.identifier isEqual:@"connection-error"])
              error = (NSTextView *)view;
          if ([view isKindOfClass:NSButton.class] && [((NSButton *)view).title isEqual:@"창 닫기"])
              close = (NSButton *)view;
      }
      NSCAssert([error.string isEqual:packet[@"message"]], @"complete reason preserved");
      NSCAssert(close && close.enabled, @"close control usable");
      NSCAssert(![app validateMenuItem:[[NSMenuItem alloc] initWithTitle:@"Play"
                                                                  action:@selector(play:)
                                                           keyEquivalent:@""]],
                @"editing and play menus disabled");
      [window.contentView layoutSubtreeIfNeeded];
      NSRect closeRect = [close convertRect:close.bounds toView:window.contentView];
      NSCAssert(NSContainsRect(window.contentView.bounds, closeRect), @"close button fits");
      fprintf(stderr,
              "PASS native connection failure UI: %s, reason retained, window open, menus blocked, close "
              "accessible\n",
              [NSStringFromClass([app class]) UTF8String]);
      [NSApp terminate:nil];
    });
}
static NSString *terminationMode(void) {
    NSArray *args = NSProcessInfo.processInfo.arguments;
    return args.count > 2 ? args[2] : @"error";
}
static void startTermination(id app) {
    NSString *mode = terminationMode();
    if ([mode isEqual:@"error"] || [mode hasPrefix:@"host"])
        return;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 400 * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
      if ([mode isEqual:@"drain"] || [mode isEqual:@"blocked"]) {
          HostBridge *host = [app valueForKey:@"_host"];
          [host send:@{
              @"type" : @"testLarge",
              @"text" : [@"x" stringByPaddingToLength:2000000 withString:@"x" startingAtIndex:0]
          }];
      }
      if ([mode isEqual:@"close"])
          [[app valueForKey:@"_window"] close];
      else
          [NSApp terminate:nil];
    });
}
static void terminated(void) {
    if (![terminationMode() isEqual:@"error"])
        fprintf(stderr, "PASS native normal termination: %s\n", terminationMode().UTF8String);
}
static void hostTraffic(id app,NSDictionary *packet) {
    NSString *mode=terminationMode();if(![mode hasPrefix:@"host"])return;
    static BOOL requestedPlay=NO,closing=NO;
    NSString *type=packet[@"type"];
    if(closing)return;
    if([mode isEqual:@"hostState"] && [type isEqual:@"state"]){closing=YES;[NSApp terminate:nil];}
    if([mode isEqual:@"hostFrame"] && [type isEqual:@"state"] && !requestedPlay) {
        requestedPlay=YES;HostBridge *host=[app valueForKey:@"_host"];[host send:@{@"type":@"play"}];
    }
    if([mode isEqual:@"hostFrame"] && [type isEqual:@"frame"]){closing=YES;[NSApp terminate:nil];}
}
@interface TestStudio : Studio
@end
@implementation TestStudio
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    [super applicationDidFinishLaunching:note];
    startTermination(self);
}
- (void)applicationWillTerminate:(NSNotification *)note {
    terminated();
}
- (void)receive:(NSDictionary *)packet {
    [super receive:packet];
    hostTraffic(self,packet);
    inspect(self, packet);
}
@end
@interface TestGame : GamePlayer
@end
@implementation TestGame
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    [super applicationDidFinishLaunching:note];
    startTermination(self);
}
- (void)applicationWillTerminate:(NSNotification *)note {
    terminated();
}
- (void)receive:(NSDictionary *)packet {
    [super receive:packet];
    hostTraffic(self,packet);
    inspect(self, packet);
}
@end
int main(int argc, char **argv) {
    @autoreleasepool {
        signal(SIGPIPE, SIG_IGN);
        NSApplication *app = NSApplication.sharedApplication;
        [app setActivationPolicy:NSApplicationActivationPolicyRegular];
        BOOL player = argc > 1 && !strcmp(argv[1], "player");
        __attribute__((objc_precise_lifetime)) id<NSApplicationDelegate> delegate =
            player ? [[TestGame alloc] initWithBackend:@"metal"]
                   : [[TestStudio alloc] initWithBackend:@"metal" smoke:NO];
        app.delegate = delegate;
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 10 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
          fprintf(stderr, "UI test timed out\n");
          exit(3);
        });
        [app run];
        (void)delegate;
    }
    return 0;
}
