#import "StudioInternal.h"
#import "GameUIDesigner.h"

@implementation Studio (GameUIEditing)
- (void)showGameUI:(id)sender {
    if(_gameUIDesigner){[_gameUIDesigner showWindow:nil];[_gameUIDesigner.window makeKeyAndOrderFront:nil];return;}
    if(_playing || _window.attachedSheet || !_gameUIState[@"projectRevision"] || _connectionFailed)return;
    NSDictionary *support=_gameUIState[@"gameUISupport"];
    if(![support[@"screenEditing"] boolValue] || ![support[@"imageLibrary"] boolValue]){[self status:@"현재 호스트는 게임 UI 화면·이미지 편집을 지원하지 않습니다."];return;}
    _gameUIDesigner=[[VRGameUIDesigner alloc] initWithState:_gameUIState]; __weak Studio *weak=self;
    [_gameUIDesigner setBackend:_viewport.backend];
    _gameUIDesigner.sendCommand=^NSString *(NSDictionary *command){
        Studio *self=weak;if(!self || self->_connectionFailed || self->_terminating)return @"호스트 연결이 끊겼습니다. 초안을 보존했습니다.";
        if(self->_playing)return @"플레이를 중지한 뒤 게임 UI를 편집하세요.";
        [self->_host send:command];return nil;
    };
    _gameUIDesigner.closed=^{Studio *self=weak;if(self)self->_gameUIDesigner=nil;};
    [_window addChildWindow:_gameUIDesigner.window ordered:NSWindowAbove]; [_gameUIDesigner.window center]; [_gameUIDesigner showWindow:nil];
}
- (void)receiveGameUIPacket:(NSDictionary *)packet {
    if(![@[@"state",@"notice",@"connectionError",@"gameUIPreview",@"gameUIImage"] containsObject:packet[@"type"]])return;
    if([packet[@"type"] isEqual:@"state"]){
        // Keep the host's immutable UI library once; exclude the world/meshes.
        NSMutableDictionary *state=[NSMutableDictionary dictionaryWithObject:@"state" forKey:@"type"];
        for(NSString *key in @[@"gameUI",@"gameUIReceipt",@"gameUIBindingOptions",@"gameUIActionContext",@"gameUISupport",@"projectRevision",@"levels",@"playing"])
            if(packet[key])state[key]=packet[key];
        _gameUIState=state;
    }
    [_gameUIDesigner receive:packet];
}
@end
