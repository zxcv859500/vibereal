#import "GameUIDesigner.h"
#import "GameUIDraft.h"
#import "GameUIForms.h"
#import "GameUIActions.h"
#import "GameUIActionEditor.h"
#import "GameUICanvas.h"
#import "GameUIImageLibrary.h"
#import "WorkspaceChrome.h"
#import "BehaviorForms.h"
#import <float.h>

static void VRGameUIFlowAddRoute(NSMutableDictionary *groups, NSString *source, NSString *target, NSString *kind, NSString *variable) {
    if(!source.length || !target.length)return;
    NSArray *key=@[source,target,kind];NSMutableDictionary *edge=groups[key];
    if(!edge){edge=[@{@"source":source,@"target":target,@"kind":kind,@"count":@0,@"variables":[NSMutableSet set]} mutableCopy];groups[key]=edge;}
    edge[@"count"]=@([edge[@"count"] integerValue]+1);if(variable.length)[edge[@"variables"] addObject:variable];
}
static NSArray *VRGameUIFlowRoutes(NSArray *screens) {
    NSMutableDictionary *groups=[NSMutableDictionary dictionary];
    for(NSDictionary *screen in screens)for(NSDictionary *node in screen[@"nodes"] ?: @[]) {
        if(![node[@"type"] isEqual:@"button"] || ![node[@"onClick"] isKindOfClass:NSDictionary.class])continue;
        NSDictionary *click=node[@"onClick"],*source=screen;NSString *kind=click[@"kind"];
        if([kind isEqual:@"screen"])VRGameUIFlowAddRoute(groups,source[@"id"],click[@"screenId"],@"이동",nil);
        else if([kind isEqual:@"branch"]) {
            VRGameUIFlowAddRoute(groups,source[@"id"],click[@"trueScreenId"],@"참",click[@"variable"]);
            VRGameUIFlowAddRoute(groups,source[@"id"],click[@"falseScreenId"],@"거짓",click[@"variable"]);
        }
    }
    return groups.allValues;
}
static void VRGameUIFlowAddEditableRoute(NSMutableArray *routes,NSString *source,NSString *target,NSString *kind,NSString *variable,NSString *buttonID,NSString *buttonName) {
    if(!source.length || !target.length || !buttonID.length)return;
    [routes addObject:@{@"source":source,@"target":target,@"kind":kind,@"variable":variable ?: @"",@"buttonID":buttonID,@"buttonName":buttonName ?: buttonID}];
}
static NSArray *VRGameUIFlowEditableRoutes(NSArray *screens) {
    NSMutableArray *routes=[NSMutableArray array];
    for(NSDictionary *screen in screens)for(NSDictionary *node in screen[@"nodes"] ?: @[]) {
        if(![node[@"type"] isEqual:@"button"] || ![node[@"onClick"] isKindOfClass:NSDictionary.class])continue;
        NSDictionary *click=node[@"onClick"];NSString *source=screen[@"id"],*buttonID=node[@"id"],*buttonName=node[@"name"] ?: buttonID,*kind=click[@"kind"];
        if([kind isEqual:@"screen"])VRGameUIFlowAddEditableRoute(routes,source,click[@"screenId"],@"이동",nil,buttonID,buttonName);
        else if([kind isEqual:@"branch"]){VRGameUIFlowAddEditableRoute(routes,source,click[@"trueScreenId"],@"참",click[@"variable"],buttonID,buttonName);VRGameUIFlowAddEditableRoute(routes,source,click[@"falseScreenId"],@"거짓",click[@"variable"],buttonID,buttonName);}
    }
    return routes;
}
static NSString *VRGameUIFlowScreenTitle(NSArray *screens,NSString *identifier) {
    for(NSDictionary *screen in screens)if([screen[@"id"] isEqual:identifier])return [NSString stringWithFormat:@"%@ (%@)",screen[@"name"] ?: identifier,identifier];
    return identifier ?: @"";
}
static NSString *VRGameUIFlowRouteLabel(NSDictionary *edge) {
    NSArray *variableNames=[[edge[@"variables"] allObjects] sortedArrayUsingSelector:@selector(compare:)];
    NSString *detail=[variableNames componentsJoinedByString:@", "];
    return [NSString stringWithFormat:@"%@%@ ×%@",edge[@"kind"],detail.length?[@" " stringByAppendingString:detail]:@"",edge[@"count"]];
}
static NSString *VRGameUIFlowSelfLoopLabel(NSArray *routes,NSString *screenID) {
    NSMutableArray *labels=[NSMutableArray array];
    for(NSDictionary *edge in routes)if([edge[@"source"] isEqual:screenID]&&[edge[@"target"] isEqual:screenID])[labels addObject:VRGameUIFlowRouteLabel(edge)];
    return [labels componentsJoinedByString:@" · "];
}
static NSString *VRGameUIFlowRouteDetails(NSArray *screens,NSArray *routes) {
    NSMutableDictionary *names=[NSMutableDictionary dictionary];
    for(NSDictionary *screen in screens){NSString *identifier=screen[@"id"] ?: @"";names[identifier]=[NSString stringWithFormat:@"%@ (%@)",screen[@"name"] ?: identifier,identifier];}
    NSMutableArray *lines=[NSMutableArray array];
    for(NSDictionary *edge in routes){NSString *source=edge[@"source"],*target=edge[@"target"];NSString *label=VRGameUIFlowRouteLabel(edge);[lines addObject:[NSString stringWithFormat:@"%@ → %@ · %@",names[source] ?: source,names[target] ?: target,label]];}
    return lines.count?[lines componentsJoinedByString:@"\n"]:@"표시할 화면 경로가 없습니다.";
}

@interface VRGameUIDialogueFlowView : NSView
@property(nonatomic,copy) NSArray *screens,*routes;
@property(nonatomic,copy) NSString *selectedScreenID;
@end
@implementation VRGameUIDialogueFlowView
- (BOOL)isFlipped { return YES; }
- (NSRect)cardRect:(NSUInteger)index {
    CGFloat column=index%4,row=index/4;
    return NSMakeRect(20+column*232,24+row*112,208,72);
}
- (void)drawCard:(NSDictionary *)screen rect:(NSRect)rect selected:(BOOL)selected outgoing:(NSInteger)outgoing {
    NSColor *fill=selected?[NSColor.controlAccentColor colorWithAlphaComponent:.14]:[NSColor.controlBackgroundColor colorWithAlphaComponent:.92];
    NSBezierPath *box=[NSBezierPath bezierPathWithRoundedRect:rect xRadius:9 yRadius:9];[fill setFill];[box fill];
    [(selected?NSColor.controlAccentColor:NSColor.separatorColor) setStroke];box.lineWidth=selected?2:1;[box stroke];
    NSMutableParagraphStyle *style=[NSMutableParagraphStyle new];style.lineBreakMode=NSLineBreakByTruncatingTail;
    NSDictionary *heading=@{NSFontAttributeName:[NSFont systemFontOfSize:12 weight:NSFontWeightSemibold],NSForegroundColorAttributeName:NSColor.labelColor,NSParagraphStyleAttributeName:style};
    NSDictionary *detail=@{NSFontAttributeName:[NSFont systemFontOfSize:10],NSForegroundColorAttributeName:NSColor.secondaryLabelColor,NSParagraphStyleAttributeName:style};
    NSString *title=screen[@"name"] ?: screen[@"id"] ?: @"화면";
    NSString *modal=[screen[@"modal"] boolValue]?@"모달":@"비모달";
    NSString *subtitle=[NSString stringWithFormat:@"%@ · %@ · %@ · 연결 %@개",screen[@"id"] ?: @"",screen[@"role"] ?: @"",modal,@(outgoing)];
    [NSGraphicsContext saveGraphicsState];NSRectClip(rect);
    [title drawInRect:NSMakeRect(rect.origin.x+9,rect.origin.y+9,rect.size.width-18,20) withAttributes:heading];
    [subtitle drawInRect:NSMakeRect(rect.origin.x+9,rect.origin.y+38,rect.size.width-18,18) withAttributes:detail];
    [NSGraphicsContext restoreGraphicsState];
}
- (void)drawRect:(NSRect)dirtyRect {
    (void)dirtyRect;[[NSColor.controlBackgroundColor colorWithAlphaComponent:.45] setFill];NSRectFill(self.bounds);
    NSMutableDictionary *indices=[NSMutableDictionary dictionary],*outgoing=[NSMutableDictionary dictionary];
    for(NSUInteger i=0;i<self.screens.count;i++){NSString *identifier=self.screens[i][@"id"];if(identifier){indices[identifier]=@(i);outgoing[identifier]=@0;}}
    for(NSDictionary *edge in self.routes){NSString *source=edge[@"source"],*target=edge[@"target"];NSNumber *si=indices[source],*ti=indices[target];if(!si||!ti)continue;
        if([source isEqual:target]){outgoing[source]=@([outgoing[source] integerValue]+[edge[@"count"] integerValue]);continue;}
        NSRect from=[self cardRect:si.unsignedIntegerValue],to=[self cardRect:ti.unsignedIntegerValue];
        NSPoint a=NSMakePoint(NSMidX(from),NSMidY(from)),b=NSMakePoint(NSMidX(to),NSMidY(to));CGFloat dx=b.x-a.x,dy=b.y-a.y;
        if(fabs(dx)>=fabs(dy)){a.x+=dx>=0?NSWidth(from)/2:-NSWidth(from)/2;b.x+=dx>=0?-NSWidth(to)/2:NSWidth(to)/2;}
        else {a.y+=dy>=0?NSHeight(from)/2:-NSHeight(from)/2;b.y+=dy>=0?-NSHeight(to)/2:NSHeight(to)/2;}
        CGFloat angle=atan2(b.y-a.y,b.x-a.x);NSBezierPath *line=[NSBezierPath bezierPath];[line moveToPoint:a];
        [line lineToPoint:b];
        line.lineWidth=1.4;NSString *kind=edge[@"kind"];NSColor *color=[kind isEqual:@"참"]?NSColor.systemGreenColor:[kind isEqual:@"거짓"]?NSColor.systemRedColor:NSColor.controlAccentColor;[color setStroke];[line stroke];
        CGFloat length=6;NSPoint left=NSMakePoint(b.x-length*cos(angle-M_PI/6),b.y-length*sin(angle-M_PI/6)),right=NSMakePoint(b.x-length*cos(angle+M_PI/6),b.y-length*sin(angle+M_PI/6));NSBezierPath *head=[NSBezierPath bezierPath];[head moveToPoint:left];[head lineToPoint:b];[head lineToPoint:right];[head stroke];
        NSString *label=VRGameUIFlowRouteLabel(edge);NSMutableParagraphStyle *routeStyle=[NSMutableParagraphStyle new];routeStyle.lineBreakMode=NSLineBreakByTruncatingTail;
        [label drawInRect:NSMakeRect((a.x+b.x)/2-52,(a.y+b.y)/2-12,104,14) withAttributes:@{NSFontAttributeName:[NSFont systemFontOfSize:9 weight:NSFontWeightMedium],NSForegroundColorAttributeName:color,NSParagraphStyleAttributeName:routeStyle}];
        outgoing[source]=@([outgoing[source] integerValue]+[edge[@"count"] integerValue]);
    }
    for(NSUInteger i=0;i<self.screens.count;i++){NSDictionary *screen=self.screens[i];[self drawCard:screen rect:[self cardRect:i] selected:[screen[@"id"] isEqual:self.selectedScreenID] outgoing:[outgoing[screen[@"id"]] integerValue]];}
    for(NSDictionary *edge in self.routes)if([edge[@"source"] isEqual:edge[@"target"]]){
        NSNumber *index=indices[edge[@"source"]];if(!index)continue;NSRect rect=[self cardRect:index.unsignedIntegerValue];
        NSPoint a=NSMakePoint(NSMaxX(rect)-58,NSMaxY(rect)),b=NSMakePoint(NSMaxX(rect)-14,NSMaxY(rect));NSBezierPath *loop=[NSBezierPath bezierPath];
        [loop moveToPoint:a];[loop curveToPoint:b controlPoint1:NSMakePoint(a.x,a.y+24) controlPoint2:NSMakePoint(b.x,b.y+24)];
        NSColor *color=[edge[@"kind"] isEqual:@"참"]?NSColor.systemGreenColor:[edge[@"kind"] isEqual:@"거짓"]?NSColor.systemRedColor:NSColor.controlAccentColor;[color setStroke];loop.lineWidth=1.4;[loop stroke];
        CGFloat angle=-M_PI/2,length=6;NSPoint left=NSMakePoint(b.x-length*cos(angle-M_PI/6),b.y-length*sin(angle-M_PI/6)),right=NSMakePoint(b.x-length*cos(angle+M_PI/6),b.y-length*sin(angle+M_PI/6));
        NSBezierPath *head=[NSBezierPath bezierPath];[head moveToPoint:left];[head lineToPoint:b];[head lineToPoint:right];[head stroke];
    }
    for(NSUInteger i=0;i<self.screens.count;i++){NSDictionary *screen=self.screens[i];NSString *label=VRGameUIFlowSelfLoopLabel(self.routes,screen[@"id"]);if(!label.length)continue;NSRect rect=[self cardRect:i];[label drawInRect:NSMakeRect(rect.origin.x,NSMaxY(rect)+24,rect.size.width,14) withAttributes:@{NSFontAttributeName:[NSFont systemFontOfSize:9 weight:NSFontWeightMedium],NSForegroundColorAttributeName:NSColor.secondaryLabelColor}];}
}
@end

@interface VRGameUIDialogueFlowDialog : NSWindowController <NSWindowDelegate>
@property(nonatomic,copy) NSString *resultScreenID;
@property(nonatomic,copy) NSString *resultRouteScreenID,*resultButtonID;
- (instancetype)initWithLibrary:(NSDictionary *)library selectedScreenID:(NSString *)selectedScreenID;
- (NSString *)chooseScreen;
@end
@implementation VRGameUIDialogueFlowDialog {
    VRGameUIDialogueFlowView *_flowView;NSPopUpButton *_screenPicker,*_routePicker;NSArray *_editableRoutes;
}
- (instancetype)initWithLibrary:(NSDictionary *)library selectedScreenID:(NSString *)selectedScreenID {
    NSWindow *window=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,1000,670) styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskResizable backing:NSBackingStoreBuffered defer:NO];
    if((self=[super initWithWindow:window])){
        window.title=@"프로젝트 대화 흐름";window.minSize=NSMakeSize(920,560);window.delegate=self;
        NSStackView *root=VRStack(NSUserInterfaceLayoutOrientationVertical,8);VRFill(root,window.contentView,NSEdgeInsetsMake(12,12,12,12));
        NSTextField *hint=[NSTextField wrappingLabelWithString:@"저장된 Game UI의 모든 화면과 버튼 경로를 표시합니다. 경로를 고르면 해당 버튼의 기존 동작 편집기를 엽니다. 적용한 변경은 화면 적용 전까지 초안에만 남습니다."];[root addArrangedSubview:hint];VRFullWidth(hint,root);
        _flowView=[[VRGameUIDialogueFlowView alloc] initWithFrame:NSMakeRect(0,0,948,520)];_flowView.screens=library[@"screens"] ?: @[];_flowView.routes=VRGameUIFlowRoutes(_flowView.screens);_flowView.selectedScreenID=selectedScreenID;
        _editableRoutes=VRGameUIFlowEditableRoutes(_flowView.screens);
        NSScrollView *scroll=[NSScrollView new];scroll.hasVerticalScroller=YES;scroll.hasHorizontalScroller=YES;scroll.borderType=NSBezelBorder;scroll.documentView=_flowView;[root addArrangedSubview:scroll];VRFullWidth(scroll,root);[scroll.heightAnchor constraintGreaterThanOrEqualToConstant:300].active=YES;
        NSTextField *detailsHeading=[NSTextField wrappingLabelWithString:@"전체 경로 상세 · 분기 변수 이름"];[root addArrangedSubview:detailsHeading];VRFullWidth(detailsHeading,root);
        NSTextView *detailsText=[[NSTextView alloc] initWithFrame:NSMakeRect(0,0,948,82)];detailsText.editable=NO;detailsText.selectable=YES;detailsText.font=[NSFont systemFontOfSize:11];detailsText.string=VRGameUIFlowRouteDetails(_flowView.screens,_flowView.routes);detailsText.verticallyResizable=YES;detailsText.horizontallyResizable=NO;detailsText.minSize=NSMakeSize(0,0);detailsText.maxSize=NSMakeSize(FLT_MAX,FLT_MAX);detailsText.textContainer.containerSize=NSMakeSize(0,FLT_MAX);detailsText.textContainer.widthTracksTextView=YES;
        NSScrollView *detailsScroll=[NSScrollView new];detailsScroll.hasVerticalScroller=YES;detailsScroll.borderType=NSBezelBorder;detailsScroll.documentView=detailsText;[root addArrangedSubview:detailsScroll];VRFullWidth(detailsScroll,root);[detailsScroll.heightAnchor constraintEqualToConstant:82].active=YES;
        NSStackView *pickers=VRStack(NSUserInterfaceLayoutOrientationHorizontal,8);[root addArrangedSubview:pickers];VRFullWidth(pickers,root);
        [pickers addArrangedSubview:VRLabel(@"화면",11,NSFontWeightMedium)];_screenPicker=VRBehaviorChoices(@[],@"");
        for(NSDictionary *screen in _flowView.screens){NSString *identifier=screen[@"id"] ?: @"";NSString *title=[NSString stringWithFormat:@"%@ (%@)",screen[@"name"] ?: identifier,identifier];[_screenPicker addItemWithTitle:title];_screenPicker.itemArray.lastObject.representedObject=identifier;}
        if(selectedScreenID.length)for(NSMenuItem *item in _screenPicker.itemArray)if([item.representedObject isEqual:selectedScreenID]){[_screenPicker selectItem:item];break;}_screenPicker.target=self;_screenPicker.action=@selector(selectionChanged:);[pickers addArrangedSubview:_screenPicker];
        [pickers addArrangedSubview:VRLabel(@"경로",11,NSFontWeightMedium)];_routePicker=VRBehaviorChoices(@[],@"");
        for(NSDictionary *route in _editableRoutes){NSString *source=VRGameUIFlowScreenTitle(_flowView.screens,route[@"source"]),*target=VRGameUIFlowScreenTitle(_flowView.screens,route[@"target"]);NSString *title=[NSString stringWithFormat:@"%@ · %@ (%@) → %@ · %@%@",source,route[@"buttonName"],route[@"buttonID"],target,route[@"kind"],[route[@"variable"] length]?[NSString stringWithFormat:@" (%@)",route[@"variable"]]:@""];[_routePicker addItemWithTitle:title];_routePicker.itemArray.lastObject.representedObject=route;}
        [pickers addArrangedSubview:_routePicker];
        NSStackView *actions=VRStack(NSUserInterfaceLayoutOrientationHorizontal,8);[root addArrangedSubview:actions];VRFullWidth(actions,root);
        [actions addArrangedSubview:VRSpacer()];[actions addArrangedSubview:VRBehaviorButton(@"닫기",self,@selector(cancel:))];NSButton *editRoute=VRBehaviorButton(@"선택 경로 편집",self,@selector(editSelectedRoute:));editRoute.enabled=_editableRoutes.count>0;[actions addArrangedSubview:editRoute];[actions addArrangedSubview:VRBehaviorButton(@"선택 화면 편집",self,@selector(openSelected:))];
    }return self;
}
- (void)selectionChanged:(id)sender {_flowView.selectedScreenID=_screenPicker.selectedItem.representedObject;[_flowView setNeedsDisplay:YES];}
- (void)editSelectedRoute:(id)sender {NSDictionary *route=_routePicker.selectedItem.representedObject;if(!route){NSBeep();return;}self.resultRouteScreenID=route[@"source"];self.resultButtonID=route[@"buttonID"];[self.window orderOut:sender];[NSApp stopModal];}
- (void)cancel:(id)sender {[self.window orderOut:sender];[NSApp stopModal];}
- (void)openSelected:(id)sender {NSString *identifier=_screenPicker.selectedItem.representedObject;if(!identifier.length){NSBeep();return;}self.resultScreenID=identifier;[self.window orderOut:sender];[NSApp stopModal];}
- (NSString *)chooseScreen {[self.window center];[NSApp runModalForWindow:self.window];[self.window orderOut:nil];return self.resultScreenID;}
- (void)windowWillClose:(NSNotification *)notification {(void)notification;[NSApp stopModal];}
@end

@implementation VRGameUIDesigner {
    VRGameUIDraft *_draft;
    NSTableView *_screens;
    NSOutlineView *_tree;
    NSStackView *_screenPage,*_details,*_actions;
    VRGameUIForm *_screenForm,*_nodeForm;
    VRGameUIActionEditor *_actionEditor;
    VRGameUICanvas *_canvas;
    VRGameUIImageLibrary *_images;
    NSPopUpButton *_role,*_nodeType;
    NSTextField *_status,*_referenceWidth,*_referenceHeight;
    NSButton *_apply,*_reload,*_flowMap;
    NSString *_nodeID,*_draftRevision;
    NSDictionary *_preview;
    NSArray *_listedScreens,*_previewImages;
    NSMutableArray *_questDataDraft;
    NSString *_questDataDraftRevision;
    BOOL _formTouched,_referenceTouched,_reloading;
}
- (instancetype)initWithState:(NSDictionary *)state {
    NSWindow *window=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,1240,820) styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskMiniaturizable|NSWindowStyleMaskResizable backing:NSBackingStoreBuffered defer:NO];
    if((self=[super initWithWindow:window])) {
        _draft=[[VRGameUIDraft alloc] initWithState:state]; _draftRevision=VRGameUIID(@"draft_");
        window.title=@"게임 UI — Vibereal Studio"; window.minSize=NSMakeSize(1080,720); window.delegate=self; window.releasedWhenClosed=NO;
        NSStackView *body=VRStack(NSUserInterfaceLayoutOrientationVertical,10); VRFill(body,window.contentView,NSEdgeInsetsMake(12,12,12,12));
        NSStackView *top=VRStack(NSUserInterfaceLayoutOrientationHorizontal,7); [body addArrangedSubview:top]; VRFullWidth(top,body);
        [top addArrangedSubview:VRLabel(@"게임 UI",18,NSFontWeightSemibold)]; [top addArrangedSubview:VRSpacer()];
        [top addArrangedSubview:VRLabel(@"기준 해상도",11,NSFontWeightMedium)];
        _referenceWidth=[NSTextField textFieldWithString:@""]; _referenceHeight=[NSTextField textFieldWithString:@""];
        _referenceWidth.identifier=@"ui-reference-width"; _referenceHeight.identifier=@"ui-reference-height";
        _referenceWidth.delegate=self; _referenceHeight.delegate=self;
        for(NSTextField *input in @[_referenceWidth,_referenceHeight]){[input.widthAnchor constraintEqualToConstant:62].active=YES;[top addArrangedSubview:input];}
        [top addArrangedSubview:VRBehaviorButton(@"해상도 적용",self,@selector(applyReference:))];
        _reload=VRBehaviorButton(@"저장본 다시 읽기",self,@selector(reloadSaved:)); [top addArrangedSubview:_reload];
        NSTabView *tabs=[NSTabView new]; [body addArrangedSubview:tabs]; VRFullWidth(tabs,body);
        NSTabViewItem *screensTab=[[NSTabViewItem alloc] initWithIdentifier:@"screens"]; screensTab.label=@"화면 · 위젯";
        _screenPage=VRStack(NSUserInterfaceLayoutOrientationHorizontal,12); _screenPage.alignment=NSLayoutAttributeTop; screensTab.view=_screenPage; [tabs addTabViewItem:screensTab];
        NSStackView *left=VRStack(NSUserInterfaceLayoutOrientationVertical,7); [_screenPage addArrangedSubview:left]; [left.widthAnchor constraintEqualToConstant:240].active=YES;
        [left.heightAnchor constraintEqualToAnchor:_screenPage.heightAnchor].active=YES;
        [left addArrangedSubview:VRLabel(@"화면 목록",13,NSFontWeightSemibold)];
        _screens=[NSTableView new]; _screens.delegate=self; _screens.dataSource=self; _screens.headerView=nil;
        NSTableColumn *screenColumn=[[NSTableColumn alloc] initWithIdentifier:@"screen"]; screenColumn.width=230; [_screens addTableColumn:screenColumn];
        NSScrollView *screenScroll=[self tableScroll:_screens]; [left addArrangedSubview:screenScroll]; VRFullWidth(screenScroll,left); [screenScroll.heightAnchor constraintEqualToConstant:128].active=YES;
        NSStackView *create=VRStack(NSUserInterfaceLayoutOrientationHorizontal,4); [left addArrangedSubview:create]; VRFullWidth(create,left);
        _role=VRBehaviorChoices(@[@"title",@"hud",@"pause",@"overlay"],@"title"); [create addArrangedSubview:_role]; [create addArrangedSubview:VRBehaviorButton(@"새 화면",self,@selector(createScreen:))];
        NSStackView *dialogueCreate=VRStack(NSUserInterfaceLayoutOrientationHorizontal,4); [left addArrangedSubview:dialogueCreate]; VRFullWidth(dialogueCreate,left);
        [dialogueCreate addArrangedSubview:VRBehaviorButton(@"대화 화면 템플릿 만들기",self,@selector(createDialogueScreen:))];
        NSStackView *questData=VRStack(NSUserInterfaceLayoutOrientationHorizontal,4); [left addArrangedSubview:questData]; VRFullWidth(questData,left);
        [questData addArrangedSubview:VRBehaviorButton(@"퀘스트·보상 데이터",self,@selector(editQuestData:))];
        NSStackView *screenActions=VRStack(NSUserInterfaceLayoutOrientationHorizontal,4); [left addArrangedSubview:screenActions];
        [screenActions addArrangedSubview:VRBehaviorButton(@"복제",self,@selector(duplicateScreen:))]; [screenActions addArrangedSubview:VRBehaviorButton(@"삭제…",self,@selector(deleteScreen:))];
        [left addArrangedSubview:VRLabel(@"위젯 계층 · 위에서 아래로 그리기",12,NSFontWeightSemibold)];
        _tree=[NSOutlineView new]; _tree.delegate=self; _tree.dataSource=self; _tree.headerView=nil; _tree.indentationPerLevel=12;
        NSTableColumn *nodeColumn=[[NSTableColumn alloc] initWithIdentifier:@"node"]; nodeColumn.width=230; [_tree addTableColumn:nodeColumn]; _tree.outlineTableColumn=nodeColumn;
        NSScrollView *treeScroll=[self tableScroll:_tree]; [left addArrangedSubview:treeScroll]; VRFullWidth(treeScroll,left); [treeScroll.heightAnchor constraintGreaterThanOrEqualToConstant:120].active=YES;
        NSStackView *nodeCreate=VRStack(NSUserInterfaceLayoutOrientationHorizontal,4); [left addArrangedSubview:nodeCreate]; VRFullWidth(nodeCreate,left);
        _nodeType=VRBehaviorChoices(@[@"text",@"image",@"button",@"container"],@"text"); [nodeCreate addArrangedSubview:_nodeType]; [nodeCreate addArrangedSubview:VRBehaviorButton(@"위젯 추가",self,@selector(addNode:))];
        NSStackView *nodeActions=VRStack(NSUserInterfaceLayoutOrientationHorizontal,4); [left addArrangedSubview:nodeActions];
        [nodeActions addArrangedSubview:VRBehaviorButton(@"↑",self,@selector(moveUp:))]; [nodeActions addArrangedSubview:VRBehaviorButton(@"↓",self,@selector(moveDown:))]; [nodeActions addArrangedSubview:VRBehaviorButton(@"계층 삭제…",self,@selector(deleteNode:))];
        _canvas=[[VRGameUICanvas alloc] initWithFrame:NSZeroRect]; [_screenPage addArrangedSubview:_canvas]; [_canvas.widthAnchor constraintGreaterThanOrEqualToConstant:260].active=YES; [_canvas.heightAnchor constraintEqualToAnchor:_screenPage.heightAnchor].active=YES;
        [_canvas setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
        _details=VRStack(NSUserInterfaceLayoutOrientationVertical,14); NSScrollView *details=VRBehaviorScroll(_details); [_screenPage addArrangedSubview:details]; [details.widthAnchor constraintEqualToConstant:340].active=YES; [details.heightAnchor constraintEqualToAnchor:_screenPage.heightAnchor].active=YES;
        NSTabViewItem *imagesTab=[[NSTabViewItem alloc] initWithIdentifier:@"images"]; imagesTab.label=@"공용 PNG 이미지";
        _images=[[VRGameUIImageLibrary alloc] initWithFrame:NSZeroRect]; imagesTab.view=_images; [tabs addTabViewItem:imagesTab];
        __weak VRGameUIDesigner *weak=self;
        _canvas.willInteract=^BOOL{return [weak prepareCanvasInteraction];};
        _canvas.selectNode=^BOOL(NSString *node){return [weak selectCanvasNode:node];};
        _canvas.commitScreen=^BOOL(NSDictionary *before,NSDictionary *after,NSString *revision,NSString *projectRevision){return [weak acceptCanvasScreen:after replacing:before revision:revision projectRevision:projectRevision];};
        _canvas.interactionMessage=^(NSString *message){[weak showMessage:message];};
        _images.submit=^BOOL(NSDictionary *command){return [weak submit:command];}; _images.message=^(NSString *message){[weak showMessage:message];}; _images.changed=^{[weak invalidatePreview];[weak updateControls];};
        _status=[NSTextField wrappingLabelWithString:@""]; _status.font=[NSFont systemFontOfSize:12]; [body addArrangedSubview:_status]; VRFullWidth(_status,body);
        _actions=VRStack(NSUserInterfaceLayoutOrientationHorizontal,8); [body addArrangedSubview:_actions]; VRFullWidth(_actions,body);
        [_actions addArrangedSubview:VRBehaviorButton(@"폼 반영",self,@selector(refreshForms:))];
        NSButton *preview=VRBehaviorButton(@"미리보기",self,@selector(preview:));
        preview.toolTip=@"미리보기 후 클릭·드래그로 선택/이동/크기/행·열 순서를 편집합니다. Root는 선택만, 범위를 넘는 드래그는 초안을 보존합니다. 변경은 ‘화면 적용’으로 저장합니다. 이미지·글자 텍스처는 패딩 포함 총 32 MiB, 준비 메모리 128 MiB, 최종 글자 크기 4096픽셀까지. PNG 색 프로파일 보정은 적용하지 않습니다. 게임 UI 실행은 후속 기능입니다.";
        [_actions addArrangedSubview:preview];
        _flowMap=VRBehaviorButton(@"대화 흐름 보기",self,@selector(showDialogueFlow:));_flowMap.identifier=@"ui-dialogue-flow-map";_flowMap.toolTip=@"저장된 모든 화면의 페이지 이동과 UI5 참·거짓 경로를 확인하고, 선택한 경로의 원본 버튼 동작을 편집합니다.";[_actions addArrangedSubview:_flowMap];
        [_actions addArrangedSubview:VRLabel(@"저장한 변경은 프로젝트 메뉴의 되돌리기로 취소할 수 있습니다.",11,NSFontWeightRegular)]; [_actions addArrangedSubview:VRSpacer()];
        _apply=VRBehaviorButton(@"화면 적용",self,@selector(applyScreen:)); _apply.identifier=@"game-ui-apply"; [_actions addArrangedSubview:_apply];
        [self reloadViews];
    }
    return self;
}
- (NSScrollView *)tableScroll:(NSTableView *)table { NSScrollView *scroll=[NSScrollView new]; scroll.hasVerticalScroller=YES; scroll.documentView=table; return scroll; }
- (BOOL)hasDraft { return _draft.dirty || _formTouched || _referenceTouched || _images.dirty; }
- (BOOL)hasUnappliedChanges { return [self hasDraft] || _questDataDraft != nil; }
- (void)controlTextDidChange:(NSNotification *)note { _referenceTouched=YES;[self invalidatePreview];[self updateControls]; }
- (void)showMessage:(NSString *)message { _status.stringValue=message ?: @""; }
- (void)setBackend:(NSString *)backend { [_canvas setBackend:backend]; }
- (BOOL)hasCanvasFocus {return [_canvas hasInputFocus];}
- (BOOL)handleCanvasUndo:(BOOL)redo {if(![self hasCanvasFocus])return NO;if(redo)[_canvas redoCanvas:nil];else [_canvas undoCanvas:nil];return YES;}
- (void)markChanged { _formTouched=YES;[self invalidatePreview];[self updateControls]; }
- (void)setControls:(NSView *)view enabled:(BOOL)enabled {
    if([view isKindOfClass:NSControl.class])[(NSControl *)view setEnabled:enabled];
    if([view isKindOfClass:NSTextView.class])[(NSTextView *)view setEditable:enabled];
    for(NSView *child in view.subviews)[self setControls:child enabled:enabled];
}
- (void)updateControls {
    // Keep disconnected/stale drafts readable and editable; only submissions stop.
    [self setControls:_screenPage enabled:!_draft.pending]; [self setControls:_actions enabled:!_draft.pending];
    _apply.enabled=!_draft.pending && !_draft.disconnected && !_draft.stale && !_draft.playing && _draft.screen!=nil;
    _reload.enabled=!_draft.pending && !_draft.disconnected;
    _referenceWidth.enabled=_referenceHeight.enabled=!_draft.pending;
    [_images setBlocked:_draft.pending || _draft.disconnected || _draft.stale || _draft.playing];
    [_canvas setEditingEnabled:!_draft.pending && !_draft.disconnected && !_draft.stale && !_draft.playing && _draft.screen!=nil];
    _flowMap.enabled=!_draft.pending && !_draft.disconnected && !_draft.stale && !_draft.playing && [_draft.library[@"screens"] count]>0;
    self.window.documentEdited=[self hasUnappliedChanges];
}
- (BOOL)flushForms {
    [self.window makeFirstResponder:nil];
    if(!_draft.screen)return YES;
    NSString *error=nil; NSDictionary *screen=[_screenForm valueWithError:&error]; if(!screen){[self showMessage:error];return NO;}
    NSMutableDictionary *updated=VRGameUICopy(screen);
    if(_nodeForm) {
        NSDictionary *node=[_nodeForm valueWithError:&error]; if(!node){[self showMessage:error];return NO;}
        NSMutableArray *nodes=updated[@"nodes"]; for(NSUInteger i=0;i<nodes.count;i++)if([nodes[i][@"id"] isEqual:node[@"id"]]){nodes[i]=node;break;}
    }
    if(![_draft.screen isEqual:updated])[self invalidatePreview];
    [_draft replaceScreen:updated]; _formTouched=NO;
    [_canvas setDraftScreen:_draft.screen revision:_draftRevision projectRevision:_draft.baseRevision selected:_nodeID];
    [self updateControls]; return YES;
}
- (void)reloadViews {
    _reloading=YES;
    _listedScreens=_draft.library[@"screens"];
    [_screens reloadData]; NSInteger selected=-1;
    NSArray *screens=_listedScreens; for(NSUInteger i=0;i<screens.count;i++)if([screens[i][@"id"] isEqual:_draft.screen[@"id"]])selected=i;
    if(selected>=0)[_screens selectRowIndexes:[NSIndexSet indexSetWithIndex:selected] byExtendingSelection:NO];else [_screens deselectAll:nil];
    if(!VRGameUIFind(_draft.screen[@"nodes"],_nodeID))_nodeID=_draft.screen[@"root"];
    [_tree reloadData]; [_tree expandItem:nil expandChildren:YES];
    NSInteger row=[_tree rowForItem:VRGameUIFind(_draft.screen[@"nodes"],_nodeID)]; if(row>=0)[_tree selectRowIndexes:[NSIndexSet indexSetWithIndex:row] byExtendingSelection:NO];
    _reloading=NO;
    for(NSView *view in [_details.arrangedSubviews copy]){[_details removeArrangedSubview:view];[view removeFromSuperview];}
    _screenForm=nil; _nodeForm=nil; __weak VRGameUIDesigner *weak=self;
    if(_draft.screen) {
        [_details addArrangedSubview:VRLabel(_draft.creating ? @"새 화면 · 아직 저장하지 않음" : @"화면 디테일",13,NSFontWeightSemibold)];
        _screenForm=[[VRGameUIForm alloc] initWithScreen:_draft.screen levels:_draft.levels]; _screenForm.changed=^{[weak markChanged];}; [_details addArrangedSubview:_screenForm]; VRFullWidth(_screenForm,_details);
        NSDictionary *node=VRGameUIFind(_draft.screen[@"nodes"],_nodeID);
        if(node){[_details addArrangedSubview:VRDivider(NO)];[_details addArrangedSubview:VRLabel(@"위젯 디테일",13,NSFontWeightSemibold)]; _nodeForm=[[VRGameUIForm alloc] initWithNode:node screen:_draft.screen images:_draft.library[@"images"] bindingOptions:_draft.bindingOptions]; _nodeForm.changed=^{[weak markChanged];};_nodeForm.editButtonActions=^{[weak editButtonActions:nil];};[_details addArrangedSubview:_nodeForm];VRFullWidth(_nodeForm,_details);}
    } else { NSTextField *empty=[NSTextField wrappingLabelWithString:@"역할을 선택하고 ‘새 화면’을 누르세요. title/pause는 입력 차단, hud/overlay는 입력 통과로 시작합니다. 화면을 처음 적용하면 프로젝트 형식이 13으로 바뀌고 현재 빌드의 플레이·배포가 제한됩니다."]; [_details addArrangedSubview:empty];VRFullWidth(empty,_details); }
    if(!_referenceTouched){NSArray *reference=_draft.library[@"referenceSize"]; _referenceWidth.stringValue=[reference[0] description];_referenceHeight.stringValue=[reference[1] description];}
    [_images reloadImages:_draft.library[@"images"] completedType:nil];
    [_canvas setDraftScreen:_draft.screen revision:_draftRevision projectRevision:_draft.baseRevision selected:_nodeID];
    [self updateControls]; [self showMessage:_draft.message];
}
- (NSInteger)numberOfRowsInTableView:(NSTableView *)tableView { return _listedScreens.count; }
- (NSView *)tableView:(NSTableView *)tableView viewForTableColumn:(NSTableColumn *)column row:(NSInteger)row {
    NSDictionary *screen=_listedScreens[row]; return [NSTextField labelWithString:[NSString stringWithFormat:@"%@ · %@",screen[@"name"],screen[@"role"]]];
}
- (NSInteger)outlineView:(NSOutlineView *)outlineView numberOfChildrenOfItem:(id)item { return [self children:item].count; }
- (NSArray *)children:(NSDictionary *)item {
    if(!_draft.screen)return @[]; if(!item){NSDictionary *root=VRGameUIFind(_draft.screen[@"nodes"],_draft.screen[@"root"]);return root ? @[root] : @[];}
    NSMutableArray *rows=[NSMutableArray array];for(NSDictionary *n in _draft.screen[@"nodes"])if([n[@"parent"] isEqual:item[@"id"]])[rows addObject:n];return rows;
}
- (id)outlineView:(NSOutlineView *)outlineView child:(NSInteger)index ofItem:(id)item { return [self children:item][index]; }
- (BOOL)outlineView:(NSOutlineView *)outlineView isItemExpandable:(id)item { return [self children:item].count>0; }
- (NSView *)outlineView:(NSOutlineView *)outlineView viewForTableColumn:(NSTableColumn *)column item:(id)item {
    return [NSTextField labelWithString:[NSString stringWithFormat:@"%@ · %@",item[@"name"],item[@"type"]]];
}
- (BOOL)confirmDiscard:(NSString *)message {
    if(_draft.pending){[self showMessage:@"저장 결과를 확인하는 동안에는 초안을 닫거나 바꿀 수 없습니다."];return NO;}
    if(![self hasDraft])return YES;
    NSAlert *alert=[NSAlert new];alert.messageText=message;alert.informativeText=@"적용하지 않은 화면·필드·이미지 이름 입력은 사라집니다. 저장한 변경은 유지됩니다.";[alert addButtonWithTitle:@"계속 편집"];[alert addButtonWithTitle:@"초안 버리기"];
    return [alert runModal]==NSAlertSecondButtonReturn;
}
- (void)tableViewSelectionDidChange:(NSNotification *)note {
    if(note.object!=_screens || _reloading || _draft.pending)return;NSInteger row=_screens.selectedRow;if(row<0)return;
    if(row>=(NSInteger)_listedScreens.count)return;NSString *identifier=_listedScreens[row][@"id"];if([identifier isEqual:_draft.screen[@"id"]])return;
    if(![self confirmDiscard:@"다른 화면으로 이동할까요?"]){_reloading=YES;NSInteger old=[_listedScreens indexOfObject:VRGameUIFind(_listedScreens,_draft.screen[@"id"])];if(old!=NSNotFound)[_screens selectRowIndexes:[NSIndexSet indexSetWithIndex:old] byExtendingSelection:NO];else [_screens deselectAll:nil];_reloading=NO;return;}
    [_images discardNameDraft];[_draft selectScreen:identifier];_formTouched=_referenceTouched=NO;_nodeID=nil;[self invalidatePreview];[self reloadViews];
}
- (void)outlineViewSelectionDidChange:(NSNotification *)note {
    if(_reloading || _draft.pending)return;NSDictionary *item=[_tree itemAtRow:_tree.selectedRow];if(!item || [item[@"id"] isEqual:_nodeID])return;
    if(![self flushForms]){_reloading=YES;NSInteger old=[_tree rowForItem:VRGameUIFind(_draft.screen[@"nodes"],_nodeID)];if(old>=0)[_tree selectRowIndexes:[NSIndexSet indexSetWithIndex:old] byExtendingSelection:NO];_reloading=NO;return;}
    _nodeID=item[@"id"];[self reloadViews];
}
- (void)invalidatePreview { [_canvas clearHistory];[self invalidateCanvasProjection]; }
- (void)invalidateCanvasProjection { _draftRevision=VRGameUIID(@"draft_");_preview=nil;_previewImages=nil;[_canvas invalidateProjection]; }
- (BOOL)prepareCanvasInteraction {
    if(_draft.pending || _draft.stale || _draft.disconnected || _draft.playing || !_draft.screen)return NO;
    return [self flushForms];
}
- (BOOL)selectCanvasNode:(NSString *)nodeID {
    // willInteract already flushed and revalidated before the pointer began.
    // Flushing again would resign the overlay and cancel this very gesture.
    if(_draft.pending || _draft.stale || _draft.disconnected || _draft.playing || !VRGameUIFind(_draft.screen[@"nodes"],nodeID))return NO;
    _nodeID=[nodeID copy];[self reloadViews];return YES;
}
- (BOOL)acceptCanvasScreen:(NSDictionary *)after replacing:(NSDictionary *)before revision:(NSString *)revision projectRevision:(NSString *)projectRevision {
    if(![self flushForms])return NO;
    if(![revision isEqual:_draftRevision]){[self showMessage:@"필드 입력이 바뀌어 조작을 취소했습니다. 미리보기를 다시 실행하세요."];return NO;}
    NSString *issue=nil;
    if(![_draft acceptCanvasScreen:after replacing:before projectRevision:projectRevision error:&issue]){[self showMessage:issue];return NO;}
    // Rebuild both form snapshots before another flush can restore old rects.
    _formTouched=NO;[self invalidateCanvasProjection];[self reloadViews];[self preview:nil];
    [self showMessage:@"캔버스 변경을 초안에 반영했습니다. ‘화면 적용’으로 저장하세요."];return YES;
}
- (void)createScreen:(id)sender {
    if(![self confirmDiscard:@"새 화면을 만들까요?"])return;
    if([_draft.library[@"screens"] count]>=16){[self showMessage:@"화면은 프로젝트당 16개까지 만들 수 있습니다."];return;}
    [_images discardNameDraft];[_draft createScreen:_role.selectedItem.representedObject];_formTouched=_referenceTouched=NO;_nodeID=nil;[self invalidatePreview];[self reloadViews];
}
- (void)createDialogueScreen:(id)sender {
    if(![self confirmDiscard:@"저장하지 않은 화면 대신 대화 화면 템플릿을 만들까요?"])return;
    if([_draft.library[@"screens"] count]>=16){[self showMessage:@"화면은 프로젝트당 16개까지 만들 수 있습니다."];return;}
    [_images discardNameDraft];_formTouched=_referenceTouched=NO;_nodeID=nil;[self submit:@{@"type":@"gameUIDialogueCreate"}];
}
- (NSDictionary *)questVariableForm:(NSDictionary *)initial {
    NSAlert *alert=[NSAlert new];alert.messageText=initial ? @"퀘스트·보상 변수 수정" : @"퀘스트·보상 변수 추가";alert.informativeText=@"프로젝트 전체에서 공유하는 데이터입니다. 규칙·행동은 기존 행동 편집기에서 연결합니다. 초기값은 JSON으로 입력하세요.";
    [alert addButtonWithTitle:initial ? @"초안에 수정" : @"초안에 추가"];[alert addButtonWithTitle:@"취소"];
    NSView *accessory=[[NSView alloc] initWithFrame:NSMakeRect(0,0,580,210)];
    NSTextField *identifier=[NSTextField textFieldWithString:initial[@"id"] ?: @"questStatus"];
    NSTextField *name=[NSTextField textFieldWithString:initial[@"name"] ?: @"퀘스트 상태"];
    NSPopUpButton *type=[[NSPopUpButton alloc] initWithFrame:NSMakeRect(190,0,370,26) pullsDown:NO];
    for (NSArray *entry in @[@[@"boolean", @"참/거짓"], @[@"number", @"숫자"], @[@"string", @"문자열·상태"], @[@"stringList", @"문자열 목록"]]) {
        [type addItemWithTitle:entry[1]];
        type.lastItem.representedObject = entry[0];
        if ([entry[0] isEqual:initial[@"type"] ?: @"string"])
            [type selectItem:type.lastItem];
    }
    id initialValue=initial[@"initial"] ?: @"미수락";NSData *initialBytes=[NSJSONSerialization dataWithJSONObject:initialValue options:NSJSONWritingFragmentsAllowed error:nil];NSString *initialText=initialBytes?[[NSString alloc] initWithData:initialBytes encoding:NSUTF8StringEncoding]:@"\"미수락\"";
    NSTextField *value=[NSTextField textFieldWithString:initialText];
    id optionsValue=initial[@"options"] ?: @[];NSData *optionsBytes=[NSJSONSerialization dataWithJSONObject:optionsValue options:NSJSONWritingFragmentsAllowed error:nil];NSString *optionsText=optionsBytes?[[NSString alloc] initWithData:optionsBytes encoding:NSUTF8StringEncoding]:@"[]";
    NSTextField *options=[NSTextField textFieldWithString:optionsText];
    NSArray *labels=@[@"변수 ID",@"표시 이름",@"자료형",@"초기 JSON 값",@"문자열 상태 선택지 JSON"];
    NSArray *fields=@[identifier,name,type,value,options];CGFloat ys[]={174,136,98,60,22};
    for(NSUInteger i=0;i<fields.count;i++){NSTextField *label=[NSTextField wrappingLabelWithString:labels[i]];label.frame=NSMakeRect(0,ys[i],180,28);[accessory addSubview:label];NSView *field=fields[i];field.frame=NSMakeRect(190,ys[i],370,28);[accessory addSubview:field];}
    alert.accessoryView=accessory;if([alert runModal]!=NSAlertFirstButtonReturn)return nil;
    NSData *raw=[value.stringValue dataUsingEncoding:NSUTF8StringEncoding],*stateRaw=[options.stringValue dataUsingEncoding:NSUTF8StringEncoding];NSError *error=nil;
    id parsed=raw?[NSJSONSerialization JSONObjectWithData:raw options:NSJSONReadingFragmentsAllowed error:&error]:nil;if(!parsed||error)return nil;
    error=nil;id parsedOptions=stateRaw?[NSJSONSerialization JSONObjectWithData:stateRaw options:NSJSONReadingFragmentsAllowed error:&error]:nil;if(![parsedOptions isKindOfClass:NSArray.class]||error)return nil;
    NSString *selectedType=type.selectedItem.representedObject;if(!selectedType.length)return nil;
    NSMutableDictionary *result=[@{@"id":identifier.stringValue,@"name":name.stringValue,@"type":selectedType,@"initial":parsed} mutableCopy];if([parsedOptions count])result[@"options"]=parsedOptions;return result;
}
- (void)editQuestData:(id)sender {
    if(_draft.pending||_draft.disconnected||_draft.playing){[self showMessage:@"저장 상태와 편집 모드를 확인한 뒤 퀘스트 데이터를 열 수 있습니다."];return;}
    if(![self confirmDiscard:@"저장하지 않은 화면 초안을 버리고 퀘스트·보상 데이터를 편집할까요?"])return;
    [_images discardNameDraft];[_draft reloadSaved];_formTouched=_referenceTouched=NO;_nodeID=nil;[self invalidatePreview];[self reloadViews];
    if(_questDataDraft && ![_questDataDraftRevision isEqual:_draft.baseRevision]){
        NSAlert *conflict=[NSAlert new];conflict.messageText=@"저장 실패 뒤 프로젝트가 바뀌었습니다";conflict.informativeText=@"보존한 퀘스트 데이터 전체 목록을 적용하면 이후 다른 편집에서 추가한 변수를 덮어쓸 수 있습니다. 이전 초안을 계속 편집할까요?";[conflict addButtonWithTitle:@"보존 초안 계속 편집"];[conflict addButtonWithTitle:@"최신 데이터 다시 읽기"];[conflict addButtonWithTitle:@"취소"];
        NSModalResponse choice=[conflict runModal];if(choice==NSAlertSecondButtonReturn){_questDataDraft=nil;_questDataDraftRevision=nil;}else if(choice!=NSAlertFirstButtonReturn)return;
    }
    NSMutableArray *data=_questDataDraft ? [_questDataDraft mutableCopy] : ([_draft.questData mutableCopy] ?: [NSMutableArray array]);NSString *dataRevision=[_draft.baseRevision copy];
    for(;;){
        NSAlert *menu=[NSAlert new];menu.messageText=@"퀘스트·보상 데이터";menu.informativeText=@"공유 변수를 초안에서 추가·수정·삭제합니다. 적용할 때 모든 레벨의 선언을 한 번에 검증합니다. 화면 바인딩은 저장 뒤 갱신됩니다.";
        [menu addButtonWithTitle:@"프로젝트에 적용"];[menu addButtonWithTitle:@"새 변수 추가"];[menu addButtonWithTitle:@"선택 변수 수정"];[menu addButtonWithTitle:@"선택 변수 삭제"];[menu addButtonWithTitle:@"기본 퀘스트 데이터 추가"];[menu addButtonWithTitle:@"취소"];
        NSView *selectorView=[[NSView alloc] initWithFrame:NSMakeRect(0,0,460,32)];NSPopUpButton *selector=[[NSPopUpButton alloc] initWithFrame:NSMakeRect(0,0,450,28) pullsDown:NO];
        for(NSDictionary *item in data){NSString *title=[NSString stringWithFormat:@"%@ · %@ (%@)",item[@"name"],item[@"id"],item[@"type"]];[selector addItemWithTitle:title];selector.lastItem.representedObject=item[@"id"];}if(selector.numberOfItems)[selector selectItemAtIndex:0];[selectorView addSubview:selector];menu.accessoryView=selectorView;
        NSModalResponse response=[menu runModal];if(response==NSAlertFirstButtonReturn){
            NSMutableArray *clean=[NSMutableArray array];for(NSDictionary *item in data){NSMutableDictionary *copy=[item mutableCopy];if([copy[@"options"] isKindOfClass:NSArray.class]&&[copy[@"options"] count]==0)[copy removeObjectForKey:@"options"];[clean addObject:copy];}
            [clean sortUsingComparator:^NSComparisonResult(NSDictionary *a,NSDictionary *b){return[a[@"id"] compare:b[@"id"]];}];
            if(_draft.pending||_draft.disconnected||_draft.stale||_draft.playing||![_draft.baseRevision isEqual:dataRevision]||![_draft.latestRevision isEqual:dataRevision]){_questDataDraft=[clean mutableCopy];_questDataDraftRevision=dataRevision;[self showMessage:@"프로젝트가 편집 중 변경되었습니다. 퀘스트 데이터 초안을 보존했습니다. 최신 상태를 확인한 뒤 다시 적용하세요."];return;}
            _questDataDraft=[clean mutableCopy];_questDataDraftRevision=dataRevision;[self submit:@{@"type":@"gameUIQuestDataSet",@"questData":clean}];return;
        }
        if(response==NSAlertFirstButtonReturn+1){NSDictionary *item=[self questVariableForm:nil];if(item)[data addObject:item];continue;}
        if(response==NSAlertFirstButtonReturn+4){
            NSArray *recipe=@[@{@"id":@"questStatus",@"name":@"퀘스트 상태",@"type":@"string",@"initial":@"미수락",@"options":@[@"미수락",@"진행",@"완료",@"거절"]},@{@"id":@"questLog",@"name":@"퀘스트 일지",@"type":@"stringList",@"initial":@[]},@{@"id":@"coins",@"name":@"코인",@"type":@"number",@"initial":@0}];BOOL conflict=NO;
            for(NSDictionary *item in recipe){NSUInteger found=[data indexOfObjectPassingTest:^BOOL(NSDictionary *old,NSUInteger idx,BOOL *stop){(void)idx;(void)stop;return[old[@"id"] isEqual:item[@"id"]];}];if(found!=NSNotFound&&![data[found] isEqual:item]){conflict=YES;break;}}
            if(conflict){NSAlert *notice=[NSAlert new];notice.messageText=@"기본 데이터 ID가 기존 변수와 겹칩니다";notice.informativeText=@"기존 값을 바꾸지 않았습니다. 초안에 부분 추가하지 않았습니다. ID를 정리한 뒤 다시 시도하세요.";[notice addButtonWithTitle:@"확인"];[notice runModal];continue;}
            for(NSDictionary *item in recipe){NSUInteger found=[data indexOfObjectPassingTest:^BOOL(NSDictionary *old,NSUInteger idx,BOOL *stop){(void)idx;(void)stop;return[old[@"id"] isEqual:item[@"id"]];}];if(found==NSNotFound)[data addObject:item];}continue;
        }
        if(response==NSAlertFirstButtonReturn+2||response==NSAlertFirstButtonReturn+3){
            if(!selector.numberOfItems)continue;NSString *identifier=selector.selectedItem.representedObject;NSUInteger index=[data indexOfObjectPassingTest:^BOOL(NSDictionary *item,NSUInteger idx,BOOL *stop){(void)idx;(void)stop;return[item[@"id"] isEqual:identifier];}];if(index==NSNotFound)continue;
            if(response==NSAlertFirstButtonReturn+3){NSAlert *confirm=[NSAlert new];confirm.messageText=@"선택 변수를 초안에서 삭제할까요?";confirm.informativeText=@"규칙·화면이 참조 중이면 프로젝트에 적용할 때 삭제가 거부됩니다.";[confirm addButtonWithTitle:@"삭제"];[confirm addButtonWithTitle:@"취소"];if([confirm runModal]==NSAlertFirstButtonReturn)[data removeObjectAtIndex:index];continue;}
            NSDictionary *edited=[self questVariableForm:data[index]];if(edited)data[index]=edited;continue;
        }
        _questDataDraft=nil;_questDataDraftRevision=nil;return;
    }
}
- (void)showDialogueFlow:(id)sender {
    if(_draft.pending || _draft.disconnected || _draft.stale || _draft.playing){[self showMessage:@"최신 저장 상태를 읽은 뒤 대화 흐름을 열 수 있습니다."];return;}
    NSArray *screens=_draft.library[@"screens"] ?: @[];if(!screens.count){[self showMessage:@"표시할 저장된 Game UI 화면이 없습니다."];return;}
    if(![self confirmDiscard:@"저장하지 않은 화면 초안을 버리고 저장된 대화 흐름을 볼까요?"])return;
    [_images discardNameDraft];[_draft reloadSaved];NSString *current=_draft.screen[@"id"];_formTouched=_referenceTouched=NO;_nodeID=nil;[self invalidatePreview];[self reloadViews];
    VRGameUIDialogueFlowDialog *dialog=[[VRGameUIDialogueFlowDialog alloc] initWithLibrary:_draft.library selectedScreenID:current];
    NSString *selected=[dialog chooseScreen];if(dialog.resultButtonID.length){NSString *source=dialog.resultRouteScreenID,*button=dialog.resultButtonID;if(!source.length || !button.length)return;[_draft selectScreen:source];_formTouched=_referenceTouched=NO;_nodeID=button;[self invalidatePreview];[self reloadViews];[self editButtonActions:nil];return;}if(!selected || [selected isEqual:current])return;
    [_draft selectScreen:selected];_formTouched=_referenceTouched=NO;_nodeID=nil;[self invalidatePreview];[self reloadViews];[self showMessage:@"대화 흐름에서 선택한 저장 화면을 열었습니다. 버튼 동작에서 경로를 편집할 수 있습니다."];
}
- (void)duplicateScreen:(id)sender {
    if(!_draft.screen || ![self flushForms])return;
    if([_draft.library[@"screens"] count]>=16){[self showMessage:@"화면은 프로젝트당 16개까지 만들 수 있습니다."];return;}
    [_draft duplicateScreen];[self invalidatePreview];[self reloadViews];
}
- (void)deleteScreen:(id)sender {
    if(!_draft.screen || _draft.pending)return;NSString *identifier=_draft.screen[@"id"];
    if(![self confirmDiscard:@"화면 초안을 버리고 삭제할까요?"])return;
    if(_draft.creating){[_draft reloadSaved];_formTouched=NO;[self invalidatePreview];[self reloadViews];return;}
    NSAlert *alert=[NSAlert new];alert.messageText=@"이 화면을 프로젝트에서 삭제할까요?";alert.informativeText=@"공용 이미지는 유지됩니다. 적용한 삭제는 프로젝트 되돌리기로 복구할 수 있습니다.";[alert addButtonWithTitle:@"취소"];[alert addButtonWithTitle:@"삭제"];
    if([alert runModal]==NSAlertSecondButtonReturn)[self submit:@{@"type":@"gameUIScreenDelete",@"screenId":identifier}];
}
- (void)addNode:(id)sender {
    if(!_draft.screen || ![self flushForms])return;NSString *type=_nodeType.selectedItem.representedObject;NSString *image=[_draft.library[@"images"] firstObject][@"id"];
    if([type isEqual:@"image"] && !image){[self showMessage:@"‘공용 PNG 이미지’ 탭에서 먼저 이미지를 가져오세요."];return;}
    NSString *node=[_draft addNode:type imageID:image parent:_nodeID];if(!node){[self showMessage:@"화면당 위젯은 Root 포함 256개, 계층은 16단계까지입니다. 더 얕은 Container를 선택하세요."];return;}_nodeID=node;[self invalidatePreview];[self reloadViews];
}
- (void)deleteNode:(id)sender {
    if(!_nodeID || [_nodeID isEqual:_draft.screen[@"root"]] || ![self flushForms])return;
    NSAlert *alert=[NSAlert new];alert.messageText=@"선택 위젯과 모든 자식을 삭제할까요?";alert.informativeText=@"화면 초안에서 삭제합니다. ‘화면 적용’ 전에는 ‘저장본 다시 읽기’로 되돌릴 수 있습니다.";[alert addButtonWithTitle:@"취소"];[alert addButtonWithTitle:@"삭제"];
    if([alert runModal]==NSAlertSecondButtonReturn){[_draft deleteNode:_nodeID];_nodeID=nil;[self invalidatePreview];[self reloadViews];}
}
- (void)move:(NSInteger)offset { if([self flushForms] && [_draft moveNode:_nodeID offset:offset]){[self invalidatePreview];[self reloadViews];} }
- (void)moveUp:(id)sender { [self move:-1]; }
- (void)moveDown:(id)sender { [self move:1]; }
- (void)refreshForms:(id)sender { if([self flushForms]){[self reloadViews];[self showMessage:@"필드 값을 화면 초안에 반영했습니다. ‘화면 적용’을 눌러 프로젝트에 저장하세요."];} }
- (void)reloadSaved:(id)sender {
    if(![self confirmDiscard:@"초안을 버리고 최신 저장본을 읽을까요?"])return;
    [_images discardNameDraft];[_draft reloadSaved];_formTouched=_referenceTouched=NO;_nodeID=nil;[self invalidatePreview];[self reloadViews];
}
- (BOOL)submit:(NSDictionary *)command {
    // Image receipts may refresh node choices. Capture all form fields first so
    // an acknowledged image mutation never discards unsubmitted screen input.
    if([command[@"type"] hasPrefix:@"gameUIImage"] && ![self flushForms])return NO;
    NSString *error=nil;NSDictionary *request=[_draft beginCommand:command error:&error];
    if(!request){[self showMessage:error];return NO;}
    error=self.sendCommand ? self.sendCommand(request) : @"호스트에 연결되지 않았습니다.";
    if(error)[_draft failRequest:error];
    if([command[@"type"] isEqual:@"gameUIScreenSet"])[self invalidateCanvasProjection];else [self invalidatePreview];
    [self updateControls];[self showMessage:_draft.message];return error==nil;
}
- (void)applyScreen:(id)sender {
    if(!_draft.screen || ![self flushForms])return;
    NSInteger requiredVersion=[_draft previewUIVersionForScreen:_draft.screen];
    if(requiredVersion>_draft.effectiveUIVersion){
        NSAlert *alert=[NSAlert new];alert.messageText=@"문자열 목록 바인딩에는 UI 형식 3이 필요합니다.";alert.informativeText=@"형식 3은 기존 버튼 동작을 보존하고 문자열 배열을 텍스트 위젯에 표시합니다. 화면을 저장할 때 프로젝트 UI 형식도 3으로 올릴까요?";[alert addButtonWithTitle:@"취소"];[alert addButtonWithTitle:@"UI 형식 3으로 올리기"];
        if([alert runModal]!=NSAlertSecondButtonReturn)return;[_draft promoteStringListUI];[self invalidatePreview];
    }
    NSString *issue=VRGameUIScreenActionsError(_draft.screen,_draft.actionContext,_draft.baseRevision);if(issue){[self showMessage:issue];return;}
    [self submit:@{@"type":@"gameUIScreenSet",@"screen":_draft.screen,@"mode":_draft.creating ? @"create" : @"replace"}];
}
- (NSString *)actionSheetIssue:(NSDictionary *)before revision:(NSString *)revision node:(NSString *)nodeID {
    if(_draft.pending || _draft.stale || _draft.disconnected || _draft.playing || _formTouched || ![revision isEqual:_draft.baseRevision] || ![revision isEqual:_draft.latestRevision] || ![before isEqual:_draft.screen] || ![_nodeID isEqual:nodeID])return @"프로젝트 또는 화면 초안이 바뀌었습니다. 버튼 입력은 보존했습니다. 취소 후 저장 상태를 확인하세요.";return nil;
}
- (void)editButtonActions:(id)sender {
    if(self.window.attachedSheet || ![self flushForms])return;
    NSDictionary *before=_draft.screen;NSString *nodeID=[_nodeID copy],*revision=[_draft.baseRevision copy];
    NSString *issue=[self actionSheetIssue:before revision:revision node:nodeID];if(issue){[self showMessage:issue];return;}
    NSDictionary *node=VRGameUIFind(before[@"nodes"],nodeID);if(![node[@"type"] isEqual:@"button"])return;
    NSMutableDictionary *context=[VRGameUIActionContext(_draft.actionContext,before,revision,&issue) mutableCopy];
    if(context){NSString *screenName=before[@"name"] ?: @"화면",*buttonName=node[@"name"] ?: @"버튼";context[@"sourceScreen"]=[NSString stringWithFormat:@"%@ (%@)",screenName,before[@"id"] ?: @""];context[@"sourceButton"]=[NSString stringWithFormat:@"%@ (%@)",buttonName,nodeID];}
    _actionEditor=[[VRGameUIActionEditor alloc] initWithConnection:node[@"onClick"] context:context uiVersion:_draft.effectiveUIVersion];
    __weak VRGameUIDesigner *weak=self;
    _actionEditor.contextIssue=^NSString *{VRGameUIDesigner *self=weak;return self?[self actionSheetIssue:before revision:revision node:nodeID]:@"게임 UI 편집기가 닫혔습니다.";};
    _actionEditor.submit=^NSString *(NSDictionary *connection){
        VRGameUIDesigner *self=weak;if(!self)return @"게임 UI 편집기가 닫혔습니다.";
        NSString *error=[self actionSheetIssue:before revision:revision node:nodeID];if(error)return error;
        BOOL promoted=self->_draft.promotingUI;
        if(![self->_draft acceptButtonConnection:connection node:nodeID replacing:before projectRevision:revision error:&error])return error;
        if(![before isEqual:self->_draft.screen] || promoted!=self->_draft.promotingUI)[self invalidatePreview];
        [self->_actionEditor finish];[self reloadViews];[self showMessage:@"버튼 동작을 화면 초안에 반영했습니다. ‘화면 적용’으로 저장하세요."];return nil;
    };
    if(issue)[_actionEditor showError:issue];[self.window beginSheet:_actionEditor.window completionHandler:nil];
}
- (void)applyReference:(id)sender {
    if(_draft.pending)return;
    if(_draft.dirty || _formTouched || _images.dirty){[self showMessage:@"기준 해상도를 변경하기 전에 화면·이미지 이름 초안을 적용하거나 저장본을 다시 읽으세요."];return;}
    NSScanner *w=[NSScanner scannerWithString:_referenceWidth.stringValue],*h=[NSScanner scannerWithString:_referenceHeight.stringValue];NSInteger width,height;
    if(![w scanInteger:&width] || !w.isAtEnd || ![h scanInteger:&height] || !h.isAtEnd || width<1 || width>4096 || height<1 || height>4096){[self showMessage:@"기준 너비·높이는 각각 1~4096 정수입니다."];return;}
    [self submit:@{@"type":_draft.libraryExists ? @"gameUIReferenceSet" : @"gameUIInitialize",@"referenceSize":@[@(width),@(height)]}];
}
- (void)preview:(id)sender {
    if(!_draft.screen || ![self flushForms])return;
    if(_draft.pending || _draft.stale || _draft.disconnected || _draft.playing){[self showMessage:@"저장 작업·외부 변경·연결 상태를 확인한 뒤 배치 검사를 요청하세요."];return;}
    NSString *issue=VRGameUIScreenActionsError(_draft.screen,_draft.actionContext,_draft.baseRevision);if(issue){[self showMessage:issue];return;}
    NSArray *reference=_draft.library[@"referenceSize"];
    NSMutableDictionary *request=[@{@"type":@"gameUIPreview",@"baseProjectRevision":_draft.baseRevision,@"uiRequestId":VRGameUIID(@"preview_"),@"screenId":_draft.screen[@"id"],@"width":reference[0],@"height":reference[1],@"variables":@{},@"screen":_draft.screen,@"draftRevision":_draftRevision} mutableCopy];
    NSInteger previewVersion=[_draft previewUIVersionForScreen:_draft.screen];
    if(_draft.promotingUI || previewVersion>_draft.effectiveUIVersion)request[@"uiVersion"]=@(previewVersion);
    NSMutableDictionary *wire=[request mutableCopy];wire[@"ipc"]=@{@"session":@"SSSSSSSSSSSSSSSSSSSSSSSSSS",@"seq":@9007199254740991ULL};NSData *bytes=[NSJSONSerialization dataWithJSONObject:wire options:NSJSONWritingWithoutEscapingSlashes error:nil];
    if(!bytes || bytes.length>3*1024*1024){[self showMessage:@"미리보기 요청이 3 MiB 한도를 넘습니다. 초안을 보존했습니다."];return;}
    // The host's immutable snapshot is retained at this exact request revision.
    // It is never obtained later from a potentially newer state packet.
    _previewImages=_draft.library[@"images"] ?: @[];_preview=request;[_canvas beginPreview];
    NSString *error=self.sendCommand ? self.sendCommand(request) : @"호스트에 연결되지 않았습니다.";
    if(error){_preview=nil;_previewImages=nil;[_canvas showIssue:error];[self showMessage:error];}
}
- (void)receive:(NSDictionary *)packet {
    if([packet[@"type"] isEqual:@"notice"] && _preview && [packet[@"uiRequestId"] isEqual:_preview[@"uiRequestId"]] && ![packet[@"pending"] boolValue]) {
        [_canvas showIssue:packet[@"message"] ?: @"미리보기 요청을 처리하지 못했습니다."];_preview=nil;_previewImages=nil;return;
    }
    if([packet[@"type"] isEqual:@"gameUIPreview"]) {
        if(_preview && [packet[@"uiRequestId"] isEqual:_preview[@"uiRequestId"]] && [packet[@"projectRevision"] isEqual:_draft.baseRevision] && [packet[@"projectRevision"] isEqual:_draft.latestRevision] && [packet[@"screenId"] isEqual:_draft.screen[@"id"]] && [packet[@"draftRevision"] isEqual:_draftRevision]) {
            if(packet[@"error"])[_canvas showIssue:packet[@"error"]];else if([packet[@"projection"] isKindOfClass:NSDictionary.class])[_canvas acceptProjection:packet[@"projection"] images:_previewImages screen:_preview[@"screen"] revision:_preview[@"draftRevision"] projectRevision:_preview[@"baseProjectRevision"]];_preview=nil;_previewImages=nil;
        }return;
    }
    NSString *operation=_draft.request[@"type"];NSDictionary *beforeReceipt=_draft.screen;BOOL applied=[_draft receive:packet];
    if(applied){if([operation isEqual:@"gameUIQuestDataSet"]){_questDataDraft=nil;_questDataDraftRevision=nil;}_formTouched=NO;if([operation isEqual:@"gameUIReferenceSet"] || [operation isEqual:@"gameUIInitialize"])_referenceTouched=NO;[_images reloadImages:_draft.library[@"images"] completedType:operation];
        if([operation isEqual:@"gameUIScreenSet"] && [beforeReceipt isEqual:_draft.screen])[self invalidateCanvasProjection];else [self invalidatePreview];
        [self reloadViews];}
    else {if(_draft.stale || _draft.disconnected || _draft.playing)[self invalidatePreview];[self updateControls];[self showMessage:_draft.message];}
}
- (BOOL)windowShouldClose:(NSWindow *)sender {
    if(self.window.attachedSheet){[self showMessage:@"버튼 동작 창을 적용하거나 취소한 뒤 닫으세요."];return NO;}
    if(_draft.pending){[self showMessage:@"저장 결과를 확인한 뒤 닫으세요."];return NO;}
    if(!_questDataDraft)return [self confirmDiscard:@"게임 UI 창을 닫을까요?"];
    NSAlert *alert=[NSAlert new];alert.messageText=@"저장하지 않은 데이터가 있습니다";alert.informativeText=[self hasDraft]?@"화면·필드 초안과 퀘스트·보상 데이터 초안은 프로젝트에 적용하지 않았습니다. 닫으면 모두 사라집니다.":@"퀘스트·보상 데이터 초안은 프로젝트에 적용하지 않았습니다. 닫으면 이 데이터 목록도 사라집니다.";[alert addButtonWithTitle:@"계속 편집"];[alert addButtonWithTitle:@"초안 버리고 닫기"];
    if([alert runModal]!=NSAlertSecondButtonReturn)return NO;_questDataDraft=nil;_questDataDraftRevision=nil;return YES;
}
- (BOOL)closeIfPermitted { if(![self windowShouldClose:self.window])return NO;[self close];return YES; }
- (void)windowWillClose:(NSNotification *)notification { _preview=nil;_previewImages=nil;[_canvas close];NSWindow *parent=self.window.parentWindow;[parent removeChildWindow:self.window];void(^closed)(void)=self.closed;if(closed)closed(); }
@end
