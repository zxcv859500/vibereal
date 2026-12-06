#import "StudioInternal.h"

@implementation Studio (SavegameSlotsEditing)
- (void)showSavegameSlots:(id)sender{
    if(_savegameSlotsEditor){[_savegameSlotsEditor.window makeKeyAndOrderFront:nil];return;}
    if(_connectionFailed||_terminating||_window.attachedSheet||![_savegameSlotsState[@"projectSave"][@"saveEnabled"] boolValue])return;
    _savegameSlotsEditor=[[VRSavegameSlotsEditor alloc] initWithState:_savegameSlotsState];__weak Studio *weak=self;
    _savegameSlotsEditor.sendCommand=^NSString *(NSDictionary *command){Studio *studio=weak;if(!studio||studio->_connectionFailed||studio->_terminating)return @"호스트 연결이 끊겼습니다.";[studio->_host send:command];return nil;};
    _savegameSlotsEditor.closed=^{Studio *studio=weak;if(studio)studio->_savegameSlotsEditor=nil;};
    [_savegameSlotsEditor start];
    [_savegameSlotsEditor.window center];[_savegameSlotsEditor.window makeKeyAndOrderFront:nil];
}
- (void)receiveSavegameSlotsPacket:(NSDictionary *)packet{
    NSString *type=packet[@"type"];if(![@[@"state",@"notice",@"connectionError"] containsObject:type])return;
    NSMutableDictionary *filtered=[NSMutableDictionary dictionaryWithObject:type?:@"" forKey:@"type"];
    if([type isEqual:@"state"]){
        for(NSString *key in @[@"playing",@"projectSave",@"savegameSlotsRequestId",@"savegameSlotsGameId",@"savegameSlots",@"savegameSlotsWarnings",@"savegameSlotReceipt"])
            if(packet[key])filtered[key]=packet[key];
        _savegameSlotsState=filtered;
    }else{
        for(NSString *key in @[@"saveRequestId",@"pending",@"message"])if(packet[key])filtered[key]=packet[key];
    }
    [_savegameSlotsEditor receive:filtered];
}
@end
