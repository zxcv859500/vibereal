#import "StudioInternal.h"
#import "ProjectSaveEditor.h"

@implementation Studio (SaveEditing)
- (void)showSaveSettings:(id)sender{
    if(_saveEditor){[_saveEditor.window makeKeyAndOrderFront:nil];return;}
    if(_playing||_connectionFailed||_terminating||_window.attachedSheet||!_saveState[@"projectRevision"])return;
    _saveEditor=[[VRProjectSaveEditor alloc] initWithState:_saveState];__weak Studio *weak=self;
    _saveEditor.sendCommand=^NSString *(NSDictionary *command){Studio *studio=weak;if(!studio||studio->_connectionFailed||studio->_terminating)return @"호스트 연결이 끊겼습니다. 입력을 보존했습니다.";if(studio->_playing)return @"플레이를 마친 뒤 세이브 설정을 저장하세요.";[studio->_host send:command];return nil;};
    _saveEditor.closed=^{Studio *studio=weak;if(studio)studio->_saveEditor=nil;};
    [_window beginSheet:_saveEditor.window completionHandler:nil];
}
- (void)receiveSavePacket:(NSDictionary *)packet{
    NSString *type=packet[@"type"];if(![@[@"state",@"notice",@"connectionError"] containsObject:type])return;
    if([type isEqual:@"state"]){NSMutableDictionary *state=[NSMutableDictionary dictionaryWithObject:@"state" forKey:@"type"];for(NSString *key in @[@"projectSave",@"projectRevision",@"playing"])if(packet[key])state[key]=packet[key];
        if(packet[@"projectSaveReceipt"])state[@"projectSaveReceipt"]=packet[@"projectSaveReceipt"];_saveState=state;}
    [_saveEditor receive:packet];
}
@end
