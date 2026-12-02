// Native AppKit transform controls and affine GPU drawing integration test.
// Run on macOS with a GUI session: python3 tests/native_transform_macos.py
// The driver builds current native sources and tests Metal and OpenGL. This test
// supplies a captured host; Go document validation is covered by host tests.
#import "../native/desktop/macos/StudioInternal.h"
#import <simd/simd.h>
#include <cmath>
#include <cstdio>
#include <cstdlib>

@interface Studio (TransformTest)
- (void)receive:(NSDictionary *)packet;
- (void)select:(NSString *)identifier;
- (void)apply:(id)sender;
@end
@interface VRViewport (TransformTest)
- (simd_float4x4)model:(NSString *)key;
@end
static void check(BOOL condition, const char *what) {
    if (!condition) { fprintf(stderr,"FAIL %s\n",what); exit(2); }
}
@interface CaptureHost : HostBridge
@property(nonatomic,strong) NSDictionary *last;
@end
@implementation CaptureHost
- (void)send:(NSDictionary *)packet { self.last=packet; }
- (void)start:(void (^)(NSDictionary *))receive closed:(void (^)(void))closed {}
@end
static NSDictionary *object(NSString *identifier, NSString *type, NSString *parent) {
    NSMutableDictionary *o=[@{@"id":identifier,@"type":type,@"name":identifier,
      @"x":@0,@"y":@0,@"z":@0,@"scale":@1} mutableCopy];
    if (parent.length) o[@"parentId"]=parent;
    return o;
}
@interface TransformDriver : Studio
@end
@implementation TransformDriver
- (instancetype)initWithBackend:(NSString *)backend smoke:(BOOL)smoke {
    if ((self=[super initWithBackend:backend smoke:NO])) [self setValue:[CaptureHost new] forKey:@"host"];
    return self;
}
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    [super applicationDidFinishLaunching:note];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW,NSEC_PER_SEC),dispatch_get_main_queue(),^{ [self runChecks]; });
}
- (void)runChecks {
    NSArray *matrix=@[@2,@0,@0,@0,@.5,@3,@0,@0,@0,@0,@1,@0,@3,@2,@1,@1];
    NSArray *objects=@[object(@"player",@"player",nil),object(@"gate",@"gate",nil),
      object(@"parent",@"rock",nil),object(@"child",@"lamp",@"parent"),object(@"descendant",@"rock",@"child")];
    NSDictionary *scene=@{@"version":@4,@"name":@"트랜스폼 검사",@"theme":@"grove",@"speed":@4,@"goal":@0,
      @"objects":objects};
    NSArray *transforms=@[@{@"id":@"child",@"matrix":matrix,@"p":@[@3,@2,@1],@"q":@[@0,@0,@0,@1]}];
    [self receive:@{@"type":@"state",@"scene":scene,@"playing":@NO,@"backend":[self valueForKey:@"backend"],
      @"transforms":transforms,
      @"settings":@{@"provider":@"local"},@"activeLevelId":@"level1",@"startLevelId":@"level1",
      @"levels":@[@{@"id":@"level1",@"name":@"검사"}],@"projectName":@"Transform QA"}];
    [self select:@"child"];
    NSDictionary *fields=[self valueForKey:@"fields"];
    VRViewport *viewport=[self valueForKey:@"viewport"];
    CaptureHost *host=[self valueForKey:@"host"];
    NSTextField *status=[self valueForKey:@"status"];
    check([[self valueForKey:@"scene"] isEqual:scene] && ![self valueForKey:@"scene"][@"transforms"],
          "top-level transforms do not alter authoring scene");
    NSPopUpButton *parents=fields[@"parentId"];
    check([parents.selectedItem.representedObject isEqual:@"parent"],"parent selected by ID");
    check([parents indexOfItemWithRepresentedObject:@"child"] < 0,"self excluded");
    check([parents indexOfItemWithRepresentedObject:@"descendant"] < 0,"descendant excluded");
    check([parents indexOfItemWithRepresentedObject:@""] >= 0,"root selectable");
    [fields[@"rx"] setStringValue:@"45"];
    [fields[@"ry"] setStringValue:@"-30"];
    [fields[@"rz"] setStringValue:@"90"];
    [fields[@"sx"] setStringValue:@"2"];
    [fields[@"sy"] setStringValue:@"0.5"];
    [fields[@"sz"] setStringValue:@"3"];
    [fields[@"y"] setStringValue:@"-2"];
    [self apply:nil];
    NSDictionary *updated=[(CaptureHost *)host last][@"object"];
    check([updated[@"rotation"] isEqual:@[@45,@-30,@90]],"rotation emitted");
    check([updated[@"scale3"] isEqual:@[@2,@.5,@3]],"axis scale emitted");
    check([updated[@"parentId"] isEqual:@"parent"] && [updated[@"y"] doubleValue]==-2,"parent and local negative height emitted");
    NSDictionary *previous=[(CaptureHost *)host last];
    [fields[@"rx"] setStringValue:@"nan"];
    [self apply:nil];
    check([(CaptureHost *)host last]==previous && [status.stringValue containsString:@"숫자"],"nonfinite field rejected");
    for (NSString *key in @[@"rx",@"ry",@"rz"]) [fields[key] setStringValue:@"0"];
    for (NSString *key in @[@"sx",@"sy",@"sz"]) [fields[key] setStringValue:@"1"];
    [parents selectItemAtIndex:[parents indexOfItemWithRepresentedObject:@""]];
    [self apply:nil];
    updated=[(CaptureHost *)host last][@"object"];
    check(!updated[@"rotation"] && !updated[@"scale3"] && !updated[@"parentId"],"identity fields omitted");
    simd_float4x4 actual=[viewport model:@"child"];
    check(actual.columns[0].x==2 && actual.columns[1].x==.5 && actual.columns[1].y==3 && actual.columns[3].x==3,"full affine authored model");
    NSMutableDictionary *compat=[scene mutableCopy]; compat[@"transforms"]=transforms;
    [viewport setScene:compat playing:NO];
    actual=[viewport model:@"child"];
    check(actual.columns[3].x==3 && actual.columns[1].x==.5,"embedded display-scene compatibility");
    NSMutableArray *live=[matrix mutableCopy]; live[12]=@7;
    [viewport applyFrame:@{@"poses":@[@{@"id":@"child",@"matrix":live}]}];
    actual=[viewport model:@"child"];
    check(actual.columns[3].x==7 && actual.columns[1].x==.5,"matrix-only runtime pose");
    [viewport applyFrame:@{}];
    float triangle[]={-1,0,0,1,0,0, 1,0,0,1,0,0, 0,2,0,1,0,0};
    [viewport setParts:@[@{@"id":@"child",@"bytes":[NSData dataWithBytes:triangle length:sizeof triangle]}]];
    viewport.projectionMode=@"front";
    [viewport selectObject:@"child"];
    [viewport focusSelection];
    viewport.probeScene=YES;
    NSString *backend=viewport.backend;
    viewport.probe=^(BOOL passed){
        check(passed,"GPU rendered transformed local mesh at focused point");
        fprintf(stderr,"PASS native transform fields, validation, hierarchy choices, affine model, runtime matrix, focus and %s GPU\n",backend.UTF8String);
        exit(0);
    };
    [viewport setNeedsDisplay:YES];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW,10*NSEC_PER_SEC),dispatch_get_main_queue(),^{
      fprintf(stderr,"FAIL GPU probe timeout\n");exit(2);
    });
}
@end
int main(int argc,char **argv) {
    @autoreleasepool {
        NSApplication *app=NSApplication.sharedApplication;
        [app setActivationPolicy:NSApplicationActivationPolicyRegular];
        __attribute__((objc_precise_lifetime)) TransformDriver *driver=[[TransformDriver alloc] initWithBackend:argc>1 ? @(argv[1]) : @"metal" smoke:NO];
        app.delegate=driver;
        [app run];
    }
}
