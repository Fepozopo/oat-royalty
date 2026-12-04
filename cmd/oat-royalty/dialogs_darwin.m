// Native macOS file pickers and alerts, hosted by the double-clickable app bundle.
#import <AppKit/AppKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#include <string.h>
#include "dialogs_darwin.h"

// OATStart makes the application visible to the Dock and completes AppKit startup before the first modal panel.
void OATStart(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
        [NSApp finishLaunching];
        if (@available(macOS 14.0, *)) {
            [NSApp activate];
        } else {
            [NSApp activateIgnoringOtherApps:YES];
        }
    }
}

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

// OATNotify uses NSAlert's modal event loop so the app stays open until the user dismisses the message.
void OATNotify(const char *title, const char *message, int failed) {
    @autoreleasepool {
        NSAlert *alert = [[NSAlert alloc] init];
        alert.messageText = [NSString stringWithUTF8String:title];
        alert.informativeText = [NSString stringWithUTF8String:message];
        alert.alertStyle = failed ? NSAlertStyleCritical : NSAlertStyleInformational;
        [alert runModal];
        [alert release];
    }
}
