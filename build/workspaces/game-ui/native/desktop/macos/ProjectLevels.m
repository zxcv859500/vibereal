#import "ProjectLevels.h"
#import "WorkspaceChrome.h"

@implementation VRProjectLevels {
    NSTableView *_table;
    NSArray *_levels;
    NSString *_active, *_start;
    NSDictionary<NSString *, NSButton *> *_buttons;
    BOOL _editing, _refreshing;
}
- (instancetype)initWithFrame:(NSRect)frame {
    if (!(self = [super initWithFrame:frame])) return nil;
    _table = [NSTableView new];
    _table.identifier = @"project-level-list";
    [_table setAccessibilityLabel:@"프로젝트 레벨 목록"];
    _table.headerView = nil;
    _table.style = NSTableViewStyleFullWidth;
    _table.backgroundColor = VRColor(0x1c2026);
    _table.rowHeight = 27;
    _table.delegate = self;
    _table.dataSource = self;
    _table.allowsEmptySelection = NO;
    [_table addTableColumn:[[NSTableColumn alloc] initWithIdentifier:@"level"]];
    _table.columnAutoresizingStyle = NSTableViewLastColumnOnlyAutoresizingStyle;
    NSScrollView *scroll = [NSScrollView new];
    scroll.hasVerticalScroller = YES;
    scroll.drawsBackground = NO;
    scroll.wantsLayer = YES;
    scroll.layer.cornerRadius = 4;
    scroll.documentView = _table;
    NSMutableDictionary *buttons = [NSMutableDictionary dictionary];
    NSStackView *actions = VRStack(NSUserInterfaceLayoutOrientationVertical, 5);
    for (NSArray *entry in @[@[@"시작 레벨로 지정", @"flag", @"levelStart"],
                             @[@"이름 변경…", @"pencil", @"levelRename"],
                             @[@"복제", @"square.on.square", @"levelDuplicate"],
                             @[@"삭제…", @"trash", @"levelDelete"]]) {
        NSButton *b = [VRActionButton button:entry[0] symbol:entry[1] style:VRSubtleButton target:self action:@selector(perform:)];
        b.identifier = entry[2];
        [b setAccessibilityLabel:entry[0]];
        [b.heightAnchor constraintEqualToConstant:23].active = YES;
        [actions addArrangedSubview:b];
        VRFullWidth(b,actions);
        buttons[entry[2]] = b;
    }
    _buttons = buttons;
    for (NSView *v in @[scroll, actions]) {
        [self addSubview:v];
        v.translatesAutoresizingMaskIntoConstraints = NO;
    }
    [NSLayoutConstraint activateConstraints:@[
        [scroll.leadingAnchor constraintEqualToAnchor:self.leadingAnchor],
        [scroll.topAnchor constraintEqualToAnchor:self.topAnchor],
        [scroll.bottomAnchor constraintEqualToAnchor:self.bottomAnchor],
        [scroll.trailingAnchor constraintEqualToAnchor:actions.leadingAnchor constant:-10],
        [actions.trailingAnchor constraintEqualToAnchor:self.trailingAnchor],
        [actions.topAnchor constraintEqualToAnchor:self.topAnchor],
        [actions.widthAnchor constraintEqualToConstant:116]
    ]];
    return self;
}
- (void)display:(NSArray *)levels active:(NSString *)active start:(NSString *)start editing:(BOOL)editing {
    _refreshing = YES;
    _levels = levels;
    _active = active;
    _start = start;
    _editing = editing;
    _table.enabled = editing;
    [_table reloadData];
    NSUInteger row = [[levels valueForKey:@"id"] indexOfObject:active ?: @""];
    if (row != NSNotFound && row < levels.count) {
        [_table selectRowIndexes:[NSIndexSet indexSetWithIndex:row] byExtendingSelection:NO];
        [_table scrollRowToVisible:row];
    }
    for (NSString *key in _buttons) _buttons[key].enabled = editing && levels.count > 0;
    _buttons[@"levelStart"].enabled = editing && active.length && ![active isEqual:start];
    _buttons[@"levelDelete"].enabled = editing && levels.count > 1;
    _refreshing = NO;
}
- (NSInteger)numberOfRowsInTableView:(NSTableView *)tableView { return _levels.count; }
- (NSView *)tableView:(NSTableView *)table viewForTableColumn:(NSTableColumn *)column row:(NSInteger)row {
    NSDictionary *level = _levels[row];
    BOOL start = [level[@"id"] isEqual:_start];
    NSTableCellView *cell = [NSTableCellView new];
    NSStackView *line = VRStack(NSUserInterfaceLayoutOrientationHorizontal, 8);
    VRFill(line,cell,NSEdgeInsetsMake(0,8,0,9));
    [line addArrangedSubview:VRIconView(@"square.3.layers.3d",12,VRBlue(),15)];
    NSTextField *name = VRLabel(VRString(level[@"name"]),12,NSFontWeightMedium);
    name.lineBreakMode = NSLineBreakByTruncatingTail;
    [name setContentCompressionResistancePriority:350 forOrientation:NSLayoutConstraintOrientationHorizontal];
    [line addArrangedSubview:name];
    [line addArrangedSubview:VRSpacer()];
    if (start) {
        [line addArrangedSubview:VRIconView(@"flag.fill",10,VRColor(0x9bd9af),12)];
        NSTextField *label = VRLabel(@"시작 레벨",10,NSFontWeightMedium);
        label.textColor = VRColor(0x9bd9af);
        [line addArrangedSubview:label];
    }
    cell.textField = name;
    cell.toolTip = name.stringValue;
    return cell;
}
- (void)tableViewSelectionDidChange:(NSNotification *)notification {
    NSInteger row = _table.selectedRow;
    if (_refreshing || !_editing || row < 0 || row >= (NSInteger)_levels.count) return;
    NSString *levelID = _levels[row][@"id"];
    if (![levelID isEqual:_active] && self.action) self.action(@"levelSelect",levelID);
}
- (void)perform:(NSButton *)button {
    NSInteger row = _table.selectedRow;
    if (_editing && button.enabled && row >= 0 && row < (NSInteger)_levels.count && self.action)
        self.action(button.identifier,_levels[row][@"id"]);
}
@end
