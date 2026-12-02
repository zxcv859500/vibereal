// Foundation-only policy test. No NSApplication, window, GPU, or credential API.
#import "../native/desktop/macos/GameUISupport.h"
#include <stdio.h>

int main(int argc, char **argv) {
    @autoreleasepool {
        if (argc != 2) { fprintf(stderr, "shared fixture path required\n"); return 1; }
        NSData *data = [NSData dataWithContentsOfFile:[NSString stringWithUTF8String:argv[1]]];
        NSError *error = nil;
        NSArray *cases = data ? [NSJSONSerialization JSONObjectWithData:data options:0 error:&error] : nil;
        if (![cases isKindOfClass:NSArray.class]) { fprintf(stderr, "fixture read failed\n"); return 1; }
        unsigned passed = 0;
        for (NSDictionary *scenario in cases) {
            NSDictionary *snapshot = VRGameUISupportSnapshot(scenario[@"state"]);
            NSString *issue = VRGameUIActionIssue(snapshot, scenario[@"action"]);
            id expected = scenario[@"expected"];
            if ((expected == NSNull.null && issue != nil) ||
                (expected != NSNull.null && ![issue isEqual:expected])) {
                fprintf(stderr, "FAIL %s\n", [scenario[@"name"] UTF8String]); return 1;
            }
            ++passed;
        }
        NSDictionary *snapshot = VRGameUISupportSnapshot(@{@"gameUI":@{@"png":@"unrelated body"}, @"playSupported":@NO});
        if (snapshot[@"gameUI"] || snapshot.count != 1) { fprintf(stderr, "full UI retained\n"); return 1; }
        ++passed;
        printf("{\"passed\":%u,\"failed\":0}\n", passed);
        return 0;
    }
}
