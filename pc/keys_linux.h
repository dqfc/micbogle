// Presses keys for whichever window is selected.
typedef struct key_presser key_presser;

// Returns NULL if this desktop doesn't let us.
key_presser *keys_open(void);
// code is an X11 key code. Returns 0 on success.
int keys_press(key_presser *k, int code, int down);
void keys_close(key_presser *k);
