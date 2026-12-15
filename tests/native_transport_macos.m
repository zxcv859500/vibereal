// Run through native_transport_macos.py. This uses the product bridge and real pipes.
#import "../native/desktop/macos/HostBridge.h"
#import <signal.h>
#import <unistd.h>
static void logEvent(NSDictionary *event) {
    NSData *json = [NSJSONSerialization dataWithJSONObject:event options:0 error:nil];
    fprintf(stderr, "%s\n", [[[NSString alloc] initWithData:json encoding:NSUTF8StringEncoding] UTF8String]);
    fflush(stderr);
}
int main(int argc, char **argv) {
    @autoreleasepool {
        signal(SIGPIPE, SIG_IGN);
        __block NSUInteger ticks = 0, received = 0, errors = 0;
        NSString *role = argc > 1 ? [NSString stringWithUTF8String:argv[1]] : @"editor";
        HostBridge *bridge = [[HostBridge alloc] initWithRole:role];
        [NSTimer scheduledTimerWithTimeInterval:.01
                                        repeats:YES
                                          block:^(NSTimer *timer) {
                                            ticks++;
                                          }];
        [bridge
            start:^(NSDictionary *p) {
              NSCAssert(NSThread.isMainThread, @"UI delivery on main");
              received++;
              NSCAssert(!p[@"ipc"], @"wire metadata removed");
              if ([p[@"type"] isEqual:@"connectionError"])
                  errors++;
              if ([p[@"type"] isEqual:@"notice"] && p[@"action"]) {
                  NSString *action = p[@"action"];
                  if([action isEqual:@"runtimeUI"]){
                      NSDictionary *token=@{@"visitEpoch":@"ui_visit",@"resourceRevision":@3};
                      [bridge runtimePreparedFor:token ok:YES message:nil uiViewport:@{@"width":@200,@"height":@100,@"revision":@1}];
                      [bridge send:@{@"type":@"runtimeUIViewport",@"visitEpoch":@"ui_visit",@"resourceRevision":@3,@"viewportRevision":@2,@"width":@400,@"height":@200}];
                      [bridge send:@{@"type":@"runtimeUICommand",@"command":@{@"seq":@1,@"visitEpoch":@"ui_visit",@"resourceRevision":@3,@"frame":@9,@"viewportRevision":@2,@"kind":@"activate",@"screenId":@"hud",@"nodeId":@"button",@"x":@12.5,@"y":@20}}];
                  }
                  if ([action isEqual:@"edges"])
                      for (NSUInteger i = 0; i < 20; i++)
                          [bridge send:@{
                              @"type" : @"input",
                              @"keys" : i % 2 ? @[] : @[ @"KeyE" ],
                              @"jump" : @(i / 2),
                              @"paused" : @NO
                          }];
                  if ([action isEqual:@"large"] || [action isEqual:@"overflow"]) {
                      NSString *large = [@"x" stringByPaddingToLength:2000000
                                                           withString:@"x"
                                                      startingAtIndex:0];
                      NSUInteger count = [action isEqual:@"overflow"] ? 20 : 1;
                      for (NSUInteger i = 0; i < count; i++)
                          [bridge send:@{@"type" : @"testLarge", @"text" : large}];
                  }
                  if ([action isEqual:@"boundary"]) {
                      NSDictionary *header = @{
                          @"type" : @"testLarge",
                          @"text" : @"",
                          @"ipc" : @{@"session" : @"0123456789ABCDEFGHIJKLMNOP", @"seq" : @2}
                      };
                      NSUInteger size =
                          [NSJSONSerialization dataWithJSONObject:header
                                                          options:NSJSONWritingWithoutEscapingSlashes
                                                            error:nil]
                              .length;
                      [bridge send:@{
                          @"type" : @"testLarge",
                          @"text" : [@"x" stringByPaddingToLength:25165824 - size
                                                       withString:@"x"
                                                  startingAtIndex:0]
                      }];
                  }
                  if ([action isEqual:@"oversized"])
                      [bridge send:@{
                          @"type" : @"testLarge",
                          @"text" : [@"x" stringByPaddingToLength:25165824 withString:@"x" startingAtIndex:0]
                      }];
                  if ([action isEqual:@"sleep"])
                      usleep(750000);
                  if ([action isEqual:@"quit"])
                      [bridge send:@{@"type" : @"quit"}];
              }
              if ([p[@"type"] isEqual:@"mesh"] || [p[@"type"] isEqual:@"runtimePrepare"]) {
                  NSUInteger bytes = 0;
                  NSUInteger indices = 0;
                  for (NSDictionary *part in p[@"parts"])
                      { NSCAssert([part[@"bytes"] isKindOfClass:NSData.class], @"decoded mesh"); bytes += [part[@"bytes"] length]; indices += [part[@"indexBytes"] length]; }
                  logEvent(@{@"type" : p[@"type"], @"parts" : @([p[@"parts"] count]), @"bytes" : @(bytes), @"indices" : @(indices)});
              } else
                  logEvent(p);
            }
            closed:^{
              logEvent(@{
                  @"type" : @"closed",
                  @"ticks" : @(ticks),
                  @"received" : @(received),
                  @"errors" : @(errors)
              });
              exit(0);
            }];
        [bridge send:@{@"type" : @"ready"}];
        [NSTimer scheduledTimerWithTimeInterval:18
                                        repeats:NO
                                          block:^(NSTimer *timer) {
                                            logEvent(@{@"type" : @"testTimeout"});
                                            exit(3);
                                          }];
        [[NSRunLoop mainRunLoop] run];
    }
    return 0;
}
