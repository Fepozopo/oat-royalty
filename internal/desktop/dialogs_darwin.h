// Native AppKit picker called by Gio on the main thread.
#ifndef OAT_DIALOGS_DARWIN_H
#define OAT_DIALOGS_DARWIN_H

// OATPick selects a file of the given extension. It returns 1 with a malloc-owned UTF-8 path, 0 on cancel, or -1 on error.
int OATPick(const char *title, const char *extension, char **path);

#endif
