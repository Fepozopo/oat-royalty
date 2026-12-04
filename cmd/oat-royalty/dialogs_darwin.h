// AppKit entry points called by the Go desktop launcher on its main thread.
#ifndef OAT_DIALOGS_DARWIN_H
#define OAT_DIALOGS_DARWIN_H

// OATStart registers this process as an AppKit desktop application.
void OATStart(void);

// OATPick selects a file of the given extension. It returns 1 with a malloc-owned UTF-8 path, 0 on cancel, or -1 on error.
int OATPick(const char *title, const char *extension, char **path);

// OATNotify shows a modal message; failed selects the critical alert style.
void OATNotify(const char *title, const char *message, int failed);

#endif
