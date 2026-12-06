#import "StudioInternal.h"
#import "ProjectReleaseEditor.h"
@implementation Studio (ReleaseEditing)
- (void)showReleaseSettings:(id)sender {
    if(_releaseEditor){[_releaseEditor.window makeKeyAndOrderFront:nil];return;}
    if(_playing||_connectionFailed||_terminating||_window.attachedSheet||!_releaseState[@"projectRevision"])return;
    _releaseEditor=[[VRProjectReleaseEditor alloc] initWithState:_releaseState];__weak Studio *weak=self;
    _releaseEditor.sendCommand=^NSString *(NSDictionary *command){Studio *self=weak;if(!self||self->_connectionFailed||self->_terminating)return @"호스트 연결이 끊겼습니다. 입력을 보존했습니다.";if(self->_playing)return @"플레이를 마친 뒤 배포 설정을 저장하세요.";[self->_host send:command];return nil;};
    _releaseEditor.closed=^{Studio *self=weak;if(self)self->_releaseEditor=nil;};
    [_window beginSheet:_releaseEditor.window completionHandler:nil];
}
- (void)receiveReleasePacket:(NSDictionary *)packet {
    NSString *type=packet[@"type"];if(![@[@"state",@"notice",@"connectionError"] containsObject:type])return;
    if([type isEqual:@"state"]){NSMutableDictionary *state=[NSMutableDictionary dictionaryWithObject:@"state" forKey:@"type"];for(NSString *key in @[@"gameRelease",@"gameReleaseReceipt",@"projectRevision",@"playing"])if(packet[key])state[key]=packet[key];_releaseState=state;}
    [_releaseEditor receive:packet];
}
@end
