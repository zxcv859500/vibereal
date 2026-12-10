#import "GameUIActionEditor.h"
#import "GameUIActions.h"
#import "ActionTree.h"
#import "GameUIValues.h"
#import "WorkspaceChrome.h"

@implementation VRGameUIActionEditor {
    NSPopUpButton *_mode,*_intent;
    NSButton *_upgrade;
    VRActionTree *_tree;
    NSDictionary *_context;
    NSInteger _version;
}
- (instancetype)initWithConnection:(NSDictionary *)connection context:(NSDictionary *)context uiVersion:(NSInteger)version {
    if((self=[super initWithTitle:@"버튼 동작" size:NSMakeSize(740,760)])) {
        _context=context;_version=version;
        _mode=VRBehaviorChoices(@[@{@"value":@"none",@"label":@"동작 없음"},@{@"value":@"intent",@"label":@"게임 동작"},@{@"value":@"actions",@"label":@"행동 목록"}],connection[@"kind"] ?: @"none");
        _mode.identifier=@"ui-onclick-kind";_mode.target=self;_mode.action=@selector(modeChanged:);[self.body addArrangedSubview:_mode];VRFullWidth(_mode,self.body);
        _intent=VRBehaviorChoices(@[@{@"value":@"newGame",@"label":@"새 게임"},@{@"value":@"pause",@"label":@"일시 정지"},@{@"value":@"resume",@"label":@"재개"},@{@"value":@"restart",@"label":@"재시작"},@{@"value":@"returnToTitle",@"label":@"타이틀 복귀"}],connection[@"intent"] ?: @"newGame");
        _intent.identifier=@"ui-onclick-intent";[self.body addArrangedSubview:_intent];VRFullWidth(_intent,self.body);
        _upgrade=[NSButton checkboxWithTitle:@"UI 형식 2 이상 사용 — 버튼 동작을 저장하고 미리보기에 포함" target:nil action:nil];_upgrade.identifier=@"ui-onclick-version2";_upgrade.state=version>=2?NSControlStateValueOn:NSControlStateValueOff;_upgrade.enabled=version<2;[self.body addArrangedSubview:_upgrade];
        NSTextField *note=[NSTextField wrappingLabelWithString:@"행동 목록은 최상위 1~16개, 갈래별 0~32개·전체 128개·깊이 8까지입니다. 이벤트·함수 지역값은 없으며 적용 레벨 모두의 공개 참조만 사용합니다. 모든 레벨 적용에서는 game 변수와 프로젝트 공용 함수 중심으로 연결합니다. 변경은 화면 초안에만 반영되며 ‘화면 적용’으로 저장합니다. 프로젝트 형식 13의 실제 플레이·배포는 아직 제한됩니다."];[self.body addArrangedSubview:note];VRFullWidth(note,self.body);
        _tree=[[VRActionTree alloc] initWithActions:connection[@"actions"] ?: @[] levels:context[@"levels"] ?: @[]];
        __weak VRGameUIActionEditor *weak=self;
        _tree.contextProvider=^NSDictionary *(NSString **error){VRGameUIActionEditor *self=weak;if(!self)return nil;NSString *issue=self.contextIssue?self.contextIssue():nil;if(!issue && !self->_context)issue=@"행동 작성 문맥이 없습니다. 저장본을 다시 읽으세요.";if(issue){if(error)*error=issue;return nil;}return self->_context;};
        _tree.reportError=^(NSString *error){[weak showError:error];};[self.body addArrangedSubview:_tree];VRFullWidth(_tree,self.body);[self modeChanged:nil];
    }return self;
}
- (void)modeChanged:(id)sender {NSString *kind=_mode.selectedItem.representedObject;_intent.hidden=![kind isEqual:@"intent"];_tree.hidden=![kind isEqual:@"actions"];}
- (void)showError:(NSString *)message {[super showError:message];if(_version>=2){_upgrade.state=NSControlStateValueOn;_upgrade.enabled=NO;}}
- (NSDictionary *)draftWithError:(NSString **)error {
    NSString *issue=self.contextIssue?self.contextIssue():nil;if(issue){if(error)*error=issue;return nil;}
    NSString *kind=_mode.selectedItem.representedObject;id connection=NSNull.null;
    if([kind isEqual:@"intent"])connection=@{@"kind":@"intent",@"intent":_intent.selectedItem.representedObject};
    else if([kind isEqual:@"actions"])connection=@{@"kind":@"actions",@"actions":_tree.actions};
    return VRGameUIConnectionDraft(connection,_version,_upgrade.state==NSControlStateValueOn,_context,error);
}
@end
