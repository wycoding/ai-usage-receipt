//go:build darwin && cgo

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>

extern char *receiptScan(const char *action);
extern void receiptQuit(void);

@interface ReceiptApp : NSObject <NSApplicationDelegate, WKScriptMessageHandlerWithReply, WKNavigationDelegate>
@property(nonatomic, strong) NSWindow *window;
@property(nonatomic, strong) WKWebView *view;
@property(nonatomic, copy) NSString *page;
@property(nonatomic) BOOL scanning;
@end

static NSMenu *makeMenu(NSString *name) {
    NSMenuItem *item = [NSApp.mainMenu addItemWithTitle:name action:nil keyEquivalent:@""];
    item.submenu = [[NSMenu alloc] initWithTitle:name];
    return item.submenu;
}

@implementation ReceiptApp
- (void)bringForward {
    [NSApp unhide:nil];
    if (self.window.miniaturized) [self.window deminiaturize:nil];
    [self.window makeKeyAndOrderFront:nil];
    [NSApp activateIgnoringOtherApps:YES];
}

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    NSApp.mainMenu = [NSMenu new];
    NSMenu *app = makeMenu(@"AI 消费小票");
    [app addItemWithTitle:@"隐藏 AI 消费小票" action:@selector(hide:) keyEquivalent:@"h"];
    [app addItemWithTitle:@"退出 AI 消费小票" action:@selector(terminate:) keyEquivalent:@"q"];
    NSMenu *file = makeMenu(@"文件");
    [file addItemWithTitle:@"保存 PNG…" action:@selector(saveReceipt:) keyEquivalent:@"s"].target = self;
    [file addItemWithTitle:@"重新扫描" action:@selector(refreshReceipt:) keyEquivalent:@"r"].target = self;
    [file addItemWithTitle:@"关闭窗口" action:@selector(performClose:) keyEquivalent:@"w"];
    NSMenu *edit = makeMenu(@"编辑");
    [edit addItemWithTitle:@"撤销" action:@selector(undo:) keyEquivalent:@"z"];
    [edit addItemWithTitle:@"剪切" action:@selector(cut:) keyEquivalent:@"x"];
    [edit addItemWithTitle:@"复制" action:@selector(copy:) keyEquivalent:@"c"];
    [edit addItemWithTitle:@"粘贴" action:@selector(paste:) keyEquivalent:@"v"];
    [edit addItemWithTitle:@"全选" action:@selector(selectAll:) keyEquivalent:@"a"];
    NSMenu *window = makeMenu(@"窗口");
    [window addItemWithTitle:@"最小化" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
    [window addItemWithTitle:@"缩放" action:@selector(performZoom:) keyEquivalent:@""];
    NSApp.windowsMenu = window;

    NSRect visible = NSScreen.mainScreen.visibleFrame;
    NSRect frame = NSMakeRect(0, 0, MIN(1040, visible.size.width-40), MIN(800, visible.size.height-64));
    self.window = [[NSWindow alloc] initWithContentRect:frame
        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
                  NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
        backing:NSBackingStoreBuffered defer:NO];
    self.window.title = @"AI 消费小票";
    self.window.releasedWhenClosed = NO;
    self.window.contentMinSize = NSMakeSize(800, 550);
    [self.window center];
    [self.window setFrameAutosaveName:@"ReceiptMainWindow"];
    WKWebViewConfiguration *config = [WKWebViewConfiguration new];
    config.websiteDataStore = WKWebsiteDataStore.nonPersistentDataStore;
    [config.userContentController addScriptMessageHandlerWithReply:self
        contentWorld:WKContentWorld.pageWorld name:@"receipt"];
    self.view = [[WKWebView alloc] initWithFrame:frame configuration:config];
    self.view.navigationDelegate = self;
    self.window.contentView = self.view;
    [self.view loadHTMLString:self.page baseURL:nil];
    [self bringForward];
}

- (BOOL)applicationShouldHandleReopen:(NSApplication *)app hasVisibleWindows:(BOOL)visible {
    [self bringForward];
    return YES;
}

- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)app { return YES; }
- (void)applicationWillTerminate:(NSNotification *)notification { receiptQuit(); }

- (void)webView:(WKWebView *)view decidePolicyForNavigationAction:(WKNavigationAction *)action
        decisionHandler:(void (^)(WKNavigationActionPolicy))decision {
    BOOL local = action.targetFrame.isMainFrame &&
                 [action.request.URL.absoluteString isEqualToString:@"about:blank"];
    decision(local ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}

- (void)webViewWebContentProcessDidTerminate:(WKWebView *)view {
    [view loadHTMLString:self.page baseURL:nil];
}

- (void)saveReceipt:(id)sender {
    [self.view evaluateJavaScript:@"if (!document.querySelector('dialog[open]') && $('loading').hidden) $('save').click()" completionHandler:nil];
}
- (void)refreshReceipt:(id)sender {
    [self.view evaluateJavaScript:@"if (!document.querySelector('dialog[open]') && $('loading').hidden) $('fresh').click()" completionHandler:nil];
}

- (void)userContentController:(WKUserContentController *)controller
    didReceiveScriptMessage:(WKScriptMessage *)message
    replyHandler:(void (^)(id, NSString *))reply {
    if (message.webView != self.view || !message.frameInfo.isMainFrame ||
        ![message.body isKindOfClass:NSDictionary.class]) {
        reply(nil, @"无效的窗口请求");
        return;
    }
    NSDictionary *body = message.body;
    NSString *command = body[@"action"];
    if ([@"scan" isEqual:command] || [@"check" isEqual:command] || [@"poll" isEqual:command] || [@"clear" isEqual:command]) {
        if (self.scanning) { reply(nil, @"正在扫描，请稍候"); return; }
        self.scanning = YES;
        dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
            char *bytes = receiptScan(command.UTF8String);
            NSString *result = [NSString stringWithUTF8String:bytes];
            free(bytes);
            dispatch_async(dispatch_get_main_queue(), ^{
                self.scanning = NO;
                if ([result hasPrefix:@"{"]) reply(result, nil);
                else reply(nil, result ?: @"扫描失败");
            });
        });
        return;
    }
    if (!([@"save" isEqual:command] || [@"copy" isEqual:command]) ||
        ![body[@"png"] isKindOfClass:NSString.class]) {
        reply(nil, @"不支持的操作");
        return;
    }
    NSData *png = [[NSData alloc] initWithBase64EncodedString:body[@"png"] options:0];
    if (png.length < 24 || memcmp(png.bytes, "\x89PNG\r\n\x1a\n", 8)) {
        reply(nil, @"无法生成图片");
        return;
    }
    if ([@"copy" isEqual:command]) {
        NSPasteboard *board = NSPasteboard.generalPasteboard;
        [board clearContents];
        if ([board setData:png forType:NSPasteboardTypePNG]) reply(@YES, nil);
        else reply(nil, @"未能复制图片，请尝试保存 PNG");
        return;
    }
    NSSavePanel *panel = [NSSavePanel savePanel];
    panel.allowedContentTypes = @[UTTypePNG];
    panel.canCreateDirectories = YES;
    NSString *name = body[@"name"];
    panel.nameFieldStringValue = [name isKindOfClass:NSString.class] ? name.lastPathComponent : @"AI消费小票.png";
    [panel beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse response) {
        if (response != NSModalResponseOK) { reply(@NO, nil); return; }
        NSError *error = nil;
        if ([png writeToURL:panel.URL options:NSDataWritingAtomic error:&error]) reply(@YES, nil);
        else reply(nil, error.localizedDescription ?: @"无法保存图片");
    }];
}
@end

void runReceiptWindow(const char *html) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
        __attribute__((objc_precise_lifetime)) ReceiptApp *delegate = [ReceiptApp new];
        delegate.page = [NSString stringWithUTF8String:html];
        NSApp.delegate = delegate;
        [NSApp run];
    }
}
