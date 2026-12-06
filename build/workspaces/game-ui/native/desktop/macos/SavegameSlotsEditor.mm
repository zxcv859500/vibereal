#import "SavegameSlotsEditor.h"
#import "../shared/savegame_slots_model.hpp"
#include <unistd.h>

using savegameslots::Json;

static Json VRSlotJSON(NSDictionary *dictionary){
    NSError *error=nil;NSData *data=[NSJSONSerialization dataWithJSONObject:dictionary options:NSJSONWritingFragmentsAllowed error:&error];
    if(!data||error)throw std::runtime_error("세이브 슬롯 응답을 읽을 수 없습니다.");
    return Json::parse(static_cast<const char *>(data.bytes),static_cast<const char *>(data.bytes)+data.length);
}
static NSDictionary *VRSlotDictionary(const Json &value){
    const std::string source=value.dump();NSData *data=[NSData dataWithBytes:source.data() length:source.size()];NSError *error=nil;
    id result=[NSJSONSerialization JSONObjectWithData:data options:NSJSONReadingFragmentsAllowed error:&error];
    if(![result isKindOfClass:NSDictionary.class]||error)throw std::runtime_error("세이브 슬롯 요청을 만들지 못했습니다.");
    return result;
}
static NSString *VRSlotString(const Json &value,const char *key,const char *fallback=""){
    if(!value.is_object()||!value.contains(key)||!value[key].is_string())return [NSString stringWithUTF8String:fallback];
    return [NSString stringWithUTF8String:value[key].get_ref<const std::string &>().c_str()];
}

@interface VRSavegameSlotsEditor ()
- (void)sendSlotCommand:(NSDictionary *)command;
- (NSString *)requestID;
- (NSString *)selectedSlot;
- (const savegameslots::Slot *)selectedModelSlot;
- (void)render;
@end

@implementation VRSavegameSlotsEditor {
    savegameslots::Model _model;
    NSPopUpButton *_slot;
    NSTextField *_details,*_label,*_feedback;
    NSButton *_save,*_load,*_recover,*_delete,*_refresh;
    NSString *_displayedSlot;
    BOOL _finished;
}
- (instancetype)initWithState:(NSDictionary *)state{
    NSWindow *window=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,700,465) styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable backing:NSBackingStoreBuffered defer:NO];
    if((self=[super initWithWindow:window])){
        window.title=@"세이브 슬롯";window.delegate=self;window.releasedWhenClosed=NO;
        NSView *content=window.contentView;
        NSTextField *note=[NSTextField wrappingLabelWithString:@"플레이 중에는 수동 슬롯에 저장할 수 있습니다. 불러오기·복구·삭제는 플레이를 중지한 뒤 사용할 수 있습니다. 자동 슬롯은 읽기 전용입니다."];
        note.frame=NSMakeRect(20,414,660,36);[content addSubview:note];
        NSTextField *slotLabel=[NSTextField labelWithString:@"슬롯"];slotLabel.frame=NSMakeRect(20,373,55,25);[content addSubview:slotLabel];
        _slot=[[NSPopUpButton alloc] initWithFrame:NSMakeRect(80,368,380,30) pullsDown:NO];_slot.target=self;_slot.action=@selector(slotChanged:);[content addSubview:_slot];
        _details=[NSTextField wrappingLabelWithString:@""];_details.frame=NSMakeRect(20,293,660,65);_details.font=[NSFont systemFontOfSize:12];[content addSubview:_details];
        NSTextField *name=[NSTextField labelWithString:@"저장 이름"];name.frame=NSMakeRect(20,250,80,25);[content addSubview:name];
        _label=[NSTextField textFieldWithString:@""];_label.frame=NSMakeRect(105,247,460,28);_label.accessibilityLabel=@"세이브 슬롯 이름";[content addSubview:_label];
        _feedback=[NSTextField wrappingLabelWithString:@""];_feedback.frame=NSMakeRect(20,175,660,55);_feedback.font=[NSFont systemFontOfSize:11];[content addSubview:_feedback];
        _refresh=[self button:@"새로고침" action:@selector(refresh:) frame:NSMakeRect(20,28,105,32)];
        _save=[self button:@"현재 진행 저장" action:@selector(save:) frame:NSMakeRect(140,28,130,32)];
        _load=[self button:@"불러오기" action:@selector(load:) frame:NSMakeRect(285,28,100,32)];
        _recover=[self button:@"이전본 복구" action:@selector(recover:) frame:NSMakeRect(400,28,110,32)];
        _delete=[self button:@"삭제" action:@selector(remove:) frame:NSMakeRect(525,28,70,32)];
        NSButton *close=[self button:@"닫기" action:@selector(close:) frame:NSMakeRect(605,28,75,32)];close.keyEquivalent=@"\e";
        try{
            _model.receive(VRSlotJSON(state));
            [self render];
        }catch(const std::exception &error){_feedback.stringValue=[NSString stringWithUTF8String:error.what()];}
    }
    return self;
}
- (NSButton *)button:(NSString *)title action:(SEL)action frame:(NSRect)frame{
    NSButton *button=[NSButton buttonWithTitle:title target:self action:action];button.frame=frame;[self.window.contentView addSubview:button];return button;
}
- (NSString *)requestID{
    static unsigned long long serial=1;return [NSString stringWithFormat:@"slot-%d-%llu",(int)getpid(),++serial];
}
- (NSString *)selectedSlot{
    id value=_slot.selectedItem.representedObject;return [value isKindOfClass:NSString.class]?value:@"";
}
- (const savegameslots::Slot *)selectedModelSlot{
    const std::string id=self.selectedSlot.UTF8String?:"";return _model.slot(id);
}
- (void)render{
    if(_finished)return;NSString *selected=self.selectedSlot;[_slot removeAllItems];
    for(const auto &item:_model.slots()){
        NSString *status=item.status=="valid"?@"정상":item.status=="empty"?@"비어 있음":item.status=="corrupt"?@"손상됨":@"확인 필요";
        NSString *title=[NSString stringWithFormat:@"%@  ·  %@",[NSString stringWithUTF8String:item.id.c_str()],status];
        [_slot addItemWithTitle:title];_slot.lastItem.representedObject=[NSString stringWithUTF8String:item.id.c_str()];
        if(item.id==selected.UTF8String)[_slot selectItem:_slot.lastItem];
    }
    if(!_slot.selectedItem&&_slot.numberOfItems)[_slot selectItemAtIndex:0];
    const auto *item=self.selectedModelSlot;const std::string id=item?item->id:"";NSString *slotID=[NSString stringWithUTF8String:id.c_str()];
    if(![_displayedSlot isEqualToString:slotID]){
        _displayedSlot=slotID;
        _label.stringValue=item&&!item->current.is_null()?VRSlotString(item->current,"label"):(id.empty()||id=="auto"?@"":@"진행 저장");
    }
    NSMutableArray<NSString *> *parts=[NSMutableArray array];
    if(item){
        if(!item->current.is_null()){
            [parts addObject:[NSString stringWithFormat:@"저장 이름: %@",VRSlotString(item->current,"label","이름 없음")]];
            [parts addObject:[NSString stringWithFormat:@"레벨: %@",VRSlotString(item->current,"levelId")]];
            [parts addObject:[NSString stringWithFormat:@"저장 시각: %@",VRSlotString(item->current,"savedAt")]];
        }else [parts addObject:@"저장 데이터가 없습니다."];
        if(!item->previousRevision.empty())[parts addObject:@"이전 정상 저장본을 복구할 수 있습니다."];
        for(const auto &problem:item->problems)[parts addObject:[NSString stringWithUTF8String:problem.c_str()]];
    }
    _details.stringValue=[parts componentsJoinedByString:@"\n"];
    _save.enabled=item&&_model.canSave(id);_load.enabled=item&&_model.canLoad(id);
    _recover.enabled=item&&_model.canRecover(id);_delete.enabled=item&&_model.canDelete(id);
    _refresh.enabled=!_model.pending()&&!_model.disconnected();_slot.enabled=!_model.pending()&&!_model.disconnected();
    _label.enabled=item&&id!="auto"&&_model.playing()&&!_model.pending()&&!_model.disconnected()&&!_model.stale();
    if(!_model.warnings().empty()){
        NSMutableArray<NSString *> *warnings=[NSMutableArray array];for(const auto &warning:_model.warnings())[warnings addObject:[NSString stringWithUTF8String:warning.c_str()]];
        _feedback.stringValue=[warnings componentsJoinedByString:@" · "];
    }else if(!_model.message().empty())_feedback.stringValue=[NSString stringWithUTF8String:_model.message().c_str()];
    else if(_model.disconnected())_feedback.stringValue=@"호스트 연결이 끊겼습니다.";
}
- (BOOL)confirm:(NSString *)message title:(NSString *)title{
    NSAlert *alert=[NSAlert new];alert.messageText=title;alert.informativeText=message;[alert addButtonWithTitle:@"취소"];[alert addButtonWithTitle:@"계속"];return [alert runModal]==NSAlertSecondButtonReturn;
}
- (void)sendSlotCommand:(NSDictionary *)packet{
    try{NSString *failure=self.sendCommand?self.sendCommand(packet):@"호스트 연결이 없습니다.";if(failure){_model.receive(Json{{"type","connectionError"},{"message",failure.UTF8String?:"호스트 연결이 없습니다."}});_feedback.stringValue=failure;}}
    catch(const std::exception &error){_model.receive(Json{{"type","connectionError"},{"message",error.what()}});_feedback.stringValue=[NSString stringWithUTF8String:error.what()];}
    [self render];
}
- (void)start{try{[self sendSlotCommand:VRSlotDictionary(_model.beginInspect(self.requestID.UTF8String?:""))];}catch(const std::exception &error){_feedback.stringValue=[NSString stringWithUTF8String:error.what()];}}
- (void)refresh:(id)sender{
    try{[self sendSlotCommand:VRSlotDictionary(_model.beginInspect(self.requestID.UTF8String?:""))];}catch(const std::exception &error){_feedback.stringValue=[NSString stringWithUTF8String:error.what()];}
}
- (void)slotChanged:(id)sender{_displayedSlot=nil;[self render];}
- (void)save:(id)sender{
    const auto *item=self.selectedModelSlot;if(!item)return;
    try{[self sendSlotCommand:VRSlotDictionary(_model.beginSave(self.requestID.UTF8String?:"",item->id,_label.stringValue.UTF8String?:""))];}catch(const std::exception &error){_feedback.stringValue=[NSString stringWithUTF8String:error.what()];[self render];}
}
- (void)load:(id)sender{
    const auto *item=self.selectedModelSlot;if(!item||![self confirm:@"선택한 저장본을 불러올까요?" title:@"저장 슬롯 불러오기"])return;
    try{[self sendSlotCommand:VRSlotDictionary(_model.beginLoad(self.requestID.UTF8String?:"",item->id))];}catch(const std::exception &error){_feedback.stringValue=[NSString stringWithUTF8String:error.what()];[self render];}
}
- (void)recover:(id)sender{
    const auto *item=self.selectedModelSlot;if(!item||![self confirm:@"이전 정상 저장본으로 슬롯을 복구할까요?" title:@"저장 슬롯 복구"])return;
    try{[self sendSlotCommand:VRSlotDictionary(_model.beginRecover(self.requestID.UTF8String?:"",item->id))];}catch(const std::exception &error){_feedback.stringValue=[NSString stringWithUTF8String:error.what()];[self render];}
}
- (void)remove:(id)sender{
    const auto *item=self.selectedModelSlot;if(!item||![self confirm:@"현재 슬롯 데이터와 이전 저장본을 삭제할까요?" title:@"저장 슬롯 삭제"])return;
    try{[self sendSlotCommand:VRSlotDictionary(_model.beginDelete(self.requestID.UTF8String?:"",item->id))];}catch(const std::exception &error){_feedback.stringValue=[NSString stringWithUTF8String:error.what()];[self render];}
}
- (void)receive:(NSDictionary *)packet{
    if(_finished)return;try{if(_model.receive(VRSlotJSON(packet)))_displayedSlot=nil;[self render];}
    catch(const std::exception &error){_feedback.stringValue=[NSString stringWithUTF8String:error.what()];}
}
- (void)finish{
    if(_finished)return;_finished=YES;[self.window orderOut:nil];[super close];if(self.closed)self.closed();
}
- (void)close:(id)sender{if(_model.pending()){_feedback.stringValue=@"슬롯 작업 결과를 확인하는 동안에는 닫을 수 없습니다.";return;}[self finish];}
- (BOOL)windowShouldClose:(NSWindow *)sender{if(_model.pending()){_feedback.stringValue=@"슬롯 작업 결과를 확인하는 동안에는 닫을 수 없습니다.";return NO;}[self finish];return NO;}
@end
