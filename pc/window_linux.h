// A small GTK 3 window with two lines of text.

// Returns 0 on success, or -1 without GTK 3 or a desktop to show it on.
int window_open(void);
// Shows the window until it is closed or window_quit is called.
void window_run(void);
// These two can be called from any thread.
void window_set(const char *status, const char *detail);
void window_quit(void);
