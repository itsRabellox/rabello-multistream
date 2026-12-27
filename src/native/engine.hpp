// SPDX-License-Identifier: GPL-2.0-or-later
#pragma once
#include "obsabi.hpp"
#include <string.h>
#include <stdio.h>
#include <stdlib.h>
// 0 idle, 1 connecting, 2 sending, 3 retrying, 4 failed, 5 stopping, 6 outside control
static int primary() {
    Ptr svc=obs_frontend_get_streaming_service();
    if(!svc) return 0;
    Ptr s=obs_service_get_settings(svc);
    if(!s) return 0;
    Str n=obs_data_get_string(s,"service");
    int p=!n?0:!strcmp(n,"Twitch")?1:!strncmp(n,"YouTube",7)?2:0;
    obs_data_release(s);
    return p;
}
constexpr int MaxOut=6;
struct Slot { Ptr out,svc; int state; };
struct Endpoint { char server[600],key[2049]; };
const char* const codecs[]={"obs_x264","obs_nvenc_h264_tex","jim_nvenc","obs_qsv11_v2","h264_texture_amf"};
static int capabilities() {
    Str id=nullptr; int flags=0;
    for(size_t i=0;obs_enum_encoder_types(i,&id);++i)
        for(int j=0;j<5;j++) if(id && !strcmp(id,codecs[j])) flags |= 1<<j;
    return flags;
}
struct Engine {
    Slot list[MaxOut]{};
    Ptr av=nullptr,aa=nullptr;
    int seq=0,count=0,program=0,host=0;
    uint64_t since=0,ending=0;
    bool busy=false,owned=false;
    void release(){
        for(auto& s:list){
            if(s.out) obs_output_release(s.out);
            if(s.svc) obs_service_release(s.svc);
            s={};
        }
        if(av) obs_encoder_release(av);
        if(aa) obs_encoder_release(aa);
        av=aa=nullptr;
        program=host=count=0; ending=0; busy=owned=false;
    }
    void stop(uint64_t now,bool force=false){
        if(!busy) return;
        if(owned && (host==1 || obs_frontend_streaming_active())){
            host=5; obs_frontend_streaming_stop();
        }
        for(auto& s:list) if(s.out && (s.state==1 || s.state==3 || obs_output_active(s.out) || obs_output_reconnecting(s.out))){
            if(force || obs_output_reconnecting(s.out) || (s.state==1 && !obs_output_active(s.out))) obs_output_force_stop(s.out);
            else if(s.state!=5) obs_output_stop(s.out);
            s.state=5;
        }
        if(force) release();
        else if(!ending) ending=now?now:1;
    }
    bool makeEncoders(int rate,int codec) {
        Ptr v=obs_get_video(),a=obs_get_audio();
        if(!v||!a||!(capabilities() & (1<<codec))) return false;
        Ptr d=obs_data_create();
        obs_data_set_string(d,"rate_control","CBR");
        obs_data_set_int(d,"bitrate",rate);
        obs_data_set_int(d,"keyint_sec",2);
        if(!codec) obs_data_set_string(d,"preset","veryfast");
        av=obs_video_encoder_create(codecs[codec],"Rabello H264",d,nullptr);
        obs_data_release(d);
        d=obs_data_create();
        obs_data_set_int(d,"bitrate",160);
        aa=obs_audio_encoder_create("ffmpeg_aac","Rabello AAC",d,0,nullptr);
        obs_data_release(d);
        if(!av||!aa) return false;
        obs_encoder_set_video(av,v);
        obs_encoder_set_audio(aa,a);
        return true;
    }
    bool create(int i,Endpoint& e){
        char name[48]; snprintf(name,sizeof(name),"Rabello %d",i+1);
        Slot& s=list[i];
        Ptr d=obs_data_create();
        obs_data_set_string(d,"server",e.server);
        obs_data_set_string(d,"key",e.key);
        s.svc=obs_service_create_private("rtmp_custom",name,d);
        obs_data_release(d);
        s.out=obs_output_create("rtmp_output",name,nullptr,nullptr);
        if(!s.out||!s.svc) return false;
        obs_output_set_service(s.out,s.svc);
        obs_output_set_video_encoder(s.out,av);
        obs_output_set_audio_encoder(s.out,aa,0);
        obs_output_set_reconnect_settings(s.out,4,3);
        return true;
    }
    void fail(){
        release(); busy=true; host=4;
    }
    void start(int sequence,int main,int n,Endpoint *ep,int rate,int codec,uint64_t now){
        if(busy||sequence<=0||sequence==seq) return;
        seq=sequence;
        if(n<0||n>MaxOut||(!n&&!main)||main<0||main>2||rate<600||rate>16000||codec<0||codec>=5 ||
           obs_frontend_streaming_active() || (main && main!=primary())) return fail();
        for(int i=0;i<n;i++) if((strncmp(ep[i].server,"rtmps://",8) && strncmp(ep[i].server,"rtmp://",7))||!ep[i].key[0])return fail();
        if(n && !makeEncoders(rate,codec)) return fail();
        for(int i=0;i<n;++i) if(!create(i,ep[i])) return fail();
        busy=true; since=now; count=n; program=main;
        for(int i=0;i<n;++i) list[i].state=obs_output_start(list[i].out)?1:4;
        if(program){
            host=1; owned=true;
            obs_frontend_streaming_start();
        }
    }
    void tick(uint64_t now){
        if(!busy) return;
        bool any=owned && obs_frontend_streaming_active();
        if(ending){
            for(auto& s:list) if(s.out&&(obs_output_active(s.out)||obs_output_reconnecting(s.out))) any=true;
            if(now-ending>9000) stop(now,true);
            else if(!any && now-ending>1000) release();
            return;
        }
        if(owned) {
            if(any) host=2;
            else if(host==2||now-since>60000){host=4;owned=false;}
        }
        for(auto& s:list) if(s.out && s.state!=4){
            if(obs_output_reconnecting(s.out)) s.state=3;
            else if(obs_output_active(s.out)) s.state=obs_output_get_total_bytes(s.out)>0?2:1;
            else if(s.state==2||s.state==3) s.state=4;
            else if(now-since>45000){obs_output_force_stop(s.out);s.state=4;}
        }
    }
};
static int digit(char x){return x>='0'&&x<='9'?x-'0':x>='a'&&x<='f'?10+x-'a':-1;}
static bool fromHex(Str p,char* out,size_t len){
    if(!p||!*p) return false;
    size_t n=0;
    while(*p){
        int a=digit(*p++); if(a<0||!*p)return false;
        int b=digit(*p++); if(b<0||n>=len-1||!(a|b))return false;
        out[n++]=char((a<<4)|b);
    }
    out[n]=0;return true;
}

