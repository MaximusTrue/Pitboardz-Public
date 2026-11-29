// Runs inside the already loaded MX Bikes plugin. Only the main executable's
// SwapBuffers import is wrapped; no injection, code patching, or game settings.
#include <windows.h>
#include <commctrl.h>
#include <GL/gl.h>
#include <stdlib.h>
#include <string.h>
#include "overlay_native.h"

typedef BOOL (WINAPI *PBSwapBuffers)(HDC);
static PBSwapBuffers original_swap;
static void **swap_slot;
static SRWLOCK frame_lock = SRWLOCK_INIT;
static SRWLOCK render_lock = SRWLOCK_INIT;
static SRWLOCK input_lock = SRWLOCK_INIT;
static volatile LONG enabled, visible, presented;
static unsigned char *frame_pixels;
static int frame_width, frame_height;
static unsigned long frame_revision;
static HGLRC overlay_context, game_context;
static HDC overlay_device;
static GLuint overlay_texture;
static unsigned long uploaded_revision;
static int texture_width, texture_height;
static HWND input_window;
static PBOverlayRect hit_regions[16];
static int hit_count, pointer_x = -1, pointer_y = -1, pointer_inside, mouse_captured;
static float surface_scale = 1;
static PBOverlayInput input_queue[128];
static unsigned int input_head, input_tail;

static void queue_input(int kind, int x, int y) {
    AcquireSRWLockExclusive(&input_lock);
    unsigned int next = (input_head + 1) % 128;
    if (next != input_tail) {
        input_queue[input_head] = (PBOverlayInput){kind, x, y};
        input_head = next;
    }
    ReleaseSRWLockExclusive(&input_lock);
}

static LRESULT CALLBACK overlay_window_proc(HWND window, UINT message, WPARAM wparam,
                                            LPARAM lparam, UINT_PTR identifier, DWORD_PTR reference) {
    if (message == WM_NCDESTROY) {
        RemoveWindowSubclass(window, overlay_window_proc, identifier);
        input_window = NULL;
    }
    if (InterlockedCompareExchange(&enabled, 0, 0) && InterlockedCompareExchange(&visible, 0, 0) &&
        (message == WM_MOUSEMOVE || message == WM_LBUTTONDOWN || message == WM_LBUTTONUP)) {
        int xpos = (short)LOWORD(lparam), ypos = (short)HIWORD(lparam);
        RECT client;
        GetClientRect(window, &client);
        // Window messages use the game's client units, which may be DPI virtualized.
        // The surface occupies height/1440 of those same units.
        float scale = (client.bottom - client.top) / 1440.0f;
        if (scale < 0.75f) scale = 0.75f;
        if (scale > 2.0f) scale = 2.0f;
        xpos = (int)(xpos / scale); ypos = (int)(ypos / scale);
        int inside = 0;
        AcquireSRWLockShared(&input_lock);
        for (int index = 0; index < hit_count; index++) {
            PBOverlayRect region = hit_regions[index];
            if (xpos >= region.x && xpos < region.x + region.width &&
                ypos >= region.y && ypos < region.y + region.height) inside = 1;
        }
        ReleaseSRWLockShared(&input_lock);
        if (message == WM_MOUSEMOVE) {
            if (inside || pointer_inside || mouse_captured) queue_input(1, xpos, ypos);
            pointer_inside = inside;
        } else if (message == WM_LBUTTONDOWN && inside) {
            mouse_captured = 1;
            SetCapture(window);
            queue_input(2, xpos, ypos);
        } else if (message == WM_LBUTTONUP && mouse_captured) {
            mouse_captured = 0;
            ReleaseCapture();
            queue_input(3, xpos, ypos);
            return 0;
        }
        if (inside || mouse_captured) return 0;
    }
    return DefSubclassProc(window, message, wparam, lparam);
}

static void destroy_context(void) {
    // Called only with render_lock held and our context no longer current.
    if (overlay_context) wglDeleteContext(overlay_context);
    overlay_context = NULL;
    overlay_device = NULL;
    game_context = NULL;
    overlay_texture = 0;
    uploaded_revision = 0;
}

static void draw_overlay(HDC device) {
    HGLRC current = wglGetCurrentContext();
    HWND window = WindowFromDC(device);
    if (!current || !window || IsIconic(window)) return;
    if (!TryAcquireSRWLockExclusive(&render_lock)) return;
    if (!InterlockedCompareExchange(&enabled, 0, 0)) {
        ReleaseSRWLockExclusive(&render_lock); return;
    }
    if (!input_window && GetWindowThreadProcessId(window, NULL) == GetCurrentThreadId()) {
        if (SetWindowSubclass(window, overlay_window_proc, 0x5042, 0)) input_window = window;
    }
    if (game_context != current || overlay_device != device) {
        destroy_context();
        overlay_context = wglCreateContext(device);
        game_context = current;
        overlay_device = device;
    }
    HDC previous_device = wglGetCurrentDC();
    GLint game_viewport[4]; glGetIntegerv(GL_VIEWPORT, game_viewport);
    if (!overlay_context || !wglMakeCurrent(device, overlay_context)) {
        ReleaseSRWLockExclusive(&render_lock); return;
    }
    // A private WGL context isolates all GL state (programs, FBOs, texture units,
    // matrices, pixel-store state) from the game's renderer and other plugins.
    if (TryAcquireSRWLockShared(&frame_lock)) {
        if (frame_pixels && uploaded_revision != frame_revision) {
            if (!overlay_texture) glGenTextures(1, &overlay_texture);
            glBindTexture(GL_TEXTURE_2D, overlay_texture);
            glPixelStorei(GL_UNPACK_ALIGNMENT, 4);
            glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_LINEAR);
            glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_LINEAR);
            glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, 0x812F); // CLAMP_TO_EDGE
            glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, 0x812F);
            glTexImage2D(GL_TEXTURE_2D, 0, GL_RGBA, frame_width, frame_height, 0,
                         0x80E1 /* BGRA */, GL_UNSIGNED_BYTE, frame_pixels);
            uploaded_revision = frame_revision;
            texture_width = frame_width; texture_height = frame_height;
        }
        ReleaseSRWLockShared(&frame_lock);
    }
    RECT client;
    GetClientRect(window, &client);
    // The caller's viewport gives physical render dimensions even for DPI-unaware games.
    // Our context's drawable uses the same backing size; get it from the game first
    // via the physical client bounds using a thread-local DPI context below.
    typedef HANDLE (WINAPI *PBSetDPI)(HANDLE);
    PBSetDPI set_dpi = (PBSetDPI)GetProcAddress(GetModuleHandleW(L"user32.dll"), "SetThreadDpiAwarenessContext");
    HANDLE previous_dpi = set_dpi ? set_dpi((HANDLE)-4) : NULL;
    GetClientRect(window, &client);
    if (set_dpi && previous_dpi) set_dpi(previous_dpi);
    int width = game_viewport[2], height = game_viewport[3];
    if (overlay_texture && width > 0 && height > 0) {
        surface_scale = height / 1440.0f;
        if (surface_scale < 0.75f) surface_scale = 0.75f;
        if (surface_scale > 2.0f) surface_scale = 2.0f;
        glViewport(0, 0, width, height);
        glDrawBuffer(GL_BACK);
        glDisable(GL_DEPTH_TEST); glDisable(GL_CULL_FACE); glDisable(GL_LIGHTING);
        glEnable(GL_TEXTURE_2D); glEnable(GL_BLEND);
        glBlendFunc(GL_ONE, GL_ONE_MINUS_SRC_ALPHA); // Chromium premultiplied alpha
        glMatrixMode(GL_PROJECTION); glLoadIdentity(); glOrtho(0, width, height, 0, -1, 1);
        glMatrixMode(GL_MODELVIEW); glLoadIdentity();
        glBindTexture(GL_TEXTURE_2D, overlay_texture);
        glColor4f(1, 1, 1, 1);
        float right = texture_width * surface_scale, bottom = texture_height * surface_scale;
        glBegin(GL_QUADS);
        glTexCoord2f(0, 0); glVertex2f(0, 0);
        glTexCoord2f(0, 1); glVertex2f(0, bottom);
        glTexCoord2f(1, 1); glVertex2f(right, bottom);
        glTexCoord2f(1, 0); glVertex2f(right, 0);
        glEnd();
        glDisable(GL_TEXTURE_2D); glDisable(GL_BLEND);
        glFlush();
        InterlockedIncrement(&presented);
    }
    wglMakeCurrent(previous_device, current);
    ReleaseSRWLockExclusive(&render_lock);
}

static BOOL WINAPI overlay_swap_buffers(HDC device) {
    if (InterlockedCompareExchange(&enabled, 0, 0) && InterlockedCompareExchange(&visible, 0, 0)) draw_overlay(device);
    return original_swap(device);
}

int pb_overlay_start(void) {
    if (swap_slot) { InterlockedExchange(&enabled, 1); return 1; }
    unsigned char *module = (unsigned char *)GetModuleHandleW(NULL);
    IMAGE_DOS_HEADER *dos = (IMAGE_DOS_HEADER *)module;
    if (!module || dos->e_magic != IMAGE_DOS_SIGNATURE) return 0;
    IMAGE_NT_HEADERS *headers = (IMAGE_NT_HEADERS *)(module + dos->e_lfanew);
    DWORD imports = headers->OptionalHeader.DataDirectory[IMAGE_DIRECTORY_ENTRY_IMPORT].VirtualAddress;
    if (!imports) return 0;
    IMAGE_IMPORT_DESCRIPTOR *descriptor = (IMAGE_IMPORT_DESCRIPTOR *)(module + imports);
    for (; descriptor->Name; descriptor++) {
        if (_stricmp((char *)(module + descriptor->Name), "GDI32.dll") != 0 || !descriptor->OriginalFirstThunk) continue;
        IMAGE_THUNK_DATA *names = (IMAGE_THUNK_DATA *)(module + descriptor->OriginalFirstThunk);
        IMAGE_THUNK_DATA *addresses = (IMAGE_THUNK_DATA *)(module + descriptor->FirstThunk);
        for (; names->u1.AddressOfData; names++, addresses++) {
            if (IMAGE_SNAP_BY_ORDINAL(names->u1.Ordinal)) continue;
            IMAGE_IMPORT_BY_NAME *entry = (IMAGE_IMPORT_BY_NAME *)(module + names->u1.AddressOfData);
            if (strcmp((char *)entry->Name, "SwapBuffers") != 0) continue;
            DWORD protection;
            void **slot = (void **)&addresses->u1.Function;
            if (!VirtualProtect(slot, sizeof(void *), PAGE_READWRITE, &protection)) return 0;
            // Pin our module: a concurrently executing/chained hook must never point
            // into an unloaded DLL, even after the SDK Shutdown callback.
            HMODULE pinned;
            if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS | GET_MODULE_HANDLE_EX_FLAG_PIN,
                                   (LPCWSTR)&overlay_swap_buffers, &pinned)) {
                VirtualProtect(slot, sizeof(void *), protection, &protection); return 0;
            }
            original_swap = (PBSwapBuffers)*slot;
            InterlockedExchangePointer(slot, (void *)&overlay_swap_buffers);
            VirtualProtect(slot, sizeof(void *), protection, &protection);
            swap_slot = slot;
            InterlockedExchange(&visible, 1);
            InterlockedExchange(&enabled, 1);
            return 1;
        }
    }
    return 0;
}

void pb_overlay_stop(void) {
    InterlockedExchange(&enabled, 0);
    InterlockedExchange(&visible, 0);
    if (swap_slot) {
        DWORD protection;
        if (VirtualProtect(swap_slot, sizeof(void *), PAGE_READWRITE, &protection)) {
            InterlockedCompareExchangePointer(swap_slot, (void *)original_swap, (void *)&overlay_swap_buffers);
            VirtualProtect(swap_slot, sizeof(void *), protection, &protection);
        }
        swap_slot = NULL;
    }
    AcquireSRWLockExclusive(&render_lock);
    destroy_context();
    ReleaseSRWLockExclusive(&render_lock);
    AcquireSRWLockExclusive(&frame_lock);
    free(frame_pixels); frame_pixels = NULL; frame_width = frame_height = 0;
    ReleaseSRWLockExclusive(&frame_lock);
}

void pb_overlay_frame(const void *pixels, int width, int height) {
    if (!pixels || width <= 0 || height <= 0 || width > 1024 || height > 1024) return;
    size_t size = (size_t)width * height * 4;
    unsigned char *copy = (unsigned char *)malloc(size);
    if (!copy) return;
    memcpy(copy, pixels, size);
    AcquireSRWLockExclusive(&frame_lock);
    unsigned char *previous = frame_pixels;
    frame_pixels = copy; frame_width = width; frame_height = height; frame_revision++;
    ReleaseSRWLockExclusive(&frame_lock);
    free(previous);
}

void pb_overlay_visible(int value) { InterlockedExchange(&visible, value != 0); }
void pb_overlay_regions(const PBOverlayRect *regions, int count) {
    if (count < 0 || count > 16) return;
    AcquireSRWLockExclusive(&input_lock);
    if (count) memcpy(hit_regions, regions, count * sizeof(PBOverlayRect));
    hit_count = count;
    ReleaseSRWLockExclusive(&input_lock);
}
int pb_overlay_input(PBOverlayInput *event) {
    int available = 0;
    AcquireSRWLockExclusive(&input_lock);
    if (input_tail != input_head) {
        *event = input_queue[input_tail]; input_tail = (input_tail + 1) % 128; available = 1;
    }
    ReleaseSRWLockExclusive(&input_lock);
    return available;
}
unsigned long pb_overlay_presented(void) { return (unsigned long)InterlockedCompareExchange(&presented, 0, 0); }
