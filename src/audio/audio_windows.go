//go:build windows

package audio

/*
#include <windows.h>

typedef void ALCcontext;
typedef void ALCdevice;
typedef char ALCboolean;
typedef int ALCenum;
typedef int ALCsizei;
typedef void (__cdecl *ALCEVENTPROC)(ALCenum, ALCenum, ALCdevice*, ALCsizei, const char*, void*);
typedef void (__cdecl *alcEventCallbackProc)(ALCEVENTPROC, void*);
typedef ALCboolean (__cdecl *alcEventControlProc)(ALCsizei, const ALCenum*, ALCboolean);
typedef ALCcontext* (__cdecl *alcGetCurrentContextProc)(void);
typedef ALCdevice* (__cdecl *alcGetContextsDeviceProc)(ALCcontext*);
typedef void* (__cdecl *alcGetProcAddressProc)(ALCdevice*, const char*);
typedef ALCboolean (__cdecl *alcReopenDeviceProc)(ALCdevice*, const char*, const int*);

#define ALC_PLAYBACK_DEVICE_SOFT 0x19D4
#define ALC_EVENT_TYPE_DEFAULT_DEVICE_CHANGED_SOFT 0x19D6

static volatile LONG audio_device_changed;
static alcEventCallbackProc audio_event_callback;
static alcEventControlProc audio_event_control;
static alcGetCurrentContextProc audio_get_context;
static alcGetContextsDeviceProc audio_get_device;
static alcReopenDeviceProc audio_reopen_device;
static ALCdevice *audio_device;

static void __cdecl audio_device_event(ALCenum event, ALCenum type, ALCdevice *device,
    ALCsizei length, const char *message, void *user) {
    (void)device; (void)length; (void)message; (void)user;
    if(event == ALC_EVENT_TYPE_DEFAULT_DEVICE_CHANGED_SOFT && type == ALC_PLAYBACK_DEVICE_SOFT)
        InterlockedExchange(&audio_device_changed, 1);
}

static int start_audio_device_watch(void) {
    HMODULE openal = GetModuleHandleA("soft_oal.dll");
    if(!openal) return 0;
    alcGetProcAddressProc get_proc = (alcGetProcAddressProc)GetProcAddress(openal, "alcGetProcAddress");
    if(!get_proc) return 0;
    audio_event_callback = (alcEventCallbackProc)get_proc(NULL, "alcEventCallbackSOFT");
    audio_event_control = (alcEventControlProc)get_proc(NULL, "alcEventControlSOFT");
    audio_reopen_device = (alcReopenDeviceProc)get_proc(NULL, "alcReopenDeviceSOFT");
    audio_get_context = (alcGetCurrentContextProc)GetProcAddress(openal, "alcGetCurrentContext");
    audio_get_device = (alcGetContextsDeviceProc)GetProcAddress(openal, "alcGetContextsDevice");
    if(!audio_event_callback || !audio_event_control || !audio_reopen_device || !audio_get_context || !audio_get_device) return 0;
    ALCcontext *context = audio_get_context();
    audio_device = context ? audio_get_device(context) : NULL;
    const ALCenum event = ALC_EVENT_TYPE_DEFAULT_DEVICE_CHANGED_SOFT;
    audio_event_callback(audio_device_event, NULL);
    if(audio_event_control(1, &event, 1)) return 1;
    audio_event_callback(NULL, NULL);
    return 0;
}

static int poll_audio_device_watch(void) {
    if(!InterlockedExchange(&audio_device_changed, 0)) return 0;
    ALCcontext *context = audio_get_context();
    if(context) audio_device = audio_get_device(context);
    if(!audio_device) {
        InterlockedExchange(&audio_device_changed, 1);
        return 0;
    }
    return audio_reopen_device(audio_device, NULL, NULL) ? 1 : -1;
}

static void stop_audio_device_watch(void) {
    if(audio_event_control && audio_event_callback) {
        const ALCenum event = ALC_EVENT_TYPE_DEFAULT_DEVICE_CHANGED_SOFT;
        audio_event_control(1, &event, 0);
        audio_event_callback(NULL, NULL);
    }
    InterlockedExchange(&audio_device_changed, 0);
    audio_device = NULL;
}
*/
import "C"

func StartDeviceWatch() bool { return C.start_audio_device_watch() != 0 }
func PollDeviceWatch() int   { return int(C.poll_audio_device_watch()) }
func StopDeviceWatch()       { C.stop_audio_device_watch() }
