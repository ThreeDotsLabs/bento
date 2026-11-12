//go:build darwin

package mermaid

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework Foundation -framework WebKit
//#import <Foundation/Foundation.h>
//#import <WebKit/WebKit.h>
//#include <signal.h>
//#include <unistd.h>
//#include <stdint.h>
//#include <stdlib.h>
//extern void bentoMermaidDone(uintptr_t id, char *png, char *err);
//@interface BentoMermaid : NSObject <WKNavigationDelegate, WKUIDelegate>
//@property(nonatomic, copy) NSString *script, *page, *rules, *body;
//@property(nonatomic, strong) WKWebView *view;
//@property(nonatomic, strong) WKContentWorld *world;
//@property(nonatomic) BOOL starting, ready, loaded;
//@property(nonatomic, strong) NSMutableArray *waiting;
//@end
//static BentoMermaid *bentoMermaid;
//static void bentoFail(uintptr_t id, NSString *msg) {
//	bentoMermaidDone(id, NULL, (char *)msg.UTF8String);
//}
//@implementation BentoMermaid
//- (void)start {
//	if (self.starting || self.view != nil) {
//		return;
//	}
//	self.starting = YES;
//	NSString *tmp = NSProcessInfo.processInfo.environment[@"TMPDIR"] ?: NSTemporaryDirectory();
//	NSURL *dir = [NSURL fileURLWithPath:[tmp stringByAppendingPathComponent:@"bento-mermaid-rules"] isDirectory:YES];
//	[[NSFileManager defaultManager] createDirectoryAtURL:dir withIntermediateDirectories:YES attributes:nil error:nil];
//	WKContentRuleListStore *store = [WKContentRuleListStore storeWithURL:dir];
//	[store compileContentRuleListForIdentifier:@"bento-mermaid" encodedContentRuleList:self.rules completionHandler:^(WKContentRuleList *list, NSError *error) {
//		dispatch_async(dispatch_get_main_queue(), ^{
//			self.starting = NO;
//			if (list == nil) {
//				[self failWaiting:[NSString stringWithFormat:@"blocking rules: %@", error.localizedDescription]];
//				return;
//			}
//			[self open:list];
//		});
//	}];
//}
//- (void)open:(WKContentRuleList *)list {
//	self.world = [WKContentWorld worldWithName:@"bento-mermaid"];
//	WKWebViewConfiguration *cfg = [[WKWebViewConfiguration alloc] init];
//	cfg.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore];
//	cfg.preferences.javaScriptCanOpenWindowsAutomatically = NO;
//	cfg.defaultWebpagePreferences.allowsContentJavaScript = NO;
//	cfg.defaultWebpagePreferences.lockdownModeEnabled = YES;
//	[cfg.userContentController addContentRuleList:list];
//	WKUserScript *s = [[WKUserScript alloc] initWithSource:self.script
//		injectionTime:WKUserScriptInjectionTimeAtDocumentEnd
//		forMainFrameOnly:YES
//		inContentWorld:self.world];
//	[cfg.userContentController addUserScript:s];
//	self.loaded = NO;
//	self.view = [[WKWebView alloc] initWithFrame:NSMakeRect(0, 0, 1600, 1200) configuration:cfg];
//	self.view.navigationDelegate = self;
//	self.view.UIDelegate = self;
//	[self.view loadHTMLString:self.page baseURL:nil];
//}
//- (void)failWaiting:(NSString *)msg {
//	NSArray *w = self.waiting;
//	self.waiting = [NSMutableArray array];
//	for (NSDictionary *job in w) {
//		bentoFail([job[@"id"] unsignedLongValue], msg);
//	}
//}
//- (void)reset {
//	if (self.view != nil) {
//		int pid = [[self.view valueForKey:@"_webProcessIdentifier"] intValue];
//		if (pid > 0 && pid != getpid()) {
//			kill(pid, SIGKILL);
//		}
//	}
//	self.view.navigationDelegate = nil;
//	self.view.UIDelegate = nil;
//	[self.view stopLoading];
//	self.view = nil;
//	self.ready = NO;
//}
//- (void)draw:(NSDictionary *)job {
//	if (!self.ready) {
//		[self.waiting addObject:job];
//		[self start];
//		return;
//	}
//	uintptr_t jobID = [job[@"id"] unsignedLongValue];
//	[self.view callAsyncJavaScript:self.body
//		arguments:job[@"args"]
//		inFrame:nil
//		inContentWorld:self.world
//		completionHandler:^(id result, NSError *error) {
//			if (error != nil) {
//				NSString *msg = error.userInfo[@"WKJavaScriptExceptionMessage"] ?: error.localizedDescription;
//				bentoFail(jobID, msg);
//				return;
//			}
//			if (![result isKindOfClass:[NSString class]]) {
//				bentoFail(jobID, @"mermaid returned no picture");
//				return;
//			}
//			bentoMermaidDone(jobID, (char *)((NSString *)result).UTF8String, NULL);
//		}];
//}
//- (void)webView:(WKWebView *)webView decidePolicyForNavigationAction:(WKNavigationAction *)action decisionHandler:(void (^)(WKNavigationActionPolicy))handler {
//	if (self.loaded || action.targetFrame == nil || !action.targetFrame.isMainFrame) {
//		handler(WKNavigationActionPolicyCancel);
//		return;
//	}
//	self.loaded = YES;
//	handler(WKNavigationActionPolicyAllow);
//}
//- (void)webView:(WKWebView *)webView didFinishNavigation:(WKNavigation *)navigation {
//	self.ready = YES;
//	NSArray *w = self.waiting;
//	self.waiting = [NSMutableArray array];
//	for (NSDictionary *job in w) {
//		[self draw:job];
//	}
//}
//- (void)webView:(WKWebView *)webView didFailNavigation:(WKNavigation *)navigation withError:(NSError *)error {
//	[self reset];
//	[self failWaiting:error.localizedDescription];
//}
//- (void)webView:(WKWebView *)webView didFailProvisionalNavigation:(WKNavigation *)navigation withError:(NSError *)error {
//	[self reset];
//	[self failWaiting:error.localizedDescription];
//}
//- (void)webViewWebContentProcessDidTerminate:(WKWebView *)webView {
//	[self reset];
//}
//- (WKWebView *)webView:(WKWebView *)webView createWebViewWithConfiguration:(WKWebViewConfiguration *)cfg forNavigationAction:(WKNavigationAction *)action windowFeatures:(WKWindowFeatures *)features {
//	return nil;
//}
//@end
//static void bentoMermaidDraw(uintptr_t id, const char *script, const char *page, const char *rules, const char *body, const char *src, int dark, double scale, int maxSide, int maxPixels) {
//	NSString *s = script ? [NSString stringWithUTF8String:script] : nil;
//	NSString *p = [NSString stringWithUTF8String:page];
//	NSString *r = [NSString stringWithUTF8String:rules];
//	NSString *b = [NSString stringWithUTF8String:body];
//	NSString *text = [NSString stringWithUTF8String:src];
//	if ((script != NULL && s == nil) || p == nil || r == nil || b == nil || text == nil) {
//		bentoFail(id, @"not valid UTF-8");
//		return;
//	}
//	NSDictionary *job = @{
//		@"id": @(id),
//		@"args": @{
//			@"src": text,
//			@"dark": @(dark != 0),
//			@"scale": @(scale),
//			@"maxSide": @(maxSide),
//			@"maxPixels": @(maxPixels),
//		},
//	};
//	dispatch_async(dispatch_get_main_queue(), ^{
//		if (bentoMermaid == nil) {
//			bentoMermaid = [[BentoMermaid alloc] init];
//			bentoMermaid.waiting = [NSMutableArray array];
//		}
//		if (s != nil) {
//			bentoMermaid.script = s;
//		}
//		bentoMermaid.page = p;
//		bentoMermaid.rules = r;
//		bentoMermaid.body = b;
//		[bentoMermaid draw:job];
//	});
//}
//static void bentoMermaidReset(void) {
//	dispatch_async(dispatch_get_main_queue(), ^{
//		[bentoMermaid reset];
//		[bentoMermaid failWaiting:@"reset"];
//	});
//}
//static int bentoMermaidProcessID(void) {
//	__block int pid = 0;
//	dispatch_sync(dispatch_get_main_queue(), ^{
//		if (bentoMermaid.view != nil) {
//			pid = [[bentoMermaid.view valueForKey:@"_webProcessIdentifier"] intValue];
//		}
//	});
//	return pid;
//}
//static void bentoServeMainQueue(void) {
//	CFRunLoopRun();
//}
import "C"

import (
	"context"
	"fmt"
	"sync"
	"unsafe"
)

type result struct {
	png string
	err error
}

var (
	drawing sync.Mutex
	mu      sync.Mutex
	pending = map[uintptr]chan result{}
	nextID  uintptr
	sent    bool
)

func render(ctx context.Context, src string, o Options) (string, error) {
	return run(ctx, drawJS, src, o)
}

func run(ctx context.Context, body, src string, o Options) (string, error) {
	js, err := script()
	if err != nil {
		return "", err
	}
	drawing.Lock()
	defer drawing.Unlock()
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	mu.Lock()
	nextID++
	id := nextID
	ch := make(chan result, 1)
	pending[id] = ch
	first := !sent
	sent = true
	mu.Unlock()

	var cscript *C.char
	if first {
		cscript = C.CString(js)
		defer C.free(unsafe.Pointer(cscript))
	}
	cpage, crules, cbody, csrc := C.CString(page), C.CString(rules), C.CString(body), C.CString(src)
	defer C.free(unsafe.Pointer(cpage))
	defer C.free(unsafe.Pointer(crules))
	defer C.free(unsafe.Pointer(cbody))
	defer C.free(unsafe.Pointer(csrc))
	dark := C.int(0)
	if o.Dark {
		dark = 1
	}
	C.bentoMermaidDraw(C.uintptr_t(id), cscript, cpage, crules, cbody, csrc, dark, C.double(o.Scale), C.int(MaxSide), C.int(MaxPixels))

	select {
	case r := <-ch:
		return r.png, r.err
	case <-ctx.Done():
		mu.Lock()
		delete(pending, id)
		mu.Unlock()
		C.bentoMermaidReset()
		return "", fmt.Errorf("drawing the diagram: %w", ctx.Err())
	}
}

func ServeMainQueue() { C.bentoServeMainQueue() }

func webProcessID() int { return int(C.bentoMermaidProcessID()) }
