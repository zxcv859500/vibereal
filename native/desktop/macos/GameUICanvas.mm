#import "GameUICanvas.h"
#import "GameUIRaster.h"
#import "GameUIPreparation.h"
#import "GameUIGPU.h"
#include "../shared/game_ui_interaction.hpp"
#include <atomic>
#include <cmath>
#include <memory>

using namespace gameuipaint;
@interface VRGameUIInputOverlay : NSView
@property(nonatomic,weak) VRGameUICanvas *canvas;
@end
@interface VRGameUICanvas (Interaction)
- (void)drawGuides;
- (void)pointerDown:(NSEvent *)event;
- (void)pointerDragged:(NSEvent *)event;
- (void)pointerUp:(NSEvent *)event;
- (void)undoCanvas:(id)sender;
- (void)redoCanvas:(id)sender;
@end
@implementation VRGameUIInputOverlay
- (BOOL)isFlipped {return YES;}
- (BOOL)isOpaque {return NO;}
- (BOOL)acceptsFirstResponder {return YES;}
- (BOOL)acceptsFirstMouse:(NSEvent *)event {return YES;}
- (void)drawRect:(NSRect)dirtyRect {[self.canvas drawGuides];}
- (void)mouseDown:(NSEvent *)event {[self.canvas pointerDown:event];}
- (void)mouseDragged:(NSEvent *)event {[self.canvas pointerDragged:event];}
- (void)mouseUp:(NSEvent *)event {[self.canvas pointerUp:event];}
- (void)keyDown:(NSEvent *)event {if(event.keyCode==53){[self.canvas cancelInteraction];return;}[super keyDown:event];}
- (void)cancelOperation:(id)sender {[self.canvas cancelInteraction];}
- (BOOL)resignFirstResponder {[self.canvas cancelInteraction];return [super resignFirstResponder];}
- (void)viewWillMoveToWindow:(NSWindow *)window {if(!window)[self.canvas cancelInteraction];[super viewWillMoveToWindow:window];}
- (BOOL)performKeyEquivalent:(NSEvent *)event {
    if(self.window.firstResponder==self && (event.modifierFlags & NSEventModifierFlagCommand) &&
       !(event.modifierFlags & (NSEventModifierFlagControl|NSEventModifierFlagOption)) && [[event.charactersIgnoringModifiers lowercaseString] isEqual:@"z"]) {
        if(event.modifierFlags & NSEventModifierFlagShift)[self.canvas redoCanvas:nil];else [self.canvas undoCanvas:nil];return YES;
    }return [super performKeyEquivalent:event];
}
@end
@implementation VRGameUICanvas {
    NSTextField *_status;
    NSView *_surface;
    VRGameUIGPU *_gpu;
    NSString *_backend,*_installedBackend;
    NSDictionary *_projection,*_pendingWork;
    NSArray *_images;
    uint64_t _owner;
    gameuischeduler::Ticket _workTicket;
    BOOL _retryScheduled;
    std::shared_ptr<std::atomic<uint64_t>> _generation;
    std::shared_ptr<VRGameUIPrepared> _prepared;
    BOOL _busy,_drained,_closed;
    NSSize _pixels,_points;
    VRGameUIInputOverlay *_overlay;
    NSButton *_undo,*_redo;
    gameuiedit::Interaction _interaction;
    gameuiedit::History _history;
    NSDictionary *_editScreen,*_projectionScreen;
    NSString *_editRevision,*_editProjectRevision,*_projectionRevision,*_projectionProjectRevision,*_selected;
    BOOL _ready,_editable,_backingChanged;
}
- (instancetype)initWithFrame:(NSRect)frame {
    if((self=[super initWithFrame:frame])) {
        self.wantsLayer=YES;self.layer.backgroundColor=[NSColor colorWithSRGBRed:23.0/255 green:27.0/255 blue:34.0/255 alpha:1].CGColor;
        _generation=std::make_shared<std::atomic<uint64_t>>(0);
        _owner=gameuischeduler::nextOwner();
        _surface=[NSView new];_surface.translatesAutoresizingMaskIntoConstraints=NO;[self addSubview:_surface];
        _overlay=[[VRGameUIInputOverlay alloc] initWithFrame:NSZeroRect];_overlay.canvas=self;_overlay.autoresizingMask=NSViewWidthSizable|NSViewHeightSizable;[_surface addSubview:_overlay];
        _overlay.toolTip=@"클릭: 위젯 선택 · Canvas: 이동/8방향 크기 · Row/Column: 순서/오른쪽·아래 크기 · Root: 선택만 · 위치 ±16384, 크기 0~8192 밖은 조작 취소 · Esc: 취소 · 캔버스 초점에서 ⌘Z/⇧⌘Z: 되돌리기/다시 실행. 3포인트를 넘게 드래그한 뒤 놓으면 초안에 반영됩니다. ‘화면 적용’으로 저장하세요.";
        _status=[NSTextField wrappingLabelWithString:@"미리보기 후 위젯을 선택하고 드래그하세요. 변경은 ‘화면 적용’으로 저장합니다."];
        _status.font=[NSFont systemFontOfSize:12];_status.translatesAutoresizingMaskIntoConstraints=NO;[self addSubview:_status];
        _undo=[NSButton buttonWithTitle:@"배치 되돌리기" target:self action:@selector(undoCanvas:)];_redo=[NSButton buttonWithTitle:@"다시 실행" target:self action:@selector(redoCanvas:)];
        NSStackView *history=[NSStackView stackViewWithViews:@[_undo,_redo]];history.spacing=5;history.translatesAutoresizingMaskIntoConstraints=NO;[self addSubview:history];
        history.toolTip=@"캔버스 변경 최대 32개·8 MiB. 폼·계층 편집이나 화면·이미지·기준 크기 변경 시 비워집니다. 같은 화면 적용 후에도 유지하며, 되돌리기는 저장 파일 대신 미적용 초안을 만듭니다. 저장된 프로젝트 되돌리기는 프로젝트 메뉴를 사용하세요.";
        [NSLayoutConstraint activateConstraints:@[[history.leadingAnchor constraintEqualToAnchor:self.leadingAnchor constant:10],[history.bottomAnchor constraintEqualToAnchor:self.bottomAnchor constant:-8],[_status.leadingAnchor constraintEqualToAnchor:self.leadingAnchor constant:10],[_status.trailingAnchor constraintEqualToAnchor:self.trailingAnchor constant:-10],[_status.bottomAnchor constraintEqualToAnchor:history.topAnchor constant:-6],[_surface.leadingAnchor constraintEqualToAnchor:self.leadingAnchor],[_surface.trailingAnchor constraintEqualToAnchor:self.trailingAnchor],[_surface.topAnchor constraintEqualToAnchor:self.topAnchor],[_surface.bottomAnchor constraintEqualToAnchor:_status.topAnchor constant:-8]]];
        [[NSNotificationCenter defaultCenter] addObserver:self selector:@selector(windowResigned:) name:NSWindowDidResignKeyNotification object:nil];
        [self updateHistoryControls];
        _drained=YES;
    }return self;
}
- (void)setBackend:(NSString *)backend {
    if(_closed || [_backend isEqual:backend])return;
    _backend=[backend copy];[self restartPreparation];
}
- (void)layout { [super layout];_overlay.frame=_surface.bounds;NSRect b=[_surface convertRectToBacking:_surface.bounds];NSSize size=NSMakeSize(floor(b.size.width),floor(b.size.height));
    if(_backingChanged || !NSEqualSizes(size,_pixels) || !NSEqualSizes(_surface.bounds.size,_points)){
        _backingChanged=NO;_pixels=size;_points=_surface.bounds.size;[self cancelInteraction];if(_projection)[self restartPreparation];}
}
- (void)viewDidChangeBackingProperties {[super viewDidChangeBackingProperties];_backingChanged=YES;_ready=NO;[self cancelInteraction];[self setNeedsLayout:YES];}
- (void)blank {
    _ready=NO;_interaction.clear();[_overlay setNeedsDisplay:YES];[self updateHistoryControls];
    gameuischeduler::processScheduler().cancel({_owner,_generation->load()});
    ++*_generation;_prepared.reset();_pendingWork=nil;_drained=NO;
    if(!_gpu){_drained=YES;return;}
    __weak VRGameUICanvas *weak=self;
    [_gpu clear:^(BOOL ok,NSString *issue){VRGameUICanvas *self=weak;if(!self||self->_closed)return;self->_drained=YES;
        if(!ok){self->_prepared.reset();self->_pendingWork=nil;self->_status.stringValue=issue?:@"GPU 자원 해제 실패";return;}
        [self publishIfReady];}];
}
- (void)beginPreview {_projection=nil;_images=nil;[self blank];_status.stringValue=@"공통 배치와 GPU 미리보기를 준비하고 있습니다…";}
- (void)invalidateProjection {_projection=nil;_images=nil;[self blank];_status.stringValue=@"초안이 변경되었습니다. 미리보기를 다시 실행하세요.";}
- (void)showIssue:(NSString *)message {_projection=nil;_images=nil;[self blank];_status.stringValue=message?:@"미리보기를 준비하지 못했습니다.";}
- (void)acceptProjection:(NSDictionary *)projection images:(NSArray *)images screen:(NSDictionary *)screen revision:(NSString *)revision projectRevision:(NSString *)projectRevision {
    if(_closed)return;_projection=projection;_images=images?:@[];_projectionScreen=screen;_projectionRevision=revision;_projectionProjectRevision=projectRevision;[self restartPreparation];
}
- (void)restartPreparation {
    if(_closed)return;[self blank];
    if(!_projection)return;
    if(_pixels.width<1 || _pixels.height<1){_status.stringValue=@"캔버스 크기를 기다리고 있습니다…";return;}
    if(_pixels.width>16384 || _pixels.height>16384){_status.stringValue=@"캔버스는 변당 16384 픽셀까지 지원합니다.";return;}
    _status.stringValue=@"GPU 미리보기 자원을 준비하고 있습니다…";
    _pendingWork=@{@"projection":_projection,@"images":_images,@"width":@((uint32_t)_pixels.width),@"height":@((uint32_t)_pixels.height),@"generation":@(_generation->load())};
    _workTicket=gameuischeduler::processScheduler().request({_owner,_generation->load()});
    [self startWorker];
}
- (void)startWorker {
    if(_closed||_busy||!_pendingWork)return;
    NSDictionary *work=_pendingWork;const auto ticket=_workTicket;__weak VRGameUICanvas *weak=self;
    if(!VRPrepareGameUI(ticket,@[work[@"projection"]],work[@"images"],[work[@"width"] unsignedIntValue],[work[@"height"] unsignedIntValue],NO,
        ^(std::shared_ptr<VRGameUIPrepared> result,NSString *issue){
            VRGameUICanvas *view=weak;if(!view)return;view->_busy=NO;
            if(!view->_closed&&gameuischeduler::processScheduler().valid(ticket)){
                if(issue)[view showIssue:issue];else {view->_prepared=result;[view publishIfReady];}}
            [view startWorker];
        })) {
        if(!_retryScheduled){_retryScheduled=YES;dispatch_after(dispatch_time(DISPATCH_TIME_NOW,16*NSEC_PER_MSEC),dispatch_get_main_queue(),^{VRGameUICanvas *view=weak;if(view){view->_retryScheduled=NO;[view startWorker];}});}return;
    }
    _pendingWork=nil;_busy=YES;
}
- (void)publishIfReady {
    if(_closed||!_drained||!_prepared)return;
    NSString *waitingIssue=nil;
    if(![VRGameUIGPU availableForUpload:&waitingIssue]){
        if(waitingIssue){_status.stringValue=waitingIssue;_prepared.reset();return;}
        const uint64_t serial=_generation->load();__weak VRGameUICanvas *weak=self;
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW,10*NSEC_PER_MSEC),dispatch_get_main_queue(),^{VRGameUICanvas *self=weak;if(self && self->_generation->load()==serial)[self publishIfReady];});return;
    }
    // The process gate above distinguishes completed device faults from an
    // unknown fence. Only an explicit new preview may recreate a quiet fault.
    if(![_installedBackend isEqual:_backend] || [_gpu needsRecreation]){[_gpu close];_gpu=nil;_installedBackend=nil;}
    NSString *issue=nil;
    if(!_gpu){_gpu=[[VRGameUIGPU alloc] initWithBackend:_backend error:&issue];
        if(_gpu){_installedBackend=_backend;_gpu.view.frame=_surface.bounds;[_surface addSubview:_gpu.view positioned:NSWindowBelow relativeTo:_overlay];
            __weak VRGameUICanvas *weak=self;_gpu.failed=^(NSString *message){[weak showIssue:message];};
            _gpu.presented=^{[weak installInteraction];};}}
    if(!_gpu || ![_gpu install:_prepared->plan pixels:_prepared->pixels error:&issue]) {
        [self showIssue:issue?:@"GPU 미리보기를 게시하지 못했습니다."];return;
    }
    _prepared.reset();_status.stringValue=@"GPU 미리보기 frame 완료를 기다리고 있습니다…";
}
- (void)setDraftScreen:(NSDictionary *)screen revision:(NSString *)revision projectRevision:(NSString *)projectRevision selected:(NSString *)nodeID {
    BOOL same=[_editScreen isEqual:screen] && [_editRevision isEqual:revision] && [_editProjectRevision isEqual:projectRevision];
    if(!same){_ready=NO;_interaction.clear();}
    _editScreen=screen;_editRevision=[revision copy];_editProjectRevision=[projectRevision copy];_selected=[nodeID copy];
    if(_interaction.installed() && _interaction.selected()!=(_selected.UTF8String ?: ""))_interaction.select(_selected.UTF8String ?: "");
    [_overlay setNeedsDisplay:YES];[self updateHistoryControls];
}
- (void)installInteraction {
    if(_closed || !_projection || ![_projectionScreen isEqual:_editScreen] || ![_projectionRevision isEqual:_editRevision] || ![_projectionProjectRevision isEqual:_editProjectRevision])return;
    try {
        double scale=self.window.backingScaleFactor;if(!std::isfinite(scale)||scale<=0)scale=1;
        _interaction.install(VRGameUIJSON(_editScreen),VRGameUIJSON(_projection),{_pixels.width,_pixels.height,scale},_selected.UTF8String ?: "");
        _ready=YES;_status.stringValue=[NSString stringWithFormat:@"%@ · 선택/드래그 → 초안 반영 · ‘화면 적용’으로 저장",[_backend uppercaseString]];
    }catch(const std::exception &e){_ready=NO;_interaction.clear();_status.stringValue=[NSString stringWithUTF8String:e.what()] ?: @"캔버스 조작을 준비하지 못했습니다.";}
    [_overlay setNeedsDisplay:YES];[self updateHistoryControls];
}
- (void)updateHistoryControls {
    BOOL undo=NO,redo=NO;
    if(!_closed && _editable && _editScreen)try {auto current=VRGameUIJSON(_editScreen);undo=_history.canUndo(current);redo=_history.canRedo(current);}catch(const std::exception &){}
    _undo.enabled=undo;_redo.enabled=redo;
}
- (void)clearHistory {_history.clear();[self cancelInteraction];[self updateHistoryControls];}
- (BOOL)hasInputFocus {return self.window.isKeyWindow && self.window.firstResponder==_overlay;}
- (void)setEditingEnabled:(BOOL)enabled {_editable=enabled;if(!enabled)[self cancelInteraction];[self updateHistoryControls];}
- (void)cancelInteraction {_interaction.cancel();[_overlay setNeedsDisplay:YES];}
- (void)windowResigned:(NSNotification *)note {if(note.object==self.window)[self cancelInteraction];}
- (NSPoint)pixelPoint:(NSEvent *)event {
    NSPoint p=[_overlay convertPoint:event.locationInWindow fromView:nil];NSSize s=_overlay.bounds.size;
    return NSMakePoint(s.width>0 ? p.x*_pixels.width/s.width : -1,s.height>0 ? p.y*_pixels.height/s.height : -1);
}
- (void)drawGuides {
    if(!_ready || !_interaction.installed() || _pixels.width<=0 || _pixels.height<=0)return;
    NSSize s=_overlay.bounds.size;
    for(const auto &g:_interaction.guides()) {
        [[NSColor colorWithSRGBRed:g.color[0] green:g.color[1] blue:g.color[2] alpha:g.color[3]] setFill];
        NSRectFill(NSMakeRect(g.rect.x*s.width/_pixels.width,g.rect.y*s.height/_pixels.height,g.rect.width*s.width/_pixels.width,g.rect.height*s.height/_pixels.height));
    }
}
- (BOOL)prepareInteraction {
    if(_closed || !_editable || !_ready || !_interaction.installed())return NO;
    const uint64_t serial=_generation->load();NSString *revision=_editRevision;
    if(!self.willInteract || !self.willInteract())return NO;
    // Focus/IME commits can invalidate the projection inside willInteract.
    if(!_ready || !_interaction.installed() || serial!=_generation->load() || ![_editRevision isEqual:revision])return NO;
    return YES;
}
- (void)pointerDown:(NSEvent *)event {
    [self cancelInteraction];if(![self prepareInteraction])return;
    [self.window makeFirstResponder:_overlay];NSPoint p=[self pixelPoint:event];
    try {
        _interaction.begin(p.x,p.y);NSString *node=[NSString stringWithUTF8String:_interaction.selected().c_str()] ?: @"";
        if(![node isEqual:_selected]) {
            if(!self.selectNode || !self.selectNode(node)){_interaction.cancel();_interaction.select(_selected.UTF8String ?: "");}
            else _selected=node;
        }
    }catch(const std::exception &e){[self interactionFailed:e.what()];}
    [_overlay setNeedsDisplay:YES];
}
- (void)pointerDragged:(NSEvent *)event {
    if(!_ready || !_interaction.active())return;NSPoint p=[self pixelPoint:event];
    try {_interaction.move(p.x,p.y);}catch(const std::exception &e){[self interactionFailed:e.what()];}
    [_overlay setNeedsDisplay:YES];
}
- (void)interactionFailed:(const char *)message {
    // message may point into Interaction.error(); copy before cancel clears it.
    NSString *issue=[NSString stringWithUTF8String:message] ?: @"캔버스 조작을 취소했습니다.";[self cancelInteraction];
    if(self.interactionMessage)self.interactionMessage(issue);else _status.stringValue=issue;
}
- (NSDictionary *)objectForJSON:(const Json &)value {
    const std::string bytes=value.dump();NSData *data=[NSData dataWithBytes:bytes.data() length:bytes.size()];
    id result=[NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
    return [result isKindOfClass:NSDictionary.class] ? result : nil;
}
- (BOOL)acceptCandidate:(const Json &)candidate before:(const Json &)before {
    NSDictionary *old=[self objectForJSON:before],*next=[self objectForJSON:candidate];
    if(!old || !next || !self.commitScreen)return NO;
    BOOL focused=self.window.firstResponder==_overlay;
    BOOL accepted=self.commitScreen(old,next,_editRevision,_editProjectRevision);
    if(focused && !_closed)[self.window makeFirstResponder:_overlay];return accepted;
}
- (void)pointerUp:(NSEvent *)event {
    if(!_ready || !_interaction.active())return;NSPoint p=[self pixelPoint:event];
    try {
        const Json before=_interaction.snapshot(),after=_interaction.finish(p.x,p.y);
        if(!_interaction.valid()){[self interactionFailed:_interaction.error().c_str()];return;}
        if(!after.is_null() && [self acceptCandidate:after before:before]){
            if(!_history.push(before,after)){
                NSString *issue=@"변경은 반영됐지만 캔버스 취소 기록을 보관하지 못했습니다.";
                if(self.interactionMessage)self.interactionMessage(issue);else _status.stringValue=issue;
            }
            [self updateHistoryControls];
        }
    }catch(const std::exception &e){[self interactionFailed:e.what()];}
    [_overlay setNeedsDisplay:YES];
}
- (void)performHistory:(BOOL)redo {
    if(_interaction.active()){[self cancelInteraction];if(self.interactionMessage)self.interactionMessage(@"진행 중인 드래그를 취소했습니다. 다시 누르면 배치 이력을 되돌립니다.");return;}
    [self cancelInteraction];if(_closed || !_editable || !_editScreen || !self.willInteract){if(self.interactionMessage)self.interactionMessage(@"현재 상태에서는 캔버스 배치 이력을 적용할 수 없습니다.");return;}
    BOOL focused=self.window.firstResponder==_overlay;
    if(!self.willInteract()){if(focused && !_closed)[self.window makeFirstResponder:_overlay];return;}
    try {
        const Json before=VRGameUIJSON(_editScreen);const Json after=redo ? _history.redo(before) : _history.undo(before);
        if(after.is_null() && self.interactionMessage)self.interactionMessage(redo ? @"다시 실행할 캔버스 변경이 없습니다." : @"되돌릴 캔버스 변경이 없습니다.");
        if(!after.is_null() && [self acceptCandidate:after before:before]){
            if(redo)_history.acceptRedo(after);else _history.acceptUndo(after);
        }
    }catch(const std::exception &e){[self interactionFailed:e.what()];}
    if(focused && !_closed)[self.window makeFirstResponder:_overlay];[self updateHistoryControls];
}
- (void)undoCanvas:(id)sender {[self performHistory:NO];}
- (void)redoCanvas:(id)sender {[self performHistory:YES];}
- (void)close {
    if(_closed)return;[self cancelInteraction];_ready=NO;_interaction.clear();_history.clear();_closed=YES;gameuischeduler::processScheduler().cancel({_owner,_generation->load()});++*_generation;_pendingWork=nil;_prepared.reset();_projection=nil;_images=nil;[_gpu close];_gpu=nil;
    self.willInteract=nil;self.selectNode=nil;self.commitScreen=nil;self.interactionMessage=nil;[[NSNotificationCenter defaultCenter] removeObserver:self];
}
- (void)dealloc {[[NSNotificationCenter defaultCenter] removeObserver:self];gameuischeduler::processScheduler().cancel({_owner,_generation->load()});++*_generation;[_gpu close];}
@end
