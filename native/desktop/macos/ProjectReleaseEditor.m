#import "ProjectReleaseEditor.h"
#import "ProjectReleaseDraft.h"

@implementation VRProjectReleaseEditor {
    VRProjectReleaseDraft *_draft;
    NSTextField *_titleField,*_versionField,*_buildField,*_iconLabel,*_feedback;
    NSPopUpButton *_windowPresetPopup,*_windowModePopup,*_graphicsQualityPopup,*_interactionKeyPopup,*_saveLocationPopup;
    NSButton *_save,*_reload;
    NSMutableArray<NSControl *> *_editControls;
    BOOL _finished,_touched;
}
- (instancetype)initWithState:(NSDictionary *)state {
    NSWindow *window=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,550,680) styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable backing:NSBackingStoreBuffered defer:NO];
    if((self=[super initWithWindow:window])){
        _draft=[[VRProjectReleaseDraft alloc] initWithState:state];_editControls=[NSMutableArray array];window.title=@"게임 배포 설정";window.delegate=self;window.releasedWhenClosed=NO;
        NSView *content=window.contentView;
        NSTextField *note=[NSTextField wrappingLabelWithString:@"이름은 80자까지이며 비우면 프로젝트 이름을 사용합니다. 버전은 숫자 세 개, 빌드는 1~9999입니다. 창 크기·모드, 그래픽 품질, 상호작용 키와 저장 위치는 네이티브 게임 기본값입니다."];
        note.frame=NSMakeRect(20,610,510,55);[content addSubview:note];
        NSArray *names=@[@"출시 이름",@"버전",@"빌드 번호"];
        NSMutableArray *fields=[NSMutableArray array];
        for(NSUInteger i=0;i<3;i++){
            NSTextField *label=[NSTextField labelWithString:names[i]];label.frame=NSMakeRect(20,574-i*38,95,24);[content addSubview:label];
            NSTextField *field=[NSTextField textFieldWithString:@""];field.frame=NSMakeRect(120,573-i*38,410,26);field.delegate=self;[field setAccessibilityLabel:names[i]];[content addSubview:field];[fields addObject:field];[_editControls addObject:field];
        }
        _titleField=fields[0];_versionField=fields[1];_buildField=fields[2];_titleField.placeholderString=@"프로젝트 이름 사용";
        NSTextField *windowLabel=[NSTextField labelWithString:@"기본 창 크기"];windowLabel.frame=NSMakeRect(20,449,95,24);[content addSubview:windowLabel];
        _windowPresetPopup=[[NSPopUpButton alloc] initWithFrame:NSMakeRect(120,444,410,30) pullsDown:NO];
        for(NSString *name in @[@"플랫폼 기본 크기",@"컴팩트 · 960 × 600",@"HD · 1280 × 720",@"대형 · 1600 × 900"])[_windowPresetPopup addItemWithTitle:name];
        [_windowPresetPopup setAccessibilityLabel:@"게임 플레이어 기본 창 크기"];_windowPresetPopup.target=self;_windowPresetPopup.action=@selector(windowPresetChanged:);[content addSubview:_windowPresetPopup];[_editControls addObject:_windowPresetPopup];
        NSTextField *modeLabel=[NSTextField labelWithString:@"기본 창 모드"];modeLabel.frame=NSMakeRect(20,411,95,24);[content addSubview:modeLabel];
        _windowModePopup=[[NSPopUpButton alloc] initWithFrame:NSMakeRect(120,406,410,30) pullsDown:NO];for(NSString *name in @[@"창 모드",@"전체 화면"])[_windowModePopup addItemWithTitle:name];
        [_windowModePopup setAccessibilityLabel:@"게임 플레이어 기본 창 모드"];_windowModePopup.target=self;_windowModePopup.action=@selector(windowModeChanged:);[content addSubview:_windowModePopup];[_editControls addObject:_windowModePopup];
        NSTextField *qualityLabel=[NSTextField labelWithString:@"기본 그래픽 품질"];qualityLabel.frame=NSMakeRect(20,373,95,24);[content addSubview:qualityLabel];
        _graphicsQualityPopup=[[NSPopUpButton alloc] initWithFrame:NSMakeRect(120,368,410,30) pullsDown:NO];for(NSString *name in @[@"표준 · 기본 샘플링",@"부드럽게 · 지원 시 최대 4× MSAA"])[_graphicsQualityPopup addItemWithTitle:name];
        [_graphicsQualityPopup setAccessibilityLabel:@"게임 플레이어 기본 그래픽 품질"];_graphicsQualityPopup.target=self;_graphicsQualityPopup.action=@selector(graphicsQualityChanged:);[content addSubview:_graphicsQualityPopup];[_editControls addObject:_graphicsQualityPopup];
        NSTextField *interactionLabel=[NSTextField labelWithString:@"기본 상호작용 키"];interactionLabel.frame=NSMakeRect(20,335,95,24);[content addSubview:interactionLabel];
        _interactionKeyPopup=[[NSPopUpButton alloc] initWithFrame:NSMakeRect(120,330,410,30) pullsDown:NO];
        for(char key='A';key<='Z';key++){if(key=='W'||key=='A'||key=='S'||key=='D'||key=='R')continue;NSString *code=[NSString stringWithFormat:@"Key%c",key];[_interactionKeyPopup addItemWithTitle:[NSString stringWithFormat:@"%c",key]];_interactionKeyPopup.lastItem.representedObject=code;}
        for(char key='0';key<='9';key++){NSString *code=[NSString stringWithFormat:@"Digit%c",key];[_interactionKeyPopup addItemWithTitle:[NSString stringWithFormat:@"%c",key]];_interactionKeyPopup.lastItem.representedObject=code;}
        [_interactionKeyPopup setAccessibilityLabel:@"네이티브 게임 플레이어 기본 상호작용 키"];_interactionKeyPopup.target=self;_interactionKeyPopup.action=@selector(interactionKeyChanged:);[content addSubview:_interactionKeyPopup];[_editControls addObject:_interactionKeyPopup];
        NSTextField *saveLocationLabel=[NSTextField labelWithString:@"기본 저장 위치"];saveLocationLabel.frame=NSMakeRect(20,297,95,24);[content addSubview:saveLocationLabel];
        _saveLocationPopup=[[NSPopUpButton alloc] initWithFrame:NSMakeRect(120,292,410,30) pullsDown:NO];
        [_saveLocationPopup addItemsWithTitles:@[@"사용자 데이터 폴더 · 기본값",@"게임 옆 이동식 폴더"]];
        [_saveLocationPopup setAccessibilityLabel:@"게임 플레이어 기본 저장 위치"];_saveLocationPopup.target=self;_saveLocationPopup.action=@selector(saveLocationChanged:);[content addSubview:_saveLocationPopup];[_editControls addObject:_saveLocationPopup];
        NSTextField *saveLocationHelp=[NSTextField wrappingLabelWithString:@"이동식 폴더는 내보낸 게임 옆 Vibereal Saves에 기록하므로 폴더 위치가 쓰기 가능해야 합니다. 설정을 바꾸면 기존 저장은 이동하지 않고 이전 위치에 남습니다."];
        saveLocationHelp.frame=NSMakeRect(20,244,510,42);[content addSubview:saveLocationHelp];
        _iconLabel=[NSTextField wrappingLabelWithString:@""];_iconLabel.frame=NSMakeRect(20,195,510,36);[content addSubview:_iconLabel];
        [self button:@"PNG 선택…" action:@selector(chooseIcon:) frame:NSMakeRect(20,158,130,30) editable:YES];
        [self button:@"기본 아이콘" action:@selector(removeIcon:) frame:NSMakeRect(155,158,130,30) editable:YES];
        NSTextField *limits=[NSTextField wrappingLabelWithString:@"아이콘: 256~1024px 정사각 PNG, 최대 4 MiB. 애니메이션 PNG는 지원하지 않습니다. 선택한 파일은 저장할 때 검사·복사하며 원본은 바꾸지 않습니다."];
        limits.frame=NSMakeRect(20,104,510,47);[content addSubview:limits];
        _feedback=[NSTextField wrappingLabelWithString:@""];_feedback.frame=NSMakeRect(20,59,510,34);_feedback.font=[NSFont systemFontOfSize:11];[content addSubview:_feedback];
        [self button:@"기본값 복원" action:@selector(defaults:) frame:NSMakeRect(15,8,110,30) editable:YES];
        _reload=[self button:@"저장본 다시 읽기" action:@selector(reload:) frame:NSMakeRect(130,8,145,30) editable:NO];
        NSButton *cancel=[self button:@"취소" action:@selector(cancel:) frame:NSMakeRect(335,8,90,30) editable:NO];cancel.keyEquivalent=@"\e";
        _save=[self button:@"저장" action:@selector(save:) frame:NSMakeRect(435,8,95,30) editable:NO];_save.keyEquivalent=@"\r";
        [self refreshFields];
    }
    return self;
}
- (NSButton *)button:(NSString *)name action:(SEL)action frame:(NSRect)frame editable:(BOOL)editable {
    NSButton *b=[NSButton buttonWithTitle:name target:self action:action];b.frame=frame;[self.window.contentView addSubview:b];if(editable)[_editControls addObject:b];return b;
}
- (BOOL)readFields{return [_draft updateTitle:_titleField.stringValue version:_versionField.stringValue build:_buildField.stringValue]&&[_draft updateWindowPreset:(NSUInteger)MAX(0,_windowPresetPopup.indexOfSelectedItem)]&&[_draft updateWindowMode:(NSUInteger)MAX(0,_windowModePopup.indexOfSelectedItem)]&&[_draft updateGraphicsQuality:(NSUInteger)MAX(0,_graphicsQualityPopup.indexOfSelectedItem)]&&[_draft updateInteractionKey:_interactionKeyPopup.selectedItem.representedObject]&&[_draft updateSaveLocation:_saveLocationPopup.indexOfSelectedItem==1?@"portable":@"user-data"];}
- (void)refreshFields{_titleField.stringValue=_draft.title;_versionField.stringValue=_draft.versionString;_buildField.stringValue=_draft.buildText;[_windowPresetPopup selectItemAtIndex:(NSInteger)_draft.windowPreset];[_windowModePopup selectItemAtIndex:(NSInteger)_draft.windowMode];[_graphicsQualityPopup selectItemAtIndex:(NSInteger)_draft.graphicsQuality];for(NSInteger i=0;i<_interactionKeyPopup.numberOfItems;i++){if([_interactionKeyPopup.itemArray[i].representedObject isEqualToString:_draft.interactionKey]){[_interactionKeyPopup selectItemAtIndex:i];break;}}[_saveLocationPopup selectItemAtIndex:[_draft.saveLocation isEqual:@"portable"]?1:0];_touched=NO;[self updateControls];}
- (void)updateControls{
    for(NSControl *c in _editControls)c.enabled=!_draft.pending;
    _save.enabled=_draft.canSave;_reload.enabled=!_draft.pending&&!_draft.disconnected&&_draft.supported;
    if([_draft.iconAction isEqual:@"import"])_iconLabel.stringValue=[NSString stringWithFormat:@"새 아이콘: %@ · 저장할 때 검사합니다.",_draft.iconPath.lastPathComponent];
    else if([_draft.iconAction isEqual:@"remove"]||![_draft.saved[@"icon"][@"present"] boolValue])_iconLabel.stringValue=@"기본 아이콘 사용";
    else _iconLabel.stringValue=[NSString stringWithFormat:@"저장된 아이콘 · %@ × %@px · %@바이트",_draft.saved[@"icon"][@"width"],_draft.saved[@"icon"][@"height"],_draft.saved[@"icon"][@"bytes"]];
    _feedback.stringValue=_draft.message ?: @"";
}
- (void)controlTextDidChange:(NSNotification *)note{_touched=YES;[self readFields];[self updateControls];}
- (void)windowPresetChanged:(id)sender{if(_draft.pending)return;[_draft updateWindowPreset:(NSUInteger)MAX(0,_windowPresetPopup.indexOfSelectedItem)];_touched=YES;[self updateControls];}
- (void)windowModeChanged:(id)sender{if(_draft.pending)return;[_draft updateWindowMode:(NSUInteger)MAX(0,_windowModePopup.indexOfSelectedItem)];_touched=YES;[self updateControls];}
- (void)graphicsQualityChanged:(id)sender{if(_draft.pending)return;[_draft updateGraphicsQuality:(NSUInteger)MAX(0,_graphicsQualityPopup.indexOfSelectedItem)];_touched=YES;[self updateControls];}
- (void)interactionKeyChanged:(id)sender{if(_draft.pending)return;if([_draft updateInteractionKey:_interactionKeyPopup.selectedItem.representedObject]){_touched=YES;[self updateControls];}}
- (void)saveLocationChanged:(id)sender{if(_draft.pending)return;if([_draft updateSaveLocation:_saveLocationPopup.indexOfSelectedItem==1?@"portable":@"user-data"]){_touched=YES;[self updateControls];}}
- (void)chooseIcon:(id)sender{
    if(_draft.pending||self.window.attachedSheet)return;[self readFields];NSOpenPanel *panel=[NSOpenPanel openPanel];panel.allowedFileTypes=@[@"png"];panel.allowsMultipleSelection=NO;panel.canChooseDirectories=NO;
    panel.message=@"256~1024px 정사각 PNG, 최대 4 MiB. 선택만으로 프로젝트에 저장되지 않습니다.";
    [panel beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse response){if(response!=NSModalResponseOK||self->_finished||self->_draft.pending)return;NSString *error=nil;if(![self->_draft chooseIcon:panel.URL.path error:&error]){[self->_draft fail:error];}[self updateControls];}];
}
- (void)removeIcon:(id)sender{[self readFields];[_draft removeIcon];[self updateControls];}
- (void)defaults:(id)sender{[self readFields];[_draft restoreDefaults];[self refreshFields];}
- (BOOL)discardAllowed{
    if(_draft.pending){_feedback.stringValue=@"저장 결과를 확인하는 동안에는 닫을 수 없습니다.";return NO;}[self readFields];
    if(self.window.attachedSheet)return NO;if(!_touched&&!_draft.dirty)return YES;
    NSAlert *alert=[NSAlert new];alert.messageText=@"저장하지 않은 배포 설정을 버릴까요?";[alert addButtonWithTitle:@"계속 편집"];[alert addButtonWithTitle:@"버리기"];return [alert runModal]==NSAlertSecondButtonReturn;
}
- (void)reload:(id)sender{if([self discardAllowed]){[_draft reloadSaved];[self refreshFields];}}
- (void)save:(id)sender{
    if(![self readFields]){[self updateControls];return;}NSString *error=nil;NSDictionary *request=[_draft begin:&error];if(request){error=self.sendCommand?self.sendCommand(request):@"호스트 연결이 없습니다.";if(error)[_draft fail:error];}else if(error)[_draft fail:error];[self updateControls];
}
- (void)finishClose{if(_finished)return;_finished=YES;if(self.window.sheetParent)[self.window.sheetParent endSheet:self.window];[self.window orderOut:nil];[super close];if(self.closed)self.closed();}
- (void)cancel:(id)sender{[self closeIfPermitted];}
- (BOOL)closeIfPermitted{if(![self discardAllowed])return NO;[self finishClose];return YES;}
- (BOOL)windowShouldClose:(NSWindow *)sender{[self closeIfPermitted];return NO;}
- (void)receive:(NSDictionary *)packet{if(_finished)return;BOOL saved=[_draft receive:packet];if(saved){[self finishClose];return;}[self updateControls];}
@end
