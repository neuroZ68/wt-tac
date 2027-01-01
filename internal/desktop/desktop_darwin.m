//go:build darwin && cgo

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

#include "desktop_darwin.h"

@interface WTTacApp : NSObject <NSApplicationDelegate, NSWindowDelegate, WKNavigationDelegate, WKUIDelegate, WKDownloadDelegate>
@property(nonatomic, strong) NSWindow *window;
@property(nonatomic, strong) WKWebView *webView;
@property(nonatomic, strong) NSURL *homeURL;
@property(nonatomic, strong) id<NSObject> activity;
@end

static WTTacApp *gApp = nil;

// -[NSApplication stop:] only takes effect after the next event, so post one.
static void stopRunLoop(void) {
    [NSApp stop:nil];
    NSEvent *wake = [NSEvent otherEventWithType:NSEventTypeApplicationDefined
                                       location:NSZeroPoint
                                  modifierFlags:0
                                      timestamp:0
                                   windowNumber:0
                                        context:nil
                                        subtype:0
                                          data1:0
                                          data2:0];
    [NSApp postEvent:wake atStart:YES];
}

@implementation WTTacApp

- (void)applicationDidFinishLaunching:(NSNotification *)note {
    // Finder and `open` activate bundled apps themselves (and `open -g` must stay in the background).
    if (![NSBundle.mainBundle.bundlePath hasSuffix:@".app"]) {
        [NSApp activateIgnoringOtherApps:YES];
    }
}

- (BOOL)applicationShouldHandleReopen:(NSApplication *)app hasVisibleWindows:(BOOL)visible {
    [self.window makeKeyAndOrderFront:nil];
    return YES;
}

// Quit, Dock Quit and logout end the process without returning to Go.
- (void)applicationWillTerminate:(NSNotification *)note {
    wttacWillTerminate();
}

- (void)windowWillClose:(NSNotification *)note {
    stopRunLoop();
}

- (void)reloadPage:(id)sender {
    [self.webView loadRequest:[NSURLRequest requestWithURL:self.homeURL]];
}

- (void)toggleLAN:(NSMenuItem *)item {
    BOOL on = item.state == NSControlStateValueOn;
    NSAlert *alert = [[NSAlert alloc] init];
    alert.messageText = on ? @"Turn off phone/iPad access?" : @"Allow phone/iPad access?";
    alert.informativeText = on ? @"WT-TAC will restart and only accept connections from this Mac."
                               : @"WT-TAC will restart. Anyone on the same network will then be able to open and control it.";
    [alert addButtonWithTitle:@"Restart"];
    [alert addButtonWithTitle:@"Cancel"];
    [alert beginSheetModalForWindow:self.window
                  completionHandler:^(NSModalResponse result) {
                    if (result == NSAlertFirstButtonReturn) {
                        wttacToggleLAN();
                    }
                  }];
}

- (void)openExternally:(NSURL *)url {
    NSString *scheme = url.scheme.lowercaseString;
    if ([@[ @"http", @"https", @"mailto" ] containsObject:scheme ?: @""]) {
        [NSWorkspace.sharedWorkspace openURL:url];
    }
}

- (BOOL)isLocal:(NSURL *)url {
    if ([@[ @"about", @"blob", @"data" ] containsObject:url.scheme.lowercaseString ?: @""]) {
        return YES;
    }
    return [url.scheme isEqualToString:self.homeURL.scheme] && [url.host isEqualToString:self.homeURL.host] &&
           (url.port == self.homeURL.port || [url.port isEqual:self.homeURL.port]);
}

- (void)webView:(WKWebView *)webView
    decidePolicyForNavigationAction:(WKNavigationAction *)action
                    decisionHandler:(void (^)(WKNavigationActionPolicy))decide {
    if (action.shouldPerformDownload) {
        decide(WKNavigationActionPolicyDownload);
    } else if (action.targetFrame.isMainFrame && ![self isLocal:action.request.URL]) {
        [self openExternally:action.request.URL];
        decide(WKNavigationActionPolicyCancel);
    } else {
        decide(WKNavigationActionPolicyAllow);
    }
}

- (void)webView:(WKWebView *)webView
    decidePolicyForNavigationResponse:(WKNavigationResponse *)response
                      decisionHandler:(void (^)(WKNavigationResponsePolicy))decide {
    decide(response.canShowMIMEType ? WKNavigationResponsePolicyAllow : WKNavigationResponsePolicyDownload);
}

// target="_blank" links open in the default browser.
- (WKWebView *)webView:(WKWebView *)webView
    createWebViewWithConfiguration:(WKWebViewConfiguration *)config
               forNavigationAction:(WKNavigationAction *)action
                    windowFeatures:(WKWindowFeatures *)features {
    [self openExternally:action.request.URL];
    return nil;
}

- (void)webViewWebContentProcessDidTerminate:(WKWebView *)webView {
    [self reloadPage:nil];
}

- (void)webView:(WKWebView *)webView navigationAction:(WKNavigationAction *)action didBecomeDownload:(WKDownload *)download {
    download.delegate = self;
}

- (void)webView:(WKWebView *)webView navigationResponse:(WKNavigationResponse *)response didBecomeDownload:(WKDownload *)download {
    download.delegate = self;
}

- (void)download:(WKDownload *)download
    decideDestinationUsingResponse:(NSURLResponse *)response
                 suggestedFilename:(NSString *)name
                 completionHandler:(void (^)(NSURL *))done {
    NSSavePanel *panel = [NSSavePanel savePanel];
    panel.nameFieldStringValue = name;
    [panel beginSheetModalForWindow:self.window
                  completionHandler:^(NSModalResponse result) {
                    if (result != NSModalResponseOK) {
                        done(nil);
                        return;
                    }
                    // WebKit refuses to overwrite; the panel has already confirmed the replacement.
                    [NSFileManager.defaultManager removeItemAtURL:panel.URL error:nil];
                    done(panel.URL);
                  }];
}

@end

static NSMenu *addMenu(NSMenu *bar, NSString *title) {
    NSMenuItem *item = [bar addItemWithTitle:title action:nil keyEquivalent:@""];
    NSMenu *menu = [[NSMenu alloc] initWithTitle:title];
    item.submenu = menu;
    return menu;
}

// Without an Edit menu, Cmd+C / Cmd+V / Cmd+A do nothing inside the web view.
// lanMenu: -1 hides the phone/iPad switch, 0 shows it off, 1 shows it on.
static void installMenus(int lanMenu) {
    NSMenu *bar = [[NSMenu alloc] init];

    NSMenu *app = addMenu(bar, @"WT-TAC");
    [app addItemWithTitle:@"About WT-TAC" action:@selector(orderFrontStandardAboutPanel:) keyEquivalent:@""];
    [app addItem:NSMenuItem.separatorItem];
    if (lanMenu >= 0) {
        NSMenuItem *lan = [app addItemWithTitle:@"Allow Phone/iPad Access" action:@selector(toggleLAN:) keyEquivalent:@""];
        lan.target = gApp;
        lan.state = lanMenu ? NSControlStateValueOn : NSControlStateValueOff;
        [app addItem:NSMenuItem.separatorItem];
    }
    [app addItemWithTitle:@"Hide WT-TAC" action:@selector(hide:) keyEquivalent:@"h"];
    NSMenuItem *others = [app addItemWithTitle:@"Hide Others" action:@selector(hideOtherApplications:) keyEquivalent:@"h"];
    others.keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagOption;
    [app addItem:NSMenuItem.separatorItem];
    [app addItemWithTitle:@"Quit WT-TAC" action:@selector(terminate:) keyEquivalent:@"q"];

    NSMenu *edit = addMenu(bar, @"Edit");
    [edit addItemWithTitle:@"Undo" action:@selector(undo:) keyEquivalent:@"z"];
    [edit addItemWithTitle:@"Redo" action:@selector(redo:) keyEquivalent:@"Z"];
    [edit addItem:NSMenuItem.separatorItem];
    [edit addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
    [edit addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
    [edit addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
    [edit addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];

    NSMenu *view = addMenu(bar, @"View");
    [view addItemWithTitle:@"Reload" action:@selector(reloadPage:) keyEquivalent:@"r"].target = gApp;
    NSMenuItem *full = [view addItemWithTitle:@"Enter Full Screen" action:@selector(toggleFullScreen:) keyEquivalent:@"f"];
    full.keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagControl;

    NSMenu *window = addMenu(bar, @"Window");
    [window addItemWithTitle:@"Minimize" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
    [window addItemWithTitle:@"Zoom" action:@selector(performZoom:) keyEquivalent:@""];
    [window addItemWithTitle:@"Close" action:@selector(performClose:) keyEquivalent:@"w"];

    NSApp.mainMenu = bar;
    NSApp.windowsMenu = window;
}

int wttac_run_window(const char *title, const char *url, int width, int height, int debug, int lanMenu) {
    @autoreleasepool {
        // No logged-in desktop session (for example over SSH): let Go fall back.
        CFDictionaryRef session = CGSessionCopyCurrentDictionary();
        if (session == NULL) {
            return 1;
        }
        CFRelease(session);

        [NSApplication sharedApplication];
        NSApp.activationPolicy = NSApplicationActivationPolicyRegular;
        gApp = [[WTTacApp alloc] init];
        gApp.homeURL = [NSURL URLWithString:@(url)];
        NSApp.delegate = gApp;
        installMenus(lanMenu);

        // War Thunder usually covers this window; keep App Nap from pausing live telemetry behind it.
        gApp.activity = [NSProcessInfo.processInfo beginActivityWithOptions:NSActivityUserInitiatedAllowingIdleSystemSleep
                                                                     reason:@"Live War Thunder telemetry"];

        NSRect screen = NSScreen.mainScreen.visibleFrame;
        NSRect frame = NSMakeRect(0, 0, MIN(width, NSWidth(screen)), MIN(height, NSHeight(screen)));
        NSWindow *window = [[NSWindow alloc] initWithContentRect:frame
                                                       styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
                                                                 NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
                                                         backing:NSBackingStoreBuffered
                                                           defer:NO];
        window.releasedWhenClosed = NO;
        window.title = @(title);
        window.minSize = NSMakeSize(800, 560);
        window.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
        window.titlebarAppearsTransparent = YES;
        NSColor *background = [NSColor colorWithSRGBRed:0.016 green:0.031 blue:0.063 alpha:1]; // #040810
        window.backgroundColor = background;
        window.delegate = gApp;
        [window center];
        [window setFrameAutosaveName:@"WTTacMain"];

        WKWebViewConfiguration *config = [[WKWebViewConfiguration alloc] init];
        config.mediaTypesRequiringUserActionForPlayback = WKAudiovisualMediaTypeNone; // POI lock tone
        WKWebView *web = [[WKWebView alloc] initWithFrame:frame configuration:config];
        web.navigationDelegate = gApp;
        web.UIDelegate = gApp;
        web.underPageBackgroundColor = background;
        if (@available(macOS 13.3, *)) {
            web.inspectable = debug != 0;
        }
        window.contentView = web;
        gApp.window = window;
        gApp.webView = web;

        [gApp reloadPage:nil];
        [window makeKeyAndOrderFront:nil];
        [NSApp run];

        [NSProcessInfo.processInfo endActivity:gApp.activity];
        return 0;
    }
}

void wttac_close_window(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
      [gApp.window close];
    });
}

// Brings another running WT-TAC window process to the front. Returns 1 if one was found.
int wttac_focus_existing(void) {
    @autoreleasepool {
        for (NSRunningApplication *app in NSWorkspace.sharedWorkspace.runningApplications) {
            if (app.processIdentifier == getpid() || app.activationPolicy != NSApplicationActivationPolicyRegular ||
                ![app.executableURL.lastPathComponent hasPrefix:@"wt-tac"]) {
                continue;
            }
            if (![app.bundleURL.pathExtension isEqualToString:@"app"]) {
                [app activateWithOptions:NSApplicationActivateAllWindows];
                return 1;
            }
            dispatch_semaphore_t done = dispatch_semaphore_create(0);
            [NSWorkspace.sharedWorkspace openApplicationAtURL:app.bundleURL
                                                configuration:[NSWorkspaceOpenConfiguration configuration]
                                            completionHandler:^(NSRunningApplication *a, NSError *e) {
                                              dispatch_semaphore_signal(done);
                                            }];
            dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, 3 * NSEC_PER_SEC));
            return 1;
        }
        return 0;
    }
}
