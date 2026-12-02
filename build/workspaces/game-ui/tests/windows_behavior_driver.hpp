#pragma once
// Win32 controller for native_expression_forms_windows.py.
// Build with -municode -luser32 -lgdi32 -lcomctl32. Every dialog must belong
// to the unique copied helper image supplied by the Python fixture.
#include <windows.h>
#include <commctrl.h>
#include <cstdio>
#include <stdexcept>
#include <string>

void check(bool value, const char *message) { if (!value) throw std::runtime_error(message); }
std::wstring text(HWND w) { wchar_t value[4096]{}; SendMessageW(w,WM_GETTEXT,4096,reinterpret_cast<LPARAM>(value)); return value; }
DWORD ownedPID=0;
std::wstring ownedImage;
HWND wait(const wchar_t *title, const wchar_t *cls=L"Vibereal.BehaviorForm") {
    struct Query {const wchar_t *title,*cls;HWND found=nullptr;} q{title,cls};
    for(int i=0;i<400;++i) {
        EnumWindows([](HWND w,LPARAM p)->BOOL {
            auto &q=*reinterpret_cast<Query*>(p);wchar_t cls[128]{};GetClassNameW(w,cls,128);
            if(!IsWindowVisible(w)||std::wstring(cls)!=q.cls)return TRUE;
            DWORD pid=0;GetWindowThreadProcessId(w,&pid);if(ownedPID&&pid!=ownedPID)return TRUE;
            auto process=OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION,FALSE,pid);if(!process)return TRUE;
            wchar_t image[32768]{};DWORD size=32768;bool match=QueryFullProcessImageNameW(process,0,image,&size)&&!_wcsicmp(image,ownedImage.c_str());CloseHandle(process);
            if(!match||(q.title&&text(w)!=q.title))return TRUE;
            ownedPID=pid;q.found=w;return FALSE;
        },reinterpret_cast<LPARAM>(&q));
        if(q.found)return q.found;Sleep(25);
    }
    std::fwprintf(stderr,L"missing owned dialog: %ls\n",title?title:cls);throw std::runtime_error("dialog did not open");
}
void gone(HWND w) { for (int i=0;i<200 && IsWindow(w);++i) Sleep(25); check(!IsWindow(w),"dialog did not close"); }
void command(HWND w,int id) { PostMessageW(w,WM_COMMAND,id,0); Sleep(40); }
void edit(HWND w,int id,const wchar_t *value) {
    auto control=GetDlgItem(w,id);
    if(!control){std::fprintf(stderr,"edit missing, id=%d\n",id);throw std::runtime_error("edit missing");}
    check(SendMessageW(control,WM_SETTEXT,0,reinterpret_cast<LPARAM>(value))!=0,"edit text not accepted");
}
void select(HWND w,int id,const wchar_t *label) {
    auto control=GetDlgItem(w,id); auto index=SendMessageW(control,CB_FINDSTRINGEXACT,-1,reinterpret_cast<LPARAM>(label));
    check(index>=0,"choice missing"); SendMessageW(control,CB_SETCURSEL,index,0);
}
bool contains(HWND w,const wchar_t *needle) {
    struct Search { const wchar_t *needle; bool found; } query{needle,false};
    EnumChildWindows(w,[](HWND c,LPARAM data)->BOOL { auto &q=*reinterpret_cast<Search*>(data); if(text(c).find(q.needle)!=std::wstring::npos)q.found=true;return TRUE;},reinterpret_cast<LPARAM>(&query));
    return query.found;
}
void awaitText(HWND w,const wchar_t *needle) { for(int i=0;i<200 && !contains(w,needle);++i)Sleep(25);check(contains(w,needle),"expected validation feedback missing"); }
int buttonID(HWND window,const wchar_t *label) {
    struct Search {const wchar_t *label;int id;} query{label,0};
    EnumChildWindows(window,[](HWND w,LPARAM p)->BOOL {
        auto &q=*reinterpret_cast<Search*>(p);wchar_t cls[64]{};GetClassNameW(w,cls,64);
        if(!_wcsicmp(cls,L"BUTTON") && IsWindowVisible(w) && text(w)==q.label)q.id=GetDlgCtrlID(w);
        return TRUE;
    },reinterpret_cast<LPARAM>(&query));return query.id;
}
void pick(HWND w,int id,const wchar_t *label) {select(w,id,label);SendMessageW(w,WM_COMMAND,MAKEWPARAM(id,CBN_SELCHANGE),reinterpret_cast<LPARAM>(GetDlgItem(w,id)));}
void node(HWND w,std::initializer_list<int> path) {
    auto tree=GetDlgItem(w,100);auto item=TreeView_GetRoot(tree);
    for(auto index:path){item=TreeView_GetChild(tree,item);while(index-->0&&item)item=TreeView_GetNextSibling(tree,item);}
    check(item!=nullptr,"expression operand missing");check(TreeView_SelectItem(tree,item)!=FALSE,"expression node selection failed");
}
void actionNode(HWND rule,int index) {
    auto tree=GetDlgItem(rule,21);auto item=TreeView_GetChild(tree,TreeView_GetRoot(tree));
    while(index-->0&&item)item=TreeView_GetNextSibling(tree,item);
    check(item!=nullptr,"action tree node missing");check(TreeView_SelectItem(tree,item)!=FALSE,"action selection failed");
}
void source(HWND w,const wchar_t *mode,const wchar_t *choice=nullptr) {pick(w,201,mode);if(choice)pick(w,203,choice);command(w,210);}
HWND valueEditor(HWND properties,int id=1001) {command(properties,id);return wait(L"값 선택 · 수식 편집",L"Vibereal.ValueEditor");}
HWND actionForm(HWND rule,const wchar_t *type,const wchar_t *var=nullptr,bool editing=false) {
    command(rule,editing?41:40);auto choose=wait(L"행동 선택");select(choose,1000,type);command(choose,1);gone(choose);
    if(var){auto variables=wait(L"변수 선택");select(variables,1000,var);command(variables,1);gone(variables);}
    return wait(type);
}
void signal(HWND manager,const wchar_t *name,const wchar_t *type) {
    command(manager,12);command(manager,30);auto w=wait(L"신호 정의");edit(w,1000,name);select(w,1003,type);command(w,1);gone(w);
}
void signalChoice(const wchar_t *name) {auto w=wait(L"신호 선택");select(w,1000,name);command(w,1);gone(w);}
HWND ruleWindow(){return wait(L"규칙 편집 · 이벤트 → 조건 → 행동");}
void eventChoice(HWND rule,const wchar_t *name){command(rule,11);auto w=wait(L"이벤트 선택");select(w,1000,name);command(w,1);gone(w);}
void emit(HWND rule,const wchar_t *name){command(rule,40);auto w=wait(L"행동 선택");select(w,1000,L"신호 보내기");command(w,1);gone(w);signalChoice(name);}
