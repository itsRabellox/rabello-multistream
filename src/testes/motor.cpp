// SPDX-License-Identifier: GPL-2.0-or-later
// A fake OBS ABI. Does not access a network, webcam or microphone.
#include "../native/engine.hpp"
#include <cassert>
static int calls, releases, configured;
static bool mainLive;
struct Fake {bool ok,active,retry;uint64_t sent;} f[8];
static char dummy;
static void mock(){
    obs_data_create=[]()->Ptr{return &dummy;};
    obs_service_get_settings=[](Ptr)->Ptr{return &dummy;};
    obs_data_set_string=[](Ptr,Str,Str){};
    obs_data_get_string=[](Ptr,Str)->Str{return "Twitch";};
    obs_data_set_int=[](Ptr,Str,long long){};
    obs_data_release=obs_encoder_release=obs_service_release=[](Ptr){};
    obs_get_audio=obs_get_video=obs_frontend_get_streaming_service=[]()->Ptr{return &dummy;};
    obs_frontend_streaming_active=[](){return mainLive;};
    obs_frontend_streaming_start=[](){mainLive=true;};
    obs_frontend_streaming_stop=[](){mainLive=false;};
    obs_enum_encoder_types=[](size_t i,Str*id){*id="obs_x264";return i==0;};
    obs_video_encoder_create=[](Str,Str,Ptr,Ptr)->Ptr{configured++;return &dummy;};
    obs_audio_encoder_create=[](Str,Str,Ptr,size_t i,Ptr)->Ptr{assert(!i);return &dummy;};
    obs_encoder_set_audio=obs_encoder_set_video=obs_output_set_service=obs_output_set_video_encoder=[](Ptr,Ptr){};
    obs_output_set_audio_encoder=[](Ptr,Ptr,size_t){};
    obs_service_create_private=[](Str id,Str,Ptr)->Ptr{assert(!strcmp(id,"rtmp_custom"));return &dummy;};
    obs_output_create=[](Str id,Str,Ptr,Ptr)->Ptr{assert(!strcmp(id,"rtmp_output"));return &f[calls++];};
    obs_output_release=[](Ptr){releases++;};
    obs_output_set_reconnect_settings=[](Ptr,int count,int sec){assert(count==4&&sec==3);};
    obs_output_start=[](Ptr p){auto* x=(Fake*)p;return x->active=x->ok;};
    obs_output_stop=obs_output_force_stop=[](Ptr p){auto*x=(Fake*)p;x->active=x->retry=false;};
    obs_output_active=[](Ptr p){return ((Fake*)p)->active;};
    obs_output_get_total_bytes=[](Ptr p){return ((Fake*)p)->sent;};
    obs_output_reconnecting=[](Ptr p){return ((Fake*)p)->retry;};
}
int main(){
    mock();
    Endpoint ep[3]={{"rtmps://one.invalid/app","a"},{"rtmps://two.invalid/live","b"},{"rtmps://three.invalid/live","c"}};
    Engine eng;char out[10];
    assert(fromHex("616263",out,sizeof(out))&&!strcmp(out,"abc"));
    assert(!fromHex("616200",out,sizeof(out))&&!fromHex("616",out,sizeof(out)));
    f[0].ok=f[1].ok=true;f[2].ok=false;
    eng.start(11,1,3,ep,4500,0,10);eng.tick(11);
    assert(eng.busy&&calls==3&&configured==1&&eng.host==2&&eng.list[2].state==4);
    f[0].sent=101;f[1].retry=true;eng.tick(200);
    assert(eng.list[0].state==2&&eng.list[1].state==3);
    eng.start(12,1,2,ep,4500,0,201);assert(calls==3);
    f[1].active=false; eng.stop(600); assert(!f[1].retry); eng.tick(1800);
    assert(!eng.busy&&!mainLive&&releases==3);
    eng.start(12,2,1,ep,4500,0,2000);assert(eng.host==4&&calls==3);
    eng.stop(2001,true);mainLive=true;
    eng.start(13,1,2,ep,4500,0,2010);eng.stop(2011,true);assert(mainLive&&calls==3);
    mainLive=false;eng.start(14,1,0,ep,4500,0,2020);assert(mainLive&&eng.busy&&calls==3);
    eng.stop(2023,true);assert(!mainLive&&!eng.busy);
    eng.start(15,0,1,ep,4500,1,2300);assert(eng.host==4&&calls==3);eng.stop(2301,true);
    f[3].ok=true;eng.start(16,0,1,ep,4500,0,2350);assert(!mainLive&&calls==4&&f[3].active);
    eng.stop(2450,true);assert(!f[3].active&&releases==4);
    puts("OK: selection, shared encoder, reconnect, failure, duplicate start, stop, external and main output, unavailable encoder");
}
