#import "ProjectSaveEditor.h"
#import "ProjectSaveDraft.h"

@implementation VRProjectSaveEditor {
    VRProjectSaveDraft *_draft;
    NSButton *_enabled,*_save,*_reload,*_fork,*_template;
    NSTextField *_version,*_identity,*_feedback;
    NSTextView *_migrations;
    NSMutableArray<NSControl *> *_editControls;
    BOOL _finished,_touched,_versionValid;
}
- (instancetype)initWithState:(NSDictionary *)state{
    NSWindow *window=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,560,700) styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable backing:NSBackingStoreBuffered defer:NO];
    if((self=[super initWithWindow:window])){
        _draft=[[VRProjectSaveDraft alloc] initWithState:state];_editControls=[NSMutableArray array];window.title=@"세이브게임 설정";window.delegate=self;window.releasedWhenClosed=NO;
        NSView *content=window.contentView;
        NSTextField *note=[NSTextField wrappingLabelWithString:@"지원되는 원본은 편집기에서 테스트 플레이할 수 있습니다. 세이브 슬롯 화면에서 편집기 진행을 관리할 수 있습니다. 배포 게임 저장·불러오기는 아직 연결 중입니다."];
        note.frame=NSMakeRect(20,658,520,34);[content addSubview:note];
        _enabled=[NSButton checkboxWithTitle:@"게임 세이브 사용" target:self action:@selector(enabledChanged:)];_enabled.frame=NSMakeRect(20,620,250,26);[content addSubview:_enabled];[_editControls addObject:_enabled];
        NSTextField *label=[NSTextField labelWithString:@"데이터 버전"];label.frame=NSMakeRect(20,582,105,25);[content addSubview:label];
        _version=[NSTextField textFieldWithString:@""];_version.frame=NSMakeRect(130,581,170,26);_version.delegate=self;_version.accessibilityLabel=@"세이브 데이터 버전";[content addSubview:_version];[_editControls addObject:_version];
        NSTextField *hint=[NSTextField wrappingLabelWithString:@"1~4294967295의 정수입니다. 비활성화해도 기존 게임 ID와 데이터 버전은 유지됩니다."];
        hint.frame=NSMakeRect(20,550,520,28);[content addSubview:hint];
        NSTextField *migrationLabel=[NSTextField labelWithString:@"세이브 변환표 · strict JSON · 최대 1 MiB"];
        migrationLabel.frame=NSMakeRect(20,515,330,24);[content addSubview:migrationLabel];
        _template=[self button:@"기본 경로 초안으로 교체" action:@selector(insertStarter:) frame:NSMakeRect(355,511,185,28) editable:NO];
        NSScrollView *scroll=[[NSScrollView alloc] initWithFrame:NSMakeRect(20,180,520,330)];scroll.borderType=NSBezelBorder;scroll.hasVerticalScroller=YES;scroll.hasHorizontalScroller=NO;
        _migrations=[[NSTextView alloc] initWithFrame:NSMakeRect(0,0,500,330)];_migrations.minSize=NSMakeSize(0,330);_migrations.maxSize=NSMakeSize(CGFLOAT_MAX,CGFLOAT_MAX);_migrations.verticallyResizable=YES;_migrations.horizontallyResizable=NO;_migrations.autoresizingMask=NSViewWidthSizable;_migrations.textContainer.widthTracksTextView=YES;_migrations.font=[NSFont monospacedSystemFontOfSize:11 weight:NSFontWeightRegular];_migrations.delegate=self;_migrations.richText=NO;_migrations.importsGraphics=NO;_migrations.automaticQuoteSubstitutionEnabled=NO;_migrations.automaticDashSubstitutionEnabled=NO;_migrations.automaticTextReplacementEnabled=NO;_migrations.accessibilityLabel=@"세이브 데이터 버전 변환표 JSON";
        [scroll setDocumentView:_migrations];[content addSubview:scroll];
        NSTextField *migrationHint=[NSTextField wrappingLabelWithString:@"비우면 변환표를 설정하지 않습니다. 변환표가 없으면 이전 dataVersion 슬롯은 불러오기에서 거절됩니다. 초안은 각 단계의 변환 배열이 비어 있고 pending action 취소 정책을 씁니다. 저장할 때 호스트가 전체 규칙을 검증합니다."];
        migrationHint.frame=NSMakeRect(20,142,520,34);[content addSubview:migrationHint];
        _identity=[NSTextField wrappingLabelWithString:@""];_identity.frame=NSMakeRect(20,112,520,25);[content addSubview:_identity];
        _fork=[self button:@"별도 게임으로 분기…" action:@selector(fork:) frame:NSMakeRect(20,75,170,30) editable:YES];
        NSTextField *forkNote=[NSTextField wrappingLabelWithString:@"분기하면 기존 슬롯은 기존 게임 ID에 남고 새 ID는 별도 슬롯 공간을 사용합니다. 저장하지 않은 설정은 먼저 저장하거나 되돌려야 합니다."];
        forkNote.frame=NSMakeRect(205,72,335,38);[content addSubview:forkNote];
        _feedback=[NSTextField wrappingLabelWithString:@""];_feedback.frame=NSMakeRect(20,40,520,26);_feedback.font=[NSFont systemFontOfSize:11];[content addSubview:_feedback];
        _reload=[self button:@"저장본 다시 읽기" action:@selector(reload:) frame:NSMakeRect(15,6,145,28) editable:NO];
        NSButton *cancel=[self button:@"취소" action:@selector(cancel:) frame:NSMakeRect(365,6,80,28) editable:NO];cancel.keyEquivalent=@"\e";
        _save=[self button:@"저장" action:@selector(save:) frame:NSMakeRect(455,6,95,28) editable:NO];_save.keyEquivalent=@"\r";
        [self refreshFields];
    }
    return self;
}
- (NSButton *)button:(NSString *)title action:(SEL)action frame:(NSRect)frame editable:(BOOL)editable{
    NSButton *button=[NSButton buttonWithTitle:title target:self action:action];button.frame=frame;[self.window.contentView addSubview:button];if(editable)[_editControls addObject:button];return button;
}
- (BOOL)readFields{
    NSString *error=nil;_versionValid=[_draft updateEnabled:_enabled.state==NSControlStateValueOn dataVersion:_version.stringValue migrationJSON:_migrations.string error:&error];
    return _versionValid;
}
- (void)refreshFields{
    _enabled.state=_draft.saveEnabled?NSControlStateValueOn:NSControlStateValueOff;_version.stringValue=_draft.dataVersion;_migrations.string=_draft.migrationJSON;_versionValid=YES;_touched=NO;[self updateControls];
}
- (void)updateControls{
    for(NSControl *control in _editControls)control.enabled=_draft.supported&&!_draft.pending&&!_draft.disconnected;
    _migrations.editable=_draft.supported&&!_draft.pending&&!_draft.disconnected;
    _template.enabled=_draft.supported&&!_draft.pending&&!_draft.disconnected&&_versionValid&&_draft.dataVersion.integerValue>1;
    _save.enabled=_draft.canSave&&_versionValid&&_draft.migrationsValid;_fork.enabled=_draft.canSave&&!_draft.dirty&&_versionValid&&_draft.migrationsValid;
    _reload.enabled=_draft.supported&&!_draft.pending&&!_draft.disconnected;
    _identity.stringValue=_draft.gameId.length?[NSString stringWithFormat:@"게임 ID: %@",_draft.gameId]:@"아직 게임 ID가 없습니다. 처음 활성화하거나 분기할 때 생성됩니다.";
    _feedback.stringValue=!_draft.migrationsValid?_draft.migrationError:(_draft.message.length?_draft.message:_draft.savedMessage);
}
- (void)enabledChanged:(id)sender{_touched=YES;[self readFields];[self updateControls];}
- (void)controlTextDidChange:(NSNotification *)note{_touched=YES;[self readFields];[self updateControls];}
- (void)textDidChange:(NSNotification *)note{_touched=YES;[self readFields];[self updateControls];}
- (void)insertStarter:(id)sender{
    if(![self readFields]){[self updateControls];return;}
    if(_migrations.string.length){NSAlert *alert=[NSAlert new];alert.messageText=@"현재 변환표를 기본 경로 초안으로 바꿀까요?";[alert addButtonWithTitle:@"계속 편집"];[alert addButtonWithTitle:@"초안으로 교체"];
        if([alert runModal]!=NSAlertSecondButtonReturn)return;}
    NSString *error=nil;NSString *starter=[_draft starterMigrationJSON:&error];
    if(!starter){_feedback.stringValue=error?:@"초안 경로를 만들지 못했습니다.";return;}
    _migrations.string=starter;_touched=YES;[self readFields];[self updateControls];
}
- (BOOL)discardAllowed{
    if(_draft.pending){_feedback.stringValue=@"저장 결과를 확인하는 동안에는 닫을 수 없습니다.";return NO;}
    if(self.window.attachedSheet)return NO;if(!_touched&&!_draft.dirty)return YES;
    NSAlert *alert=[NSAlert new];alert.messageText=@"저장하지 않은 세이브 설정을 버릴까요?";[alert addButtonWithTitle:@"계속 편집"];[alert addButtonWithTitle:@"버리기"];
    return [alert runModal]==NSAlertSecondButtonReturn;
}
- (void)requestFork:(BOOL)fork{
    if(![self readFields]){[self updateControls];return;}NSString *error=nil;NSDictionary *request=[_draft beginFork:fork error:&error];
    if(request){error=self.sendCommand?self.sendCommand(request):@"호스트 연결이 없습니다. 입력을 보존했습니다.";if(error)[_draft fail:error];}
    else if(error)[_draft fail:error];[self updateControls];
}
- (void)fork:(id)sender{[self requestFork:YES];}
- (void)save:(id)sender{[self requestFork:NO];}
- (void)reload:(id)sender{if([self discardAllowed]){[_draft reloadSaved];[self refreshFields];}}
- (void)finishClose{if(_finished)return;_finished=YES;if(self.window.sheetParent)[self.window.sheetParent endSheet:self.window];[self.window orderOut:nil];[super close];if(self.closed)self.closed();}
- (void)cancel:(id)sender{[self closeIfPermitted];}
- (BOOL)closeIfPermitted{if(![self discardAllowed])return NO;[self finishClose];return YES;}
- (BOOL)windowShouldClose:(NSWindow *)sender{[self closeIfPermitted];return NO;}
- (void)receive:(NSDictionary *)packet{if(_finished)return;BOOL saved=[_draft receive:packet];if(saved){[self finishClose];return;}[self updateControls];}
@end
