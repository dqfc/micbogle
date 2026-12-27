#include "keys_linux.h"

#include <dlfcn.h>
#include <fcntl.h>
#include <linux/uinput.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <unistd.h>

// X11 lets any program press keys. Wayland doesn't, so there we add a keyboard
// to the system, which needs the permission that micbogle.rules gives.
struct key_presser {
    int device;    // Wayland, or -1
    void *display; // X11, or NULL
};

// X11 counts key codes from 8, the kernel from 0.
#define X11_OFFSET 8

// Loaded while running, like GTK.
static void *(*open_display)(const char *);
static int (*close_display)(void *);
static int (*sync_display)(void *, int);
static int (*fake_key)(void *, unsigned, int, unsigned long);

static int open_x11(key_presser *k) {
    void *x11 = dlopen("libX11.so.6", RTLD_NOW), *xtst = dlopen("libXtst.so.6", RTLD_NOW);
    if (!x11 || !xtst) return -1;
    open_display = (void *(*)(const char *))dlsym(x11, "XOpenDisplay");
    close_display = (int (*)(void *))dlsym(x11, "XCloseDisplay");
    sync_display = (int (*)(void *, int))dlsym(x11, "XSync");
    fake_key = (int (*)(void *, unsigned, int, unsigned long))dlsym(xtst, "XTestFakeKeyEvent");
    if (!open_display || !close_display || !sync_display || !fake_key) return -1;
    k->display = open_display(NULL);
    return k->display ? 0 : -1;
}

static int open_uinput(key_presser *k) {
    k->device = open("/dev/uinput", O_WRONLY | O_CLOEXEC);
    if (k->device < 0) return -1;
    struct uinput_setup setup = {.id = {.bustype = BUS_VIRTUAL}, .name = "Micbogle"};
    int ok = ioctl(k->device, UI_SET_EVBIT, EV_KEY) == 0;
    // All the ordinary keys, so that it is recognised as a keyboard.
    for (int code = 1; code <= KEY_DELETE; code++)
        ok = ok && ioctl(k->device, UI_SET_KEYBIT, code) == 0;
    if (ok && ioctl(k->device, UI_DEV_SETUP, &setup) == 0 && ioctl(k->device, UI_DEV_CREATE) == 0)
        return 0;
    close(k->device);
    return -1;
}

key_presser *keys_open(void) {
    key_presser *k = calloc(1, sizeof *k);
    k->device = -1;
    const char *wayland = getenv("WAYLAND_DISPLAY");
    if ((wayland && *wayland ? open_uinput(k) : open_x11(k)) == 0) return k;
    free(k);
    return NULL;
}

int keys_press(key_presser *k, int code, int down) {
    if (k->display) {
        int ok = fake_key(k->display, code, down, 0);
        sync_display(k->display, 0);
        return ok ? 0 : -1;
    }
    struct input_event events[2];
    memset(events, 0, sizeof events);
    events[0].type = EV_KEY;
    events[0].code = code - X11_OFFSET;
    events[0].value = down;
    events[1].type = EV_SYN;
    events[1].code = SYN_REPORT;
    return write(k->device, events, sizeof events) == sizeof events ? 0 : -1;
}

void keys_close(key_presser *k) {
    if (k->display) close_display(k->display);
    if (k->device >= 0) close(k->device); // which also removes the keyboard
    free(k);
}
