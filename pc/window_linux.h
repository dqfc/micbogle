// A small GTK 3 window with two lines of text.

// Returns 0 on success, or -1 without GTK 3 or a desktop to show it on.
int window_open(void);
// Shows the window until it is closed or window_quit is called.
void window_run(void);
// These can be called from any thread.
void window_set(const char *status, const char *detail);
void window_quit(void);
// The X11 key code that types this X11 key name, such as "Return", in the user's
// keyboard layout. Waits for the thread that runs the window.
int window_key_code(const char *name);
