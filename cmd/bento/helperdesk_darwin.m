





#include <stdlib.h>
#import <AppKit/AppKit.h>

extern void bentoHelperMenu(int item);
extern void bentoHelperReopen(void);
extern void bentoHelperPolicy(int moment, int was, int asked, int took);


enum { dockBeforeLaunch, dockLaunched, dockReopen, dockMark, dockAfterReopen, dockHide };






static void helperKeepAccessory(int moment) {
	if (NSApp == nil) {
		return;
	}
	NSApplicationActivationPolicy was = NSApp.activationPolicy;
	BOOL asked = NO, took = YES;
	if (was != NSApplicationActivationPolicyAccessory) {
		asked = YES;
		took = [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
	}
	bentoHelperPolicy(moment, (int)was, asked, took);
}






@interface BentoHelperApp : NSObject <NSApplicationDelegate>
@end

@implementation BentoHelperApp
- (void)applicationWillFinishLaunching:(NSNotification *)note {
	helperKeepAccessory(dockBeforeLaunch);
}

- (void)applicationDidFinishLaunching:(NSNotification *)note {
	helperKeepAccessory(dockLaunched);
}

- (BOOL)applicationShouldHandleReopen:(NSApplication *)sender hasVisibleWindows:(BOOL)flag {
	bentoHelperReopen();
	helperKeepAccessory(dockReopen);
	
	
	
	dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 2 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
		helperKeepAccessory(dockAfterReopen);
	});
	return NO;
}
@end

static BentoHelperApp *helperApp;

@interface BentoHelperMark : NSObject
@property (strong) NSStatusItem *item;
@end

@implementation BentoHelperMark
- (void)open:(id)sender { bentoHelperMenu(0); }
- (void)stopAgents:(id)sender { bentoHelperMenu(1); }
- (void)stopAll:(id)sender { bentoHelperMenu(2); }
- (void)row:(NSMenuItem *)sender { bentoHelperMenu(3 + (int)sender.tag); }
@end

static BentoHelperMark *helperMark;




void helperRunApp(void) {
	[NSApplication sharedApplication];
	helperApp = [BentoHelperApp new];
	NSApp.delegate = helperApp;
	[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
	[NSApp run];
}






static NSImage *helperMarkImage(void) {
	NSImage *img = [NSImage imageWithSize:NSMakeSize(18, 18) flipped:YES drawingHandler:^BOOL(NSRect r) {
		const NSRect trays[4] = {
			{{1, 1}, {8, 16}}, {{10, 1}, {7, 5}}, {{10, 7}, {7, 4}}, {{10, 12}, {7, 5}},
		};
		[[NSColor blackColor] setFill];
		for (int i = 0; i < 4; i++) {
			[[NSBezierPath bezierPathWithRoundedRect:trays[i] xRadius:1.25 yRadius:1.25] fill];
		}
		return YES;
	}];
	img.template = YES;
	return img;
}







void helperShowMark(char *head, char *lines, char *opens, char *open, char *stopAgents, char *stopAll) {
	NSString *first = [NSString stringWithUTF8String:head];
	NSString *text = [NSString stringWithUTF8String:lines];
	NSString *clicks = [NSString stringWithUTF8String:opens];
	NSString *openTitle = [NSString stringWithUTF8String:open];
	NSString *agentsTitle = [NSString stringWithUTF8String:stopAgents];
	NSString *allTitle = [NSString stringWithUTF8String:stopAll];
	free(head);
	free(lines);
	free(opens);
	free(open);
	free(stopAgents);
	free(stopAll);
	dispatch_async(dispatch_get_main_queue(), ^{
		if (helperMark == nil) {
			helperMark = [BentoHelperMark new];
			helperMark.item = [[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength];
			helperMark.item.button.image = helperMarkImage();
		}
		helperKeepAccessory(dockMark);
		NSMenu *menu = [NSMenu new];
		menu.autoenablesItems = NO;
		NSMenuItem *headItem = [menu addItemWithTitle:first action:nil keyEquivalent:@""];
		headItem.enabled = NO;
		NSArray<NSString *> *rows = text.length > 0 ? [text componentsSeparatedByString:@"\n"] : @[];
		for (NSUInteger i = 0; i < rows.count; i++) {
			BOOL opens = i < clicks.length && [clicks characterAtIndex:i] == '1';
			NSMenuItem *it = [menu addItemWithTitle:rows[i] action:(opens ? @selector(row:) : nil) keyEquivalent:@""];
			it.tag = (NSInteger)i;
			it.target = opens ? helperMark : nil;
			it.enabled = opens;
		}
		[menu addItem:[NSMenuItem separatorItem]];
		NSMenuItem *openItem = [menu addItemWithTitle:openTitle action:@selector(open:) keyEquivalent:@""];
		openItem.target = helperMark;
		if (agentsTitle.length > 0) {
			NSMenuItem *agents = [menu addItemWithTitle:agentsTitle action:@selector(stopAgents:) keyEquivalent:@""];
			agents.target = helperMark;
		}
		NSMenuItem *all = [menu addItemWithTitle:allTitle action:@selector(stopAll:) keyEquivalent:@""];
		all.target = helperMark;
		helperMark.item.menu = menu;
	});
}

void helperHideMark(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (helperMark != nil) {
			[[NSStatusBar systemStatusBar] removeStatusItem:helperMark.item];
			helperMark = nil;
		}
		
		
		helperKeepAccessory(dockHide);
	});
}

int helperConfirm(char *title, char *message, char *confirm) {
	NSString *t = [NSString stringWithUTF8String:title];
	NSString *m = [NSString stringWithUTF8String:message];
	NSString *c = [NSString stringWithUTF8String:confirm];
	free(title);
	free(message);
	free(confirm);
	__block NSModalResponse r = 0;
	void (^ask)(void) = ^{
		NSAlert *a = [NSAlert new];
		a.alertStyle = NSAlertStyleWarning;
		a.messageText = t;
		a.informativeText = m;
		NSButton *cancel = [a addButtonWithTitle:@"Cancel"];
		cancel.keyEquivalent = @"\r";
		NSButton *ok = [a addButtonWithTitle:c];
		ok.hasDestructiveAction = YES;
		ok.keyEquivalent = @"";
		[NSApp activateIgnoringOtherApps:YES];
		r = [a runModal];
	};
	if ([NSThread isMainThread]) {
		ask();
	} else {
		dispatch_sync(dispatch_get_main_queue(), ask);
	}
	return r == NSAlertSecondButtonReturn;
}
