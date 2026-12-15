// Real Win32 message-loop harness for transport.cpp. Build with -municode
// -luser32 -lcrypt32 -DVIBEREAL_TRANSPORT_TEST and transport.cpp.
#include "../native/desktop/windows/transport.hpp"
#include <cstdio>
#include <memory>
#include <string>
#include <tlhelp32.h>

Transport transport;
ULONGLONG started;
unsigned ticks = 0, errors = 0, closed = 0, packets = 0;
std::wstring mode;
std::unique_ptr<PacketBatch> held;
bool triggered = false;
HANDLE pausedIO = nullptr, resumeIO = nullptr;
bool cancelling = false, raceFailed = false;
ULONGLONG cancelTime = 0;
std::wstring imagePath(DWORD pid) {
    HANDLE process=OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION,FALSE,pid);
    if(!process)return {};
    wchar_t path[32768]{};DWORD size=32768;
    BOOL ok=QueryFullProcessImageNameW(process,0,path,&size);CloseHandle(process);
    return ok?std::wstring(path,size):std::wstring();
}
DWORD parentProcess(DWORD pid) {
    HANDLE snapshot=CreateToolhelp32Snapshot(TH32CS_SNAPPROCESS,0);
    if(snapshot==INVALID_HANDLE_VALUE)return 0;
    PROCESSENTRY32W entry{};entry.dwSize=sizeof(entry);DWORD parent=0;
    if(Process32FirstW(snapshot,&entry))do {if(entry.th32ProcessID==pid){parent=entry.th32ParentProcessID;break;}}while(Process32NextW(snapshot,&entry));
    CloseHandle(snapshot);return parent;
}
std::wstring normalizedPath(std::wstring value) {
    for(auto &c:value)if(c==L'/')c=L'\\';
    if(value.rfind(L"\\\\?\\",0)==0)value.erase(0,4);
    return value;
}
struct OwnedWindow { const wchar_t *name;std::wstring host;HWND found=nullptr; };
BOOL CALLBACK findOwnedWindow(HWND window,LPARAM context) {
    auto &match=*reinterpret_cast<OwnedWindow*>(context);
    wchar_t name[128]{};GetClassNameW(window,name,128);
    if(std::wstring(name)!=match.name)return TRUE;
    DWORD pid=0;GetWindowThreadProcessId(window,&pid);
    auto parent=normalizedPath(imagePath(parentProcess(pid)));
    if(!parent.empty()&&!_wcsicmp(parent.c_str(),match.host.c_str())){match.found=window;return FALSE;}
    return TRUE;
}
struct FrameSignal { bool player,seen=false; };
BOOL CALLBACK findFrameSignal(HWND child,LPARAM context) {
    auto &signal=*reinterpret_cast<FrameSignal*>(context);
    wchar_t name[32]{},buffer[1024]{};GetClassNameW(child,name,32);
    if(_wcsicmp(name,L"STATIC"))return TRUE;
    if(signal.player && (GetWindowLongPtrW(child,GWL_STYLE)&SS_TYPEMASK)!=SS_RIGHT)return TRUE;
    GetWindowTextW(child,buffer,1024);std::wstring text=buffer;
    if(signal.player)signal.seen=text==L"사용자 정의 게임"||text.rfind(L"수정 ",0)==0||text.rfind(L"남은 시간 ",0)==0;
    else signal.seen=text.find(L"   •   수정 ")!=std::wstring::npos;
    return !signal.seen;
}
bool sawFrame(HWND window,bool player) {
    FrameSignal signal{player};EnumChildWindows(window,findFrameSignal,reinterpret_cast<LPARAM>(&signal));return signal.seen;
}
struct Relay { HANDLE from, to; };
DWORD WINAPI relay(void *context) {
    std::unique_ptr<Relay> pipe(static_cast<Relay *>(context));
    char data[4096];DWORD count;
    while(ReadFile(pipe->from,data,sizeof(data),&count,nullptr) && count) {
        DWORD offset=0;
        while(offset<count) {DWORD written=0;if(!WriteFile(pipe->to,data+offset,count-offset,&written,nullptr)||!written)goto done;offset+=written;}
    }
done:
    CloseHandle(pipe->from);CloseHandle(pipe->to);return 0;
}
void relayStandardPipes() {
    // Wine imports Python's Unix pipes as file handles, for which its
    // CancelSynchronousIo cannot locate pending I/O. The shipped Windows Go
    // host uses Win32 pipes. Relay through CreatePipe to test that same API.
    HANDLE input,hostInput,output,hostOutput;
    if(!CreatePipe(&input,&hostInput,nullptr,65536)||!CreatePipe(&hostOutput,&output,nullptr,65536))ExitProcess(8);
    auto incoming=new Relay{GetStdHandle(STD_INPUT_HANDLE),hostInput};
    auto outgoing=new Relay{hostOutput,GetStdHandle(STD_OUTPUT_HANDLE)};
    CloseHandle(CreateThread(nullptr,0,relay,incoming,0,nullptr));
    CloseHandle(CreateThread(nullptr,0,relay,outgoing,0,nullptr));
    SetStdHandle(STD_INPUT_HANDLE,input);SetStdHandle(STD_OUTPUT_HANDLE,output);
}
void report(const Json &data) { std::fprintf(stderr,"%s\n",data.dump().c_str());std::fflush(stderr); }
LRESULT CALLBACK proc(HWND window,UINT message,WPARAM wp,LPARAM lp) {
    if(message==WM_TIMER) {
        ++ticks;
#ifdef VIBEREAL_TRANSPORT_TEST
        if(pausedIO && !cancelling && WaitForSingleObject(pausedIO,0)==WAIT_OBJECT_0) {
            cancelling=true;cancelTime=GetTickCount64();transport.finish();SetEvent(resumeIO);
        }
        if(cancelling) {
            if(Transport::testWorkers()==0)PostMessageW(window,WM_CLOSE,0,0);
            else if(GetTickCount64()-cancelTime>2500){raceFailed=true;PostMessageW(window,WM_CLOSE,0,0);}
            return 0;
        }
#endif
        if(GetTickCount64()-started>18000) { report({{"type","harnessTimeout"}});PostMessageW(window,WM_CLOSE,0,0); }
        if((mode==L"hold" || (mode==L"hold-batch" && held)) && ticks<320)return 0;
        if((mode==L"hold" || mode==L"hold-batch") && ticks==320)PostMessageW(window,HostMessage,0,0);
        return 0;
    }
    if(message==HostMessage) {
        if((mode==L"hold" || (mode==L"hold-batch" && held)) && ticks<320)return 0;
        auto batch=transport.receive();
        for(auto &packet:batch) {
            const auto type=packet.data.value("type","");++packets;
            if(type=="connectionError") { ++errors;report(packet.data); }
            else if(type=="closed") { ++closed;PostMessageW(window,WM_CLOSE,0,0); }
            else if(type=="notice" && packet.data.value("message","")=="input") {
                for(int i=0;i<8;++i) {
                    transport.send({{"type","input"},{"keys",Json::array({"KeyE"})},{"jump",i},{"paused",false}});
                    transport.send({{"type","input"},{"keys",Json::array()},{"jump",i+1},{"paused",false}});
                }
                transport.send({{"type","save"},{"path","marker"}});
            } else if(type=="notice" && (packet.data.value("message","")=="send" || packet.data.value("message","")=="send-close") && !triggered) {
                triggered=true;
                const int count=mode==L"flood-send"?20:1;
                for(int i=0;i<count;++i)transport.send({{"type","plan"},{"prompt",std::string(2u<<20,'x')}});
                if(packet.data.value("message","")=="send-close")PostMessageW(window,WM_CLOSE,0,0);
            } else if(type=="notice" && packet.data.value("message","")=="shortcut-close") {
                PostMessageW(window,WM_SYSCOMMAND,SC_CLOSE,0);
            } else if(type=="notice" && packet.data.value("message","")=="close") {
                report({{"type","received"},{"packet",packet.data}});PostMessageW(window,WM_CLOSE,0,0);
            } else if(type=="runtimePrepare") {
                Json resources=Json::array();for(const auto &part:packet.parts)resources.push_back({{"id",part.id},{"vertices",part.vertices.size()/part.stride()},{"indices",part.indices.size()},{"pbr",part.pbr},{"roughness",part.roughness},{"metalness",part.metalness}});
                report({{"type","received"},{"packet",packet.data},{"resources",std::move(resources)}});
            } else report({{"type","received"},{"packet",packet.data.contains("payload")?Json{{"type",type}}:packet.data}});
        }
        if(mode==L"hold-batch" && !held && !errors && !batch.packets.empty())held=std::make_unique<PacketBatch>(std::move(batch));
        return 0;
    }
    if(message==WM_CLOSE) { if(transport.requestQuit())DestroyWindow(window);return 0; }
    if(message==HostQuitMessage) { DestroyWindow(window);return 0; }
    if(message==WM_DESTROY) { PostQuitMessage(0);return 0; }
    return DefWindowProcW(window,message,wp,lp);
}
int wmain(int argc,wchar_t **argv) {
    mode=argc>1?argv[1]:L"normal";started=GetTickCount64();
    if(mode.rfind(L"close-editor-",0)==0 || mode.rfind(L"close-player-",0)==0) {
        if(argc<3)return 16;
        const bool player=mode.rfind(L"close-player-",0)==0;
        OwnedWindow match{player?L"Vibereal.GamePlayer":L"Vibereal.NativeStudio",normalizedPath(argv[2])};
        HWND window=nullptr;
        for(int i=0;i<600 && !window;++i) {EnumWindows(findOwnedWindow,reinterpret_cast<LPARAM>(&match));window=match.found;Sleep(25);}
        if(!window)return 10;
        // CreateWindow publishes HWND before font/GPU/control setup completes.
        // Begin the close check only after the app enters its message loop.
        bool pumping=false;
        for(int i=0;i<20 && !pumping;++i) {
            DWORD_PTR result=0;pumping=SendMessageTimeoutW(window,WM_NULL,0,0,SMTO_ABORTIFHUNG,500,&result)!=0;
            if(!pumping)Sleep(25);
        }
        if(!pumping)return 17;
        if(mode.find(L"initial")==std::wstring::npos) {
            bool ready=false;
            for(int i=0;i<600 && !ready;++i) {
                if(GetDlgItem(window,31002))return 11;
                if(player)ready=sawFrame(window,true);
                else ready=SendMessageW(GetDlgItem(window,121),LB_GETCOUNT,0,0)>0;
                Sleep(25);
            }
            if(!ready)return 12;
        }
        if(mode.find(L"play")!=std::wstring::npos && !player) {
            PostMessageW(window,WM_COMMAND,112,0);
            for(int i=0;i<400 && !sawFrame(window,false);++i)Sleep(25);
            if(!sawFrame(window,false))return 13;
        }
        if(mode.find(L"shortcut")!=std::wstring::npos)PostMessageW(window,WM_SYSCOMMAND,SC_CLOSE,0);
        else PostMessageW(window,WM_CLOSE,0,0);
        for(int i=0;i<320 && IsWindow(window);++i) {
            DWORD_PTR result=0;
            if(!SendMessageTimeoutW(window,WM_NULL,0,0,SMTO_ABORTIFHUNG,500,&result) && IsWindow(window))return 14;
            Sleep(25);
        }
        if(IsWindow(window))return 15;
        std::puts("PASS actual native window closes with responsive message loop");return 0;
    }
    if(mode==L"check-editor" || mode==L"check-player") {
        if(argc!=3)return 2;
        HWND window=nullptr,details=nullptr;
        struct OwnImage{const wchar_t *name;std::wstring image;HWND found=nullptr;} match{mode==L"check-editor"?L"Vibereal.NativeStudio":L"Vibereal.GamePlayer",normalizedPath(argv[2])};
        for(int i=0;i<200 && !details;++i) {
            EnumWindows([](HWND w,LPARAM p)->BOOL{auto &m=*reinterpret_cast<OwnImage*>(p);wchar_t name[128]{};GetClassNameW(w,name,128);if(std::wstring(name)!=m.name)return TRUE;DWORD pid=0;GetWindowThreadProcessId(w,&pid);auto path=normalizedPath(imagePath(pid));if(path.empty()||_wcsicmp(path.c_str(),m.image.c_str()))return TRUE;m.found=w;return FALSE;},reinterpret_cast<LPARAM>(&match));window=match.found;
            if(window)details=GetDlgItem(window,31002);
            Sleep(25);
        }
        if(!details || !IsWindowVisible(details) || !(GetWindowLongPtrW(details,GWL_STYLE)&ES_READONLY))return 3;
        wchar_t text[8192]{};SendMessageW(details,WM_GETTEXT,8192,reinterpret_cast<LPARAM>(text));
        if(std::wstring(text).find(L"연결 회귀 마지막 문장")==std::wstring::npos)return 4;
        MoveWindow(window,10,10,800,540,TRUE);Sleep(50);
        RECT parent{},child{};GetClientRect(window,&parent);GetWindowRect(GetDlgItem(window,31003),&child);
        MapWindowPoints(nullptr,window,reinterpret_cast<POINT*>(&child),2);
        if(child.bottom>parent.bottom || !IsWindowVisible(GetDlgItem(window,31003)))return 5;
        PostMessageW(window,WM_COMMAND,31003,0);
        for(int i=0;i<200 && IsWindow(window);++i)Sleep(25);
        if(IsWindow(window))return 6;
        std::puts("PASS connection error remains readable; edits/play blocked; resize and close work");return 0;
    }
    relayStandardPipes();
    WNDCLASSW cls{};cls.lpfnWndProc=proc;cls.hInstance=GetModuleHandleW(nullptr);cls.lpszClassName=L"Vibereal.TransportTest";
    RegisterClassW(&cls);
    auto window=CreateWindowW(cls.lpszClassName,L"Vibereal transport test",WS_OVERLAPPEDWINDOW,0,0,320,180,nullptr,nullptr,cls.hInstance,nullptr);
    ShowWindow(window,SW_SHOW);SetTimer(window,1,25,nullptr);
#ifdef VIBEREAL_TRANSPORT_TEST
    if(mode==L"cancel-read" || mode==L"cancel-write") {
        pausedIO=CreateEventW(nullptr,TRUE,FALSE,nullptr);resumeIO=CreateEventW(nullptr,TRUE,FALSE,nullptr);
        Transport::testPauseBeforeIO(mode==L"cancel-write",pausedIO,resumeIO);
    }
    if(mode==L"launch-reader")Transport::testFailLaunch(0);
    if(mode==L"launch-writer")Transport::testFailLaunch(1);
    if(mode==L"launch-watch")Transport::testFailLaunch(2);
#endif
    transport.start(window,mode==L"player"?"player":"editor");transport.send({{"type","ready"}});
    MSG message;
    while(GetMessageW(&message,nullptr,0,0)>0){TranslateMessage(&message);DispatchMessageW(&message);}
    auto stopping=GetTickCount64();held.reset();transport.finish();
#ifdef VIBEREAL_TRANSPORT_TEST
    for(int i=0;i<250 && Transport::testWorkers();++i)Sleep(10);
    if(Transport::testWorkers())raceFailed=true;
    report({{"type","workers"},{"remaining",Transport::testWorkers()}});
    if(pausedIO)CloseHandle(pausedIO);if(resumeIO)CloseHandle(resumeIO);
#endif
    report({{"type","report"},{"errors",errors},{"closed",closed},{"ticks",ticks},{"packets",packets},
            {"elapsedMs",GetTickCount64()-started},{"finishMs",GetTickCount64()-stopping}});
    return raceFailed?7:0;
}
