#ifndef PITBOARDZ_OVERLAY_NATIVE_H
#define PITBOARDZ_OVERLAY_NATIVE_H
#include <stdint.h>
typedef struct { int x, y, width, height; } PBOverlayRect;
typedef struct { int kind, x, y; } PBOverlayInput;
#ifdef _WIN32
int pb_overlay_start(void);
void pb_overlay_stop(void);
void pb_overlay_frame(const void *pixels, int width, int height);
void pb_overlay_visible(int visible);
void pb_overlay_regions(const PBOverlayRect *regions, int count);
int pb_overlay_input(PBOverlayInput *event);
unsigned long pb_overlay_presented(void);
#else
static int pb_overlay_start(void) { return 0; }
static void pb_overlay_stop(void) {}
static void pb_overlay_frame(const void *pixels, int width, int height) {}
static void pb_overlay_visible(int visible) {}
static void pb_overlay_regions(const PBOverlayRect *regions, int count) {}
static int pb_overlay_input(PBOverlayInput *event) { return 0; }
static unsigned long pb_overlay_presented(void) { return 0; }
#endif
#endif
