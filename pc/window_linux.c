#include "window_linux.h"

#include <dlfcn.h>
#include <semaphore.h>
#include <stdlib.h>
#include <string.h>

// GTK is loaded while running, not linked, so building needs no GTK packages.
typedef void widget;
struct key { // GdkKeymapKey
    unsigned code;
    int layout, level;
};
#define GTK_FUNCTIONS(F) \
    F(int, gtk_init_check, (int *, char ***)) \
    F(widget *, gtk_window_new, (int)) \
    F(void, gtk_window_set_title, (widget *, const char *)) \
    F(void, gtk_window_set_resizable, (widget *, int)) \
    F(void, gtk_window_set_position, (widget *, int)) \
    F(void, gtk_window_set_default_icon_name, (const char *)) \
    F(widget *, gtk_box_new, (int, int)) \
    F(void, gtk_box_pack_start, (widget *, widget *, int, int, unsigned)) \
    F(void, gtk_container_add, (widget *, widget *)) \
    F(void, gtk_container_set_border_width, (widget *, unsigned)) \
    F(widget *, gtk_label_new, (const char *)) \
    F(void, gtk_label_set_text, (widget *, const char *)) \
    F(void, gtk_label_set_markup, (widget *, const char *)) \
    F(void, gtk_label_set_justify, (widget *, int)) \
    F(void, gtk_widget_set_size_request, (widget *, int, int)) \
    F(void, gtk_widget_show_all, (widget *)) \
    F(void, gtk_main, (void)) \
    F(void, gtk_main_quit, (void)) \
    F(void, g_set_prgname, (const char *)) \
    F(char *, g_markup_printf_escaped, (const char *, ...)) \
    F(void, g_free, (void *)) \
    F(void *, gdk_display_get_default, (void)) \
    F(void *, gdk_keymap_get_for_display, (void *)) \
    F(unsigned, gdk_keyval_from_name, (const char *)) \
    F(int, gdk_keymap_get_entries_for_keyval, (void *, unsigned, struct key **, int *)) \
    F(unsigned, g_idle_add, (int (*)(void *), void *)) \
    F(unsigned long, g_signal_connect_data, (void *, const char *, void (*)(void), void *, void *, int))

#define DECLARE(result, name, arguments) static result(*name) arguments;
GTK_FUNCTIONS(DECLARE)

static widget *status_label, *detail_label;

int window_open(void) {
    void *gtk = dlopen("libgtk-3.so.0", RTLD_NOW | RTLD_GLOBAL);
    if (!gtk) return -1;
#define FIND(result, name, arguments) \
    if (!(name = (result(*) arguments)dlsym(gtk, #name))) return -1;
    GTK_FUNCTIONS(FIND)

    g_set_prgname("micbogle"); // matches micbogle.desktop
    if (!gtk_init_check(NULL, NULL)) return -1;
    gtk_window_set_default_icon_name("micbogle");

    widget *window = gtk_window_new(0);
    gtk_window_set_title(window, "Micbogle");
    gtk_window_set_resizable(window, 0);
    gtk_window_set_position(window, 1); // centred
    gtk_container_set_border_width(window, 24);
    g_signal_connect_data(window, "destroy", gtk_main_quit, NULL, NULL, 0);

    widget *box = gtk_box_new(1, 12);
    gtk_widget_set_size_request(box, 360, 100);
    status_label = gtk_label_new("");
    detail_label = gtk_label_new("");
    gtk_label_set_justify(detail_label, 2); // centred
    gtk_box_pack_start(box, status_label, 0, 0, 0);
    gtk_box_pack_start(box, detail_label, 0, 0, 0);
    gtk_container_add(window, box);
    gtk_widget_show_all(window);
    return 0;
}

void window_run(void) { gtk_main(); }

struct texts {
    char *status, *detail;
};

static int set_texts(void *data) {
    struct texts *t = data;
    char *markup = g_markup_printf_escaped("<span size='x-large' weight='bold'>%s</span>", t->status);
    gtk_label_set_markup(status_label, markup);
    gtk_label_set_text(detail_label, t->detail);
    g_free(markup);
    free(t->status);
    free(t->detail);
    free(t);
    return 0;
}

void window_set(const char *status, const char *detail) {
    struct texts *t = malloc(sizeof *t);
    t->status = strdup(status);
    t->detail = strdup(detail);
    g_idle_add(set_texts, t);
}

static int quit(void *unused) {
    gtk_main_quit();
    return 0;
}

void window_quit(void) { g_idle_add(quit, NULL); }

// Where the keys are on a US keyboard, for layouts without Latin letters.
static const struct {
    const char *name;
    int code;
} us_keys[] = {
    {"a", 38}, {"s", 39}, {"z", 52}, {"x", 53}, {"BackSpace", 22}, {"Return", 36},
    {"Up", 111}, {"Left", 113}, {"Right", 114}, {"Down", 116},
};

struct lookup {
    const char *name;
    int code;
    sem_t done;
};

static int look_up(void *data) {
    struct lookup *l = data;
    struct key *found = NULL;
    int count = 0, layout = 0;
    gdk_keymap_get_entries_for_keyval(gdk_keymap_get_for_display(gdk_display_get_default()),
                                      gdk_keyval_from_name(l->name), &found, &count);
    // Only a key that needs no Shift, from the user's first layout that has one.
    for (int i = 0; i < count; i++) {
        if (found[i].level == 0 && (!l->code || found[i].layout < layout)) {
            l->code = found[i].code;
            layout = found[i].layout;
        }
    }
    g_free(found);
    for (size_t i = 0; !l->code && i < sizeof us_keys / sizeof *us_keys; i++)
        if (strcmp(us_keys[i].name, l->name) == 0) l->code = us_keys[i].code;
    sem_post(&l->done);
    return 0;
}

int window_key_code(const char *name) {
    struct lookup l = {.name = name};
    sem_init(&l.done, 0, 0);
    g_idle_add(look_up, &l);
    while (sem_wait(&l.done) != 0) {} // until it isn't just a signal
    sem_destroy(&l.done);
    return l.code;
}
