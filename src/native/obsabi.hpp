// SPDX-License-Identifier: GPL-2.0-or-later
// Subset of the public OBS 31+ C ABI. All handles opaque, never inspect OBS objects.
// Loading by name lets the DLL decline to load before doing any work on incompatible hosts.
#pragma once
#include <stdint.h>
#include <stddef.h>
using Ptr = void*;
using Str = const char*;
using ToolFn = void(*)(void*);
using EventFn = void(*)(int,void*);
enum { Exit=17, Loaded=26, ProfileChanging=35, Shutdown=36 };
#define OBS_FUNCTIONS(X) \
 X(obs_data_create,Ptr,()) X(obs_data_release,void,(Ptr)) \
 X(obs_data_set_string,void,(Ptr,Str,Str)) X(obs_data_set_int,void,(Ptr,Str,long long)) \
 X(obs_data_get_string,Str,(Ptr,Str)) \
 X(obs_service_get_settings,Ptr,(Ptr)) X(obs_service_create_private,Ptr,(Str,Str,Ptr)) X(obs_service_release,void,(Ptr)) \
 X(obs_output_create,Ptr,(Str,Str,Ptr,Ptr)) X(obs_output_release,void,(Ptr)) \
 X(obs_output_set_video_encoder,void,(Ptr,Ptr)) X(obs_output_set_audio_encoder,void,(Ptr,Ptr,size_t)) \
 X(obs_output_set_service,void,(Ptr,Ptr)) X(obs_output_set_reconnect_settings,void,(Ptr,int,int)) \
 X(obs_output_start,bool,(Ptr)) X(obs_output_stop,void,(Ptr)) X(obs_output_force_stop,void,(Ptr)) \
 X(obs_output_active,bool,(Ptr)) X(obs_output_reconnecting,bool,(Ptr)) X(obs_output_get_total_bytes,uint64_t,(Ptr)) \
 X(obs_get_audio,Ptr,()) X(obs_get_video,Ptr,()) X(obs_audio_encoder_create,Ptr,(Str,Str,Ptr,size_t,Ptr)) \
 X(obs_video_encoder_create,Ptr,(Str,Str,Ptr,Ptr)) X(obs_encoder_set_video,void,(Ptr,Ptr)) \
 X(obs_encoder_set_audio,void,(Ptr,Ptr)) X(obs_encoder_release,void,(Ptr)) X(obs_enum_encoder_types,bool,(size_t,Str*))
#define FRONTEND_FUNCTIONS(X) \
 X(obs_frontend_get_main_window_handle,Ptr,()) X(obs_frontend_get_streaming_service,Ptr,()) \
 X(obs_frontend_add_event_callback,void,(EventFn,Ptr)) X(obs_frontend_remove_event_callback,void,(EventFn,Ptr)) \
 X(obs_frontend_add_tools_menu_item,void,(Str,ToolFn,Ptr)) X(obs_frontend_streaming_active,bool,()) \
 X(obs_frontend_streaming_start,void,()) X(obs_frontend_streaming_stop,void,())
#define DECLARE(n,r,a) static r (*n)a;
OBS_FUNCTIONS(DECLARE)
FRONTEND_FUNCTIONS(DECLARE)
#undef DECLARE

