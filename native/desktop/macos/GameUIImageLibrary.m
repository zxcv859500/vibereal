#import "GameUIImageLibrary.h"
#import "GameUIDraft.h"
#import "WorkspaceChrome.h"
#import "BehaviorForms.h"

@implementation VRGameUIImageLibrary {
    NSArray *_images;
    NSTableView *_table;
    NSTextField *_name,*_identity;
    NSMutableArray *_buttons;
    NSString *_selectedID;
    BOOL _reloading,_blocked;
}
- (instancetype)initWithFrame:(NSRect)frame {
    if ((self=[super initWithFrame:frame])) {
        _images=@[]; _buttons=[NSMutableArray array];
        NSStackView *body=VRStack(NSUserInterfaceLayoutOrientationVertical,12); VRFill(body,self,NSEdgeInsetsMake(20,20,20,20));
        [body addArrangedSubview:VRLabel(@"프로젝트 공용 UI 이미지",18,NSFontWeightSemibold)];
        NSTextField *note=[NSTextField wrappingLabelWithString:@"모든 화면이 같은 PNG 라이브러리를 공유합니다. 파일 경로로 가져오며 PNG 내용은 호스트가 검사합니다. 최대 64개, PNG 파일 합계 4 MiB, 변당 2048px, 전체 RGBA 32 MiB입니다. 사용 중인 이미지는 삭제할 수 없습니다."];
        [body addArrangedSubview:note]; VRFullWidth(note,body);
        _table=[NSTableView new]; _table.headerView=nil; _table.delegate=self; _table.dataSource=self;
        NSTableColumn *column=[[NSTableColumn alloc] initWithIdentifier:@"image"]; column.width=700; [_table addTableColumn:column];
        NSScrollView *scroll=[NSScrollView new]; scroll.hasVerticalScroller=YES; scroll.documentView=_table; [body addArrangedSubview:scroll]; VRFullWidth(scroll,body);
        [scroll.heightAnchor constraintGreaterThanOrEqualToConstant:180].active=YES;
        _identity=[NSTextField labelWithString:@"이미지를 선택하세요."]; [body addArrangedSubview:_identity]; VRFullWidth(_identity,body);
        _name=[NSTextField textFieldWithString:@""]; _name.placeholderString=@"이미지 이름 (1~80자)"; _name.delegate=self; _name.identifier=@"ui-image-name"; [_name setAccessibilityLabel:@"UI 이미지 이름"];
        [body addArrangedSubview:_name]; VRFullWidth(_name,body);
        NSStackView *actions=VRStack(NSUserInterfaceLayoutOrientationHorizontal,8); [body addArrangedSubview:actions]; VRFullWidth(actions,body);
        for (NSArray *entry in @[@[@"PNG 가져오기…",@"importPNG:"],@[@"PNG 교체…",@"replacePNG:"],@[@"이름 적용",@"renameImage:"],@[@"이미지 삭제…",@"deleteImage:"]]) {
            NSButton *button=VRBehaviorButton(entry[0],self,NSSelectorFromString(entry[1])); [actions addArrangedSubview:button]; [_buttons addObject:button];
        }
        [actions addArrangedSubview:VRSpacer()];
        [self setBlocked:NO];
    }
    return self;
}
- (void)setBlocked:(BOOL)blocked {
    _blocked=blocked; _table.enabled=!blocked; _name.enabled=!blocked && _selectedID.length;
    for(NSButton *button in _buttons)button.enabled=!blocked && (button.action==@selector(importPNG:) || _selectedID.length);
}
- (void)discardNameDraft { _dirty=NO; _name.stringValue=VRGameUIFind(_images,_selectedID)[@"name"] ?: @""; }
- (void)reloadImages:(NSArray *)images completedType:(NSString *)type {
    _images=images ?: @[];
    if ([type isEqual:@"gameUIImageRename"] || [type isEqual:@"gameUIImageDelete"]) _dirty=NO;
    if (!VRGameUIFind(_images,_selectedID)) { _selectedID=nil; if(!_dirty)_name.stringValue=@""; }
    _reloading=YES; [_table reloadData]; NSInteger index=-1;
    for(NSUInteger i=0;i<_images.count;i++)if([_images[i][@"id"] isEqual:_selectedID])index=i;
    if(index>=0)[_table selectRowIndexes:[NSIndexSet indexSetWithIndex:index] byExtendingSelection:NO]; else [_table deselectAll:nil];
    _reloading=NO;
    if(!_dirty)_name.stringValue=VRGameUIFind(_images,_selectedID)[@"name"] ?: @"";
    _identity.stringValue=_selectedID ?: @"이미지를 선택하거나 PNG를 가져오세요."; [self setBlocked:_blocked];
}
- (NSInteger)numberOfRowsInTableView:(NSTableView *)tableView { return _images.count; }
- (NSView *)tableView:(NSTableView *)tableView viewForTableColumn:(NSTableColumn *)column row:(NSInteger)row {
    return [NSTextField labelWithString:[NSString stringWithFormat:@"%@    ·    %@",_images[row][@"name"],_images[row][@"id"]]];
}
- (void)tableViewSelectionDidChange:(NSNotification *)notification {
    if(_reloading)return; NSInteger row=_table.selectedRow; NSString *next=row>=0 ? _images[row][@"id"] : nil;
    if([next isEqual:_selectedID])return;
    if(_dirty) {
        NSAlert *alert=[NSAlert new]; alert.messageText=@"이미지 이름 초안을 버릴까요?"; alert.informativeText=@"아직 ‘이름 적용’을 누르지 않은 입력이 있습니다."; [alert addButtonWithTitle:@"계속 편집"]; [alert addButtonWithTitle:@"초안 버리기"];
        [alert beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse result){if(result==NSAlertSecondButtonReturn){self->_dirty=NO;[self selectImage:next];}else [self reloadImages:self->_images completedType:nil];}];
    } else [self selectImage:next];
}
- (void)selectImage:(NSString *)identifier { _selectedID=[identifier copy]; _dirty=NO; [self reloadImages:_images completedType:nil]; if(self.changed)self.changed(); }
- (void)controlTextDidChange:(NSNotification *)note { _dirty=YES; if(self.changed)self.changed(); }
- (void)send:(NSDictionary *)command { if(!_blocked && self.submit)self.submit(command); }
- (void)choosePNG:(BOOL)replace {
    if(_blocked || (replace && !_selectedID.length))return;
    NSString *imageID=[_selectedID copy]; NSOpenPanel *panel=[NSOpenPanel openPanel]; panel.allowedFileTypes=@[@"png"]; panel.allowsMultipleSelection=NO; panel.canChooseDirectories=NO;
    panel.message=replace ? @"선택 이미지의 ID와 사용처를 유지하며 PNG를 교체합니다." : @"프로젝트의 공용 UI 이미지로 추가할 PNG를 선택하세요.";
    [panel beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse result){
        if(result!=NSModalResponseOK || self->_blocked)return;
        NSString *path=panel.URL.path;
        if(replace) [self send:@{@"type":@"gameUIImageReplace",@"imageId":imageID,@"path":path}];
        else [self send:@{@"type":@"gameUIImageImport",@"name":path.lastPathComponent.stringByDeletingPathExtension,@"path":path}];
    }];
}
- (void)importPNG:(id)sender { [self choosePNG:NO]; }
- (void)replacePNG:(id)sender { [self choosePNG:YES]; }
- (void)renameImage:(id)sender {
    if(!_selectedID.length)return;
    NSUInteger length=[_name.stringValue lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding]/4;
    if(!length || length>80){if(self.message)self.message(@"이미지 이름은 1~80자여야 합니다.");return;}
    [self send:@{@"type":@"gameUIImageRename",@"imageId":_selectedID,@"name":_name.stringValue}];
}
- (void)deleteImage:(id)sender {
    if(_blocked || !_selectedID.length)return; NSString *identifier=[_selectedID copy];
    NSAlert *alert=[NSAlert new]; alert.messageText=@"공용 이미지를 삭제할까요?"; alert.informativeText=@"저장된 화면에서 사용하는 이미지는 호스트가 삭제를 거부합니다. 아직 저장하지 않은 화면에서 사용했다면 해당 위젯도 수정해야 합니다.";
    [alert addButtonWithTitle:@"취소"]; [alert addButtonWithTitle:@"삭제"];
    [alert beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse result){if(result==NSAlertSecondButtonReturn)[self send:@{@"type":@"gameUIImageDelete",@"imageId":identifier}];}];
}
@end
