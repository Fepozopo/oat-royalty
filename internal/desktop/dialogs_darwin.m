// Application-modal macOS file picker for the Gio desktop window.
#import <AppKit/AppKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#include <string.h>
#include "dialogs_darwin.h"

// OATPick runs NSOpenPanel for a single file and copies the path before AppKit releases the panel's objects.
int OATPick(const char *title, const char *extension, char **path) {
    @autoreleasepool {
        NSOpenPanel *panel = [NSOpenPanel openPanel];
        panel.message = [NSString stringWithUTF8String:title];
        panel.canChooseFiles = YES;
        panel.canChooseDirectories = NO;
        panel.allowsMultipleSelection = NO;
        UTType *type = [UTType typeWithFilenameExtension:[NSString stringWithUTF8String:extension]];
        if (type == nil) {
            return -1;
        }
        panel.allowedContentTypes = @[type];
        if ([panel runModal] != NSModalResponseOK) {
            return 0;
        }
        const char *selected = [panel.URL fileSystemRepresentation];
        *path = selected == NULL ? NULL : strdup(selected);
        return *path == NULL ? -1 : 1;
    }
}
