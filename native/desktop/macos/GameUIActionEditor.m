#import "GameUIActionEditor.h"
#import "GameUIActions.h"
#import "ActionTree.h"
#import "GameUIValues.h"
#import "WorkspaceChrome.h"
#import <math.h>

@interface VRGameUIBranchMap : NSView
@property(nonatomic,copy) NSString *source,*condition,*trueTarget,*falseTarget;
@end
@implementation VRGameUIBranchMap
- (void)drawCard:(NSRect)rect title:(NSString *)title subtitle:(NSString *)subtitle color:(NSColor *)color {
    NSBezierPath *box=[NSBezierPath bezierPathWithRoundedRect:rect xRadius:8 yRadius:8];[color setFill];[box fill];[[NSColor separatorColor] setStroke];[box stroke];
    NSMutableParagraphStyle *headingStyle=[NSMutableParagraphStyle new];headingStyle.lineBreakMode=NSLineBreakByTruncatingTail;
    NSDictionary *heading=@{NSFontAttributeName:[NSFont systemFontOfSize:11 weight:NSFontWeightSemibold],NSForegroundColorAttributeName:NSColor.labelColor,NSParagraphStyleAttributeName:headingStyle};
    NSDictionary *detail=@{NSFontAttributeName:[NSFont systemFontOfSize:10],NSForegroundColorAttributeName:NSColor.secondaryLabelColor};
    NSString *line=subtitle.length>34?[[subtitle substringToIndex:31] stringByAppendingString:@"…"]:subtitle;
    [NSGraphicsContext saveGraphicsState];NSRectClip(rect);
    [title drawInRect:NSMakeRect(NSMinX(rect)+8,NSMinY(rect)+rect.size.height-24,NSWidth(rect)-16,16) withAttributes:heading];
    [line drawInRect:NSMakeRect(NSMinX(rect)+8,NSMinY(rect)+6,NSWidth(rect)-16,16) withAttributes:detail];
    [NSGraphicsContext restoreGraphicsState];
}
- (void)drawArrowFrom:(NSPoint)from to:(NSPoint)to label:(NSString *)label {
    NSBezierPath *line=[NSBezierPath bezierPath];[line moveToPoint:from];[line lineToPoint:to];line.lineWidth=1.5;[[NSColor.secondaryLabelColor colorWithAlphaComponent:.8] setStroke];[line stroke];
    CGFloat angle=atan2(to.y-from.y,to.x-from.x),length=6;NSPoint left=NSMakePoint(to.x-length*cos(angle-M_PI/6),to.y-length*sin(angle-M_PI/6)),right=NSMakePoint(to.x-length*cos(angle+M_PI/6),to.y-length*sin(angle+M_PI/6));
    NSBezierPath *head=[NSBezierPath bezierPath];[head moveToPoint:left];[head lineToPoint:to];[head lineToPoint:right];[head stroke];
    [label drawAtPoint:NSMakePoint((from.x+to.x)/2-10,(from.y+to.y)/2+4) withAttributes:@{NSFontAttributeName:[NSFont systemFontOfSize:9 weight:NSFontWeightMedium],NSForegroundColorAttributeName:NSColor.secondaryLabelColor}];
}
- (void)drawRect:(NSRect)dirtyRect {
    (void)dirtyRect;[[NSColor.controlBackgroundColor colorWithAlphaComponent:.5] setFill];NSRectFill(self.bounds);
    NSRect source=NSMakeRect(8,42,170,48),condition=NSMakeRect(242,42,184,48),yes=NSMakeRect(508,78,178,48),no=NSMakeRect(508,8,178,48);
    [self drawArrowFrom:NSMakePoint(NSMaxX(source),NSMidY(source)) to:NSMakePoint(NSMinX(condition),NSMidY(condition)) label:@"클릭"];
    [self drawArrowFrom:NSMakePoint(NSMaxX(condition),NSMidY(condition)+5) to:NSMakePoint(NSMinX(yes),NSMidY(yes)) label:@"참"];
    [self drawArrowFrom:NSMakePoint(NSMaxX(condition),NSMidY(condition)-5) to:NSMakePoint(NSMinX(no),NSMidY(no)) label:@"거짓"];
    [self drawCard:source title:self.source.length?self.source:@"현재 버튼" subtitle:@"선택지 클릭" color:[NSColor.controlAccentColor colorWithAlphaComponent:.12]];
    [self drawCard:condition title:@"boolean 조건" subtitle:self.condition.length?self.condition:@"변수를 선택하세요" color:[NSColor.systemOrangeColor colorWithAlphaComponent:.12]];
    [self drawCard:yes title:@"참 · 대화 화면" subtitle:self.trueTarget.length?self.trueTarget:@"화면을 선택하세요" color:[NSColor.systemGreenColor colorWithAlphaComponent:.12]];
    [self drawCard:no title:@"거짓 · 대화 화면" subtitle:self.falseTarget.length?self.falseTarget:@"화면을 선택하세요" color:[NSColor.systemRedColor colorWithAlphaComponent:.10]];
}
@end

@implementation VRGameUIActionEditor {
    NSPopUpButton *_mode,*_intent,*_screen,*_condition,*_trueScreen,*_falseScreen;
    NSTextField *_conditionLabel,*_trueScreenLabel,*_falseScreenLabel;
    NSButton *_upgrade;
    VRGameUIBranchMap *_branchMap;
    VRActionTree *_tree;
    NSDictionary *_context;
    NSInteger _version;
}
- (instancetype)initWithConnection:(NSDictionary *)connection context:(NSDictionary *)context uiVersion:(NSInteger)version {
    if((self=[super initWithTitle:@"버튼 동작" size:NSMakeSize(740,760)])) {
        _context=context;_version=version;
        _mode=VRBehaviorChoices(@[@{@"value":@"none",@"label":@"동작 없음"},@{@"value":@"intent",@"label":@"게임 동작"},@{@"value":@"screen",@"label":@"대화 페이지 이동"},@{@"value":@"branch",@"label":@"조건 대화 분기"},@{@"value":@"actions",@"label":@"행동 목록"}],connection[@"kind"] ?: @"none");
        _mode.identifier=@"ui-onclick-kind";_mode.target=self;_mode.action=@selector(modeChanged:);[self.body addArrangedSubview:_mode];VRFullWidth(_mode,self.body);
        _intent=VRBehaviorChoices(@[@{@"value":@"newGame",@"label":@"새 게임"},@{@"value":@"pause",@"label":@"일시 정지"},@{@"value":@"resume",@"label":@"재개"},@{@"value":@"restart",@"label":@"재시작"},@{@"value":@"returnToTitle",@"label":@"타이틀 복귀"}],connection[@"intent"] ?: @"newGame");
        _intent.identifier=@"ui-onclick-intent";[self.body addArrangedSubview:_intent];VRFullWidth(_intent,self.body);
        NSMutableArray *screenChoices=[NSMutableArray arrayWithObject:@{@"value":@"",@"label":@"대화 페이지 선택…"}];
        for(NSDictionary *item in context[@"screenTargets"] ?: @[]) [screenChoices addObject:@{@"value":item[@"id"] ?: @"",@"label":[NSString stringWithFormat:@"%@ (%@)",item[@"name"] ?: item[@"id"] ?: @"",item[@"id"] ?: @""]}];
        _screen=VRBehaviorChoices(screenChoices,connection[@"screenId"] ?: screenChoices.firstObject[@"value"] ?: @"");
        _screen.identifier=@"ui-onclick-screen";[self.body addArrangedSubview:_screen];VRFullWidth(_screen,self.body);
        NSMutableArray *booleanChoices=[NSMutableArray arrayWithObject:@{@"value":@"",@"label":@"boolean 변수 선택…"}];
        for(NSDictionary *item in context[@"variables"] ?: @[])if([item[@"type"] isEqual:@"boolean"] && ![item[@"scope"] isEqual:@"entity"]){NSString *reference=VRVariableReference(item);[booleanChoices addObject:@{@"value":reference,@"label":[NSString stringWithFormat:@"%@ (%@)",item[@"name"] ?: item[@"id"] ?: @"",reference]}];}
        _conditionLabel=[NSTextField wrappingLabelWithString:@"조건으로 확인할 boolean 변수"];[self.body addArrangedSubview:_conditionLabel];VRFullWidth(_conditionLabel,self.body);
        _condition=VRBehaviorChoices(booleanChoices,connection[@"variable"] ?: @"");_condition.identifier=@"ui-onclick-condition";[self.body addArrangedSubview:_condition];VRFullWidth(_condition,self.body);
        NSMutableArray *branchTargets=[NSMutableArray arrayWithObject:@{@"value":@"",@"label":@"대화 페이지 선택…"}];for(NSDictionary *item in context[@"screenTargets"] ?: @[])[branchTargets addObject:@{@"value":item[@"id"] ?: @"",@"label":[NSString stringWithFormat:@"%@ (%@)",item[@"name"] ?: item[@"id"] ?: @"",item[@"id"] ?: @""]}];
        _trueScreenLabel=[NSTextField wrappingLabelWithString:@"조건이 참이면 열 대화 페이지"];[self.body addArrangedSubview:_trueScreenLabel];VRFullWidth(_trueScreenLabel,self.body);
        _trueScreen=VRBehaviorChoices(branchTargets,connection[@"trueScreenId"] ?: @"");_trueScreen.identifier=@"ui-onclick-true-screen";[self.body addArrangedSubview:_trueScreen];VRFullWidth(_trueScreen,self.body);
        _falseScreenLabel=[NSTextField wrappingLabelWithString:@"조건이 거짓이면 열 대화 페이지"];[self.body addArrangedSubview:_falseScreenLabel];VRFullWidth(_falseScreenLabel,self.body);
        _falseScreen=VRBehaviorChoices(branchTargets,connection[@"falseScreenId"] ?: @"");_falseScreen.identifier=@"ui-onclick-false-screen";[self.body addArrangedSubview:_falseScreen];VRFullWidth(_falseScreen,self.body);
        _branchMap=[[VRGameUIBranchMap alloc] initWithFrame:NSMakeRect(0,0,690,134)];_branchMap.identifier=@"ui-conditional-dialogue-graph";_branchMap.wantsLayer=YES;[self.body addArrangedSubview:_branchMap];VRFullWidth(_branchMap,self.body);[_branchMap.heightAnchor constraintEqualToConstant:134].active=YES;
        for(NSPopUpButton *choice in @[_condition,_trueScreen,_falseScreen]){choice.target=self;choice.action=@selector(branchChanged:);}
        _upgrade=[NSButton checkboxWithTitle:@"UI 형식 2 이상 사용 — 버튼 동작을 저장하고 미리보기에 포함" target:nil action:nil];_upgrade.identifier=@"ui-onclick-version";[self.body addArrangedSubview:_upgrade];
        NSTextField *note=[NSTextField wrappingLabelWithString:@"행동 목록은 최상위 1~16개, 갈래별 0~32개·전체 128개·깊이 8까지입니다. 이벤트·함수 지역값은 없으며 적용 레벨 모두의 공개 참조만 사용합니다. 모든 레벨 적용에서는 game 변수와 프로젝트 공용 함수 중심으로 연결합니다. 변경은 화면 초안에만 반영되며 ‘화면 적용’으로 저장합니다. 프로젝트 형식 13의 실제 플레이·배포는 아직 제한됩니다."];[self.body addArrangedSubview:note];VRFullWidth(note,self.body);
        _tree=[[VRActionTree alloc] initWithActions:connection[@"actions"] ?: @[] levels:context[@"levels"] ?: @[]];
        __weak VRGameUIActionEditor *weak=self;
        _tree.contextProvider=^NSDictionary *(NSString **error){VRGameUIActionEditor *self=weak;if(!self)return nil;NSString *issue=self.contextIssue?self.contextIssue():nil;if(!issue && !self->_context)issue=@"행동 작성 문맥이 없습니다. 저장본을 다시 읽으세요.";if(issue){if(error)*error=issue;return nil;}return self->_context;};
        _tree.reportError=^(NSString *error){[weak showError:error];};[self.body addArrangedSubview:_tree];VRFullWidth(_tree,self.body);[self branchChanged:nil];[self modeChanged:nil];
    }return self;
}
- (void)modeChanged:(id)sender {NSString *kind=_mode.selectedItem.representedObject;BOOL branch=[kind isEqual:@"branch"];_intent.hidden=![kind isEqual:@"intent"];_screen.hidden=![kind isEqual:@"screen"];_conditionLabel.hidden=!branch;_condition.hidden=!branch;_trueScreenLabel.hidden=!branch;_trueScreen.hidden=!branch;_falseScreenLabel.hidden=!branch;_falseScreen.hidden=!branch;_branchMap.hidden=!branch;_tree.hidden=![kind isEqual:@"actions"];NSInteger required=branch?5:[kind isEqual:@"screen"]?4:2;_upgrade.title=required==5?@"UI 형식 5 사용 — 조건 대화 분기 저장·미리보기":required==4?@"UI 형식 4 사용 — 대화 페이지 이동 저장·미리보기":@"UI 형식 2 이상 사용 — 버튼 동작을 저장하고 미리보기에 포함";_upgrade.state=_version>=required?NSControlStateValueOn:NSControlStateValueOff;_upgrade.enabled=_version<required;}
- (NSString *)choiceLabel:(NSPopUpButton *)choice placeholder:(NSString *)placeholder {NSString *label=choice.selectedItem.title ?: @"";return label.length?label:placeholder;}
- (void)branchChanged:(id)sender {NSString *source=_context[@"sourceButton"];_branchMap.source=source.length?[NSString stringWithFormat:@"%@ · %@",_context[@"sourceScreen"] ?: @"화면",source]:@"현재 버튼";_branchMap.condition=[self choiceLabel:_condition placeholder:@"boolean 변수 선택"];_branchMap.trueTarget=[self choiceLabel:_trueScreen placeholder:@"대화 페이지 선택"];_branchMap.falseTarget=[self choiceLabel:_falseScreen placeholder:@"대화 페이지 선택"];_branchMap.accessibilityLabel=[NSString stringWithFormat:@"%@ → %@? 참: %@, 거짓: %@",_branchMap.source,_branchMap.condition,_branchMap.trueTarget,_branchMap.falseTarget];[_branchMap setNeedsDisplay:YES];}
- (void)showError:(NSString *)message {[super showError:message];NSString *kind=_mode.selectedItem.representedObject;NSInteger required=[kind isEqual:@"branch"]?5:[kind isEqual:@"screen"]?4:2;if(_version>=required){_upgrade.state=NSControlStateValueOn;_upgrade.enabled=NO;}}
- (NSDictionary *)draftWithError:(NSString **)error {
    NSString *issue=self.contextIssue?self.contextIssue():nil;if(issue){if(error)*error=issue;return nil;}
    NSString *kind=_mode.selectedItem.representedObject;id connection=NSNull.null;
    if([kind isEqual:@"intent"])connection=@{@"kind":@"intent",@"intent":_intent.selectedItem.representedObject};
    else if([kind isEqual:@"screen"])connection=@{@"kind":@"screen",@"screenId":_screen.selectedItem.representedObject ?: @""};
    else if([kind isEqual:@"branch"])connection=@{@"kind":@"branch",@"variable":_condition.selectedItem.representedObject ?: @"",@"trueScreenId":_trueScreen.selectedItem.representedObject ?: @"",@"falseScreenId":_falseScreen.selectedItem.representedObject ?: @""};
    else if([kind isEqual:@"actions"])connection=@{@"kind":@"actions",@"actions":_tree.actions};
    return VRGameUIConnectionDraft(connection,_version,_upgrade.state==NSControlStateValueOn,_context,error);
}
@end
