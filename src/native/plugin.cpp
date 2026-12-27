// SPDX-License-Identifier: GPL-2.0-or-later
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include "engine.hpp"
#define API extern "C" __declspec(dllexport)
static HMODULE self;
static HANDLE tx,rx,child;
static UINT_PTR timer;
static Engine eng;
static char buffer[48000];
static size_t used;
static int pin,mask;
static bool initialized=false,busyTick=false,exiting=false;
static const wchar_t title[]=L"Rabello Multistream";
static HWND window(){return (HWND)obs_frontend_get_main_window_handle();}
static void closeH(HANDLE &h){if(h&&h!=INVALID_HANDLE_VALUE)CloseHandle(h);h=nullptr;}
static bool sendLine(const char *s){
    DWORD w=0; DWORD n=(DWORD)strlen(s);
    return tx&&WriteFile(tx,s,n,&w,nullptr)&&w==n;
}
static void clean(){
    closeH(tx);closeH(rx);closeH(child);pin=0; used=0;
    SecureZeroMemory(buffer,sizeof(buffer));
}
static bool launch(){
    if(child&&WaitForSingleObject(child,0)==WAIT_TIMEOUT)return true;
    clean();
    wchar_t file[2048];DWORD n=GetModuleFileNameW(self,file,2048);
    if(!n||n>1950)return false;
    wchar_t *p=wcsrchr(file,L'\\'); if(!p)return false;
    wcscpy(p+1,L"RabelloHost.exe");
    HANDLE in=nullptr,out=nullptr;
    SECURITY_ATTRIBUTES a={sizeof(a),nullptr,TRUE};
    if(!CreatePipe(&in,&tx,&a,65536)||!CreatePipe(&rx,&out,&a,65536)){
        closeH(in);closeH(out);clean();return false;
    }
    SetHandleInformation(tx,HANDLE_FLAG_INHERIT,0);
    SetHandleInformation(rx,HANDLE_FLAG_INHERIT,0);
    STARTUPINFOEXW s{};s.StartupInfo.cb=sizeof(s);
    PROCESS_INFORMATION proc{};
    s.StartupInfo.dwFlags=STARTF_USESTDHANDLES;
    s.StartupInfo.hStdInput=in;s.StartupInfo.hStdOutput=out;s.StartupInfo.hStdError=out;
    SIZE_T bytes=0;
    InitializeProcThreadAttributeList(nullptr,1,0,&bytes);
    auto pa=(LPPROC_THREAD_ATTRIBUTE_LIST)HeapAlloc(GetProcessHeap(),0,bytes);
    HANDLE inherit[]={in,out};bool ok=false;
    if(pa&&InitializeProcThreadAttributeList(pa,1,0,&bytes)){
        s.lpAttributeList=pa;
        if(UpdateProcThreadAttribute(pa,0,PROC_THREAD_ATTRIBUTE_HANDLE_LIST,inherit,sizeof(inherit),nullptr,nullptr))
            ok=CreateProcessW(file,nullptr,nullptr,nullptr,TRUE,CREATE_NO_WINDOW|EXTENDED_STARTUPINFO_PRESENT,nullptr,nullptr,&s.StartupInfo,&proc);
        DeleteProcThreadAttributeList(pa);
    }
    if(pa)HeapFree(GetProcessHeap(),0,pa);
    closeH(in);closeH(out);
    if(!ok){clean();return false;}
    closeH(proc.hThread);child=proc.hProcess;return true;
}
static void command(char *line){
    if(!strncmp(line,"PIN ",4)){pin=atoi(line+4);return;}
    if(!strcmp(line,"STOP")){eng.stop(GetTickCount64());return;}
    if(strncmp(line,"START ",6))return;
    char *ctx=nullptr;
    auto next=[&](){return strtok_s(nullptr," ",&ctx);};
    char *s=strtok_s(line," ",&ctx); (void)s;
    int v[5];
    for(int &a:v){char *t=next();if(!t)return;a=atoi(t);}
    if(v[2]<0||v[2]>MaxOut)return;
    Endpoint ep[MaxOut]{};
    bool valid=true;
    for(int i=0;i<v[2];++i){
        if(!fromHex(next(),ep[i].server,sizeof ep[i].server)||
           !fromHex(next(),ep[i].key,sizeof ep[i].key)){valid=false;break;}
    }
    if(valid&&!next())eng.start(v[0],v[1],v[2],ep,v[3],v[4],GetTickCount64());
    SecureZeroMemory(ep,sizeof ep);
}
static void CALLBACK update(HWND,UINT,UINT_PTR,DWORD){
    if(busyTick||!child||exiting)return;
    busyTick=true;
    DWORD avail=0,n=0;
    if(!PeekNamedPipe(rx,nullptr,0,nullptr,&avail,nullptr)||WaitForSingleObject(child,0)!=WAIT_TIMEOUT){
        eng.stop(GetTickCount64(),true);clean();busyTick=false;return;
    }
    if(avail){
        DWORD cap=DWORD(sizeof(buffer)-used-1);
        if(ReadFile(rx,buffer+used,avail<cap?avail:cap,&n,nullptr)){
            used+=n;buffer[used]=0;
            while(char *e=(char*)memchr(buffer,'\n',used)){
                size_t consumed=1+(e-buffer);*e=0;command(buffer);
                used-=consumed;memmove(buffer,buffer+consumed,used);
                SecureZeroMemory(buffer+used,consumed);
            }
            if(used==sizeof(buffer)-1){SecureZeroMemory(buffer,sizeof(buffer));used=0;}
        }
    }
    eng.tick(GetTickCount64());
    char row[256];
    int pos=snprintf(row,sizeof(row),"STATE %d %d %d %d %d %d",eng.seq,eng.busy?(eng.ending?2:1):0,primary(),mask,
       (!eng.owned&&obs_frontend_streaming_active())?6:eng.host,eng.count);
    for(int i=0;i<eng.count;++i)pos+=snprintf(row+pos,sizeof(row)-pos," %d",eng.list[i].state);
    row[pos++]='\n';row[pos]=0;
    if(!sendLine(row)){eng.stop(GetTickCount64(),true);clean();}
    busyTick=false;
}
static void begin(){
    if(!initialized&&!exiting){
        initialized=true; mask=capabilities();
        timer=SetTimer(nullptr,0,350,update);
        if(timer)launch();
    }
}
static void pair(void*){
    begin();
    if(!timer||!launch()||pin<=0){
        MessageBoxW(window(),L"O painel ainda não respondeu. Tente novamente em alguns segundos. Se continuar, verifique RabelloHost.exe e a porta local 18376.",title,MB_OK|MB_ICONWARNING);
        return;
    }
    sendLine("PAIR\n");
    wchar_t msg[720];
    swprintf(msg,720,L"Seu código de pareamento é %08d  (3 minutos).\n\nNo OBS, abra Painéis → Painéis personalizáveis com URL.\nNome: Rabello Multistream\nURL: http://127.0.0.1:18376/\n\nAplique e digite o código somente no seu painel. Não o compartilhe.\n\nCopiar o endereço do painel para a área de transferência?",pin);
    if(MessageBoxW(window(),msg,title,MB_YESNO|MB_ICONINFORMATION)==IDYES && OpenClipboard(window())){
        const wchar_t addr[]=L"http://127.0.0.1:18376/";
        HGLOBAL h=GlobalAlloc(GMEM_MOVEABLE,sizeof(addr));
        if(h){
            if(void *dst=GlobalLock(h)){
                memcpy(dst,addr,sizeof(addr));GlobalUnlock(h);
                EmptyClipboard();
                if(SetClipboardData(CF_UNICODETEXT,h))h=nullptr;
            }
            if(h)GlobalFree(h);
        }
        CloseClipboard();
    }
}
static void emergency(void*){
    if(eng.busy && MessageBoxW(window(),L"Encerrar todas as saídas iniciadas pelo Rabello?",title,MB_YESNO|MB_DEFBUTTON2|MB_ICONWARNING)==IDYES)
        eng.stop(GetTickCount64());
}
static void shutdown(){
    exiting=true;
    if(timer)KillTimer(nullptr,timer);
    timer=0;
    eng.stop(GetTickCount64(),true);
    clean();
}
static void event(int id,void*){
    if(id==Loaded) begin();
    if(id==Exit||id==Shutdown)shutdown();
    if(id==ProfileChanging){eng.stop(GetTickCount64(),true);sendLine("PROFILE\n");}
    if(id==3&&eng.owned){eng.host=4;eng.owned=false;}
}
extern "C" BOOL WINAPI DllMain(HINSTANCE h,DWORD reason,LPVOID){
    if(reason==DLL_PROCESS_ATTACH)self=h;
    return TRUE;
}
API uint32_t obs_module_ver(){return uint32_t(31)<<24;}
API void obs_module_set_pointer(void*){}
API const char *obs_module_name(){return "Rabello Multistream";}
API const char *obs_module_description(){return "Seleção de canais, login e saídas simultâneas para o OBS.";}
API const char *obs_module_author(){return "Rabello";}
API bool obs_module_load(){
    HMODULE core=GetModuleHandleW(L"obs.dll"),front=GetModuleHandleW(L"obs-frontend-api.dll");
    if(!core||!front)return false;
#define CORE(n,r,a) n=reinterpret_cast<decltype(n)>(GetProcAddress(core,#n));if(!n)return false;
#define FRONT(n,r,a) n=reinterpret_cast<decltype(n)>(GetProcAddress(front,#n));if(!n)return false;
    OBS_FUNCTIONS(CORE)
    FRONTEND_FUNCTIONS(FRONT)
    obs_frontend_add_event_callback(event,nullptr);
    launch(); // The browser dock can reload before FINISHED_LOADING.
    obs_frontend_add_tools_menu_item("Rabello Multistream • Parear painel",pair,nullptr);
    obs_frontend_add_tools_menu_item("Rabello Multistream • Encerrar saídas",emergency,nullptr);
    return true;
}
API void obs_module_unload(){
    if(obs_frontend_remove_event_callback)obs_frontend_remove_event_callback(event,nullptr);
    shutdown();
}

