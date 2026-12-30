//go:build darwin

package appmenu

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#import <AppKit/AppKit.h>
//#include <stdlib.h>
//extern void bentoMenuRestart(void);
//extern void bentoMenuQuit(void);
//extern void bentoMenuQuitAndEnd(void);
//extern void bentoMenuRebuild(int);
//extern void bentoMenuAppearance(int);
//extern void bentoMenuUndo(void);
//extern void bentoMenuSettings(int);
//extern void bentoMenuNewSpace(void);
//extern void bentoMenuWatchDemo(void);
//extern void bentoMenuSetUp(void);
//extern void bentoMenuKeys(void);
//extern void bentoMenuFeedback(void);
//extern void bentoMenuWhatsNew(void);
//extern void bentoMenuDocs(void);
//extern void bentoMenuInstallCommand(void);
//extern void bentoMenuStar(void);
//extern void bentoMenuSecure(int);
//extern void bentoMenuAwake(void);
//static const NSInteger bentoQuitTag = 0x68717574;
//static const NSInteger bentoQuitAndEndTag = 0x68716165;
//static const NSInteger bentoRestartTag = 0x68727374;
//static const NSInteger bentoRebuildTag = 0x68626c64;
//static const NSInteger bentoAppearanceTag = 0x68617070;
//static const NSInteger bentoEditTag = 0x68656474;
//static const NSInteger bentoSettingsTag = 0x68737467;
//static const NSInteger bentoNewSpaceTag = 0x686e7370;
//static const NSInteger bentoSecureEntryTag = 0x68736b65;
//static const NSInteger bentoTurnOffSecureTag = 0x68736f66;
//static const NSInteger bentoAwakeTag = 0x68617765;
//static int bentoAwakeTicked = 0;
//static int bentoSecureTicked = 0;
//static int bentoSecureHeld = 0;
//static NSString *bentoSecureWhy = @"";
//static const NSInteger bentoHelpTag = 0x68686c70;
//@interface BentoMenuTarget : NSObject
//- (void)restart:(id)sender;
//- (void)quit:(id)sender;
//- (void)quitAndEnd:(id)sender;
//- (void)rebuild:(id)sender;
//- (void)appearance:(id)sender;
//- (void)undoOverview:(id)sender;
//- (void)settings:(id)sender;
//- (void)newSpace:(id)sender;
//- (void)watchDemo:(id)sender;
//- (void)setUp:(id)sender;
//- (void)keys:(id)sender;
//- (void)feedback:(id)sender;
//- (void)whatsNew:(id)sender;
//- (void)star:(id)sender;
//- (void)secure:(id)sender;
//- (void)awake:(id)sender;
//@end
//@implementation BentoMenuTarget
//- (void)restart:(id)sender {
//	bentoMenuRestart();
//}
//- (void)quit:(id)sender {
//	bentoMenuQuit();
//}
//- (void)quitAndEnd:(id)sender {
//	bentoMenuQuitAndEnd();
//}
//- (void)rebuild:(id)sender {
//	bentoMenuRebuild([((NSMenuItem *)sender).representedObject intValue]);
//}
//- (void)appearance:(id)sender {
//	bentoMenuAppearance((int)((NSMenuItem *)sender).tag);
//}
//- (void)undoOverview:(id)sender {
//	bentoMenuUndo();
//}
//- (void)settings:(id)sender {
//	bentoMenuSettings([NSApp currentEvent].type == NSEventTypeKeyDown ? 1 : 0);
//}
//- (void)newSpace:(id)sender {
//	bentoMenuNewSpace();
//}
//- (void)watchDemo:(id)sender {
//	bentoMenuWatchDemo();
//}
//- (void)setUp:(id)sender {
//	bentoMenuSetUp();
//}
//- (void)keys:(id)sender {
//	bentoMenuKeys();
//}
//- (void)feedback:(id)sender {
//	bentoMenuFeedback();
//}
//- (void)whatsNew:(id)sender {
//	bentoMenuWhatsNew();
//}
//- (void)installCommand:(id)sender {
//	bentoMenuInstallCommand();
//}
//- (void)docs:(id)sender {
//	bentoMenuDocs();
//}
//- (void)star:(id)sender {
//	bentoMenuStar();
//}
//- (void)secure:(id)sender {
//	bentoMenuSecure(((NSMenuItem *)sender).tag == bentoTurnOffSecureTag ? 1 : 0);
//}
//- (void)awake:(id)sender {
//	bentoMenuAwake();
//}
//- (BOOL)validateMenuItem:(NSMenuItem *)item {
//	if (item.tag == bentoSecureEntryTag) {
//		return bentoSecureWhy.length == 0;
//	}
//	if (item.tag == bentoTurnOffSecureTag) {
//		return bentoSecureHeld != 0;
//	}
//	return YES;
//}
//@end
//static BentoMenuTarget *bentoTarget;
//static NSInteger bentoQuitIndex(NSMenu *menu) {
//	NSInteger at = [menu indexOfItemWithTag:bentoQuitTag];
//	if (at < 0) {
//		at = [menu indexOfItemWithTarget:nil andAction:@selector(terminate:)];
//	}
//	return at;
//}
//static void bentoAddQuit(void) {
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenu *menu = [[NSApp mainMenu] itemAtIndex:0].submenu;
//		if (menu == nil || [menu itemWithTag:bentoQuitTag] != nil) {
//			return;
//		}
//		NSInteger at = [menu indexOfItemWithTarget:nil andAction:@selector(terminate:)];
//		if (at < 0) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSMenuItem *item = [menu itemAtIndex:at];
//		item.target = bentoTarget;
//		item.action = @selector(quit:);
//		item.tag = bentoQuitTag;
//	});
//}
//static void bentoAddQuitAndEnd(const char *title) {
//	NSString *name = [NSString stringWithUTF8String:title];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenu *menu = [[NSApp mainMenu] itemAtIndex:0].submenu;
//		if (menu == nil || [menu itemWithTag:bentoQuitAndEndTag] != nil) {
//			return;
//		}
//		NSInteger at = bentoQuitIndex(menu);
//		if (at < 0) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:name action:@selector(quitAndEnd:) keyEquivalent:@"q"];
//		item.keyEquivalentModifierMask = NSEventModifierFlagOption | NSEventModifierFlagCommand;
//		item.target = bentoTarget;
//		item.tag = bentoQuitAndEndTag;
//		[menu insertItem:item atIndex:at + 1];
//	});
//}
//static void bentoAddRestart(const char *title) {
//	NSString *name = [NSString stringWithUTF8String:title];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenu *menu = [[NSApp mainMenu] itemAtIndex:0].submenu;
//		if (menu == nil || [menu itemWithTag:bentoRestartTag] != nil) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:name
//		                                              action:@selector(restart:)
//		                                       keyEquivalent:@""];
//		item.target = bentoTarget;
//		item.tag = bentoRestartTag;
//		NSInteger at = bentoQuitIndex(menu);
//		if (at < 0) {
//			at = menu.numberOfItems;
//		}
//		[menu insertItem:item atIndex:at];
//		[menu insertItem:[NSMenuItem separatorItem] atIndex:at];
//	});
//}
//static void bentoAddRebuild(int withBuild) {
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenu *menu = [[NSApp mainMenu] itemAtIndex:0].submenu;
//		if (menu == nil || [menu itemWithTag:bentoRebuildTag] != nil) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSInteger at = [menu indexOfItemWithTag:bentoRestartTag];
//		if (at >= 0) {
//			at++;
//		} else {
//			at = bentoQuitIndex(menu);
//			if (at < 0) {
//				at = menu.numberOfItems;
//			}
//		}
//		NSString *titles[] = {@"Build & Restart", @"Update & Restart"};
//		int first = withBuild ? 0 : 1;
//		for (int i = first; i < 2; i++) {
//			NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:titles[i]
//			                                              action:@selector(rebuild:)
//			                                       keyEquivalent:@""];
//			item.target = bentoTarget;
//			item.representedObject = @(i);
//			if (i == first) {
//				item.tag = bentoRebuildTag;
//			}
//			[menu insertItem:item atIndex:at + i - first];
//		}
//	});
//}
//static void bentoAddAppearance(char **titles, int n) {
//	NSMutableArray<NSString *> *names = [NSMutableArray array];
//	for (int i = 0; i < n; i++) {
//		[names addObject:[NSString stringWithUTF8String:titles[i]]];
//	}
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenu *menu = [[NSApp mainMenu] itemAtIndex:0].submenu;
//		if (menu == nil || [menu itemWithTag:bentoAppearanceTag] != nil) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSMenu *sub = [[NSMenu alloc] initWithTitle:@"Appearance"];
//		for (NSUInteger i = 0; i < names.count; i++) {
//			NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:names[i] action:@selector(appearance:) keyEquivalent:@""];
//			it.target = bentoTarget;
//			it.tag = (NSInteger)i;
//			[sub addItem:it];
//		}
//		NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:@"Appearance" action:nil keyEquivalent:@""];
//		item.tag = bentoAppearanceTag;
//		item.submenu = sub;
//		[menu insertItem:item atIndex:0];
//		[menu insertItem:[NSMenuItem separatorItem] atIndex:1];
//	});
//}
//static void bentoTickAppearance(int on) {
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenu *menu = [[NSApp mainMenu] itemAtIndex:0].submenu;
//		NSMenu *sub = [menu itemWithTag:bentoAppearanceTag].submenu;
//		for (NSMenuItem *it in sub.itemArray) {
//			it.state = it.tag == on ? NSControlStateValueOn : NSControlStateValueOff;
//		}
//	});
//}
//static void bentoAddSettings(const char *title) {
//	NSString *name = [NSString stringWithUTF8String:title];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenu *menu = [[NSApp mainMenu] itemAtIndex:0].submenu;
//		if (menu == nil || [menu itemWithTag:bentoSettingsTag] != nil) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:name action:@selector(settings:) keyEquivalent:@","];
//		item.keyEquivalentModifierMask = NSEventModifierFlagCommand;
//		item.target = bentoTarget;
//		item.tag = bentoSettingsTag;
//		[menu insertItem:item atIndex:0];
//		[menu insertItem:[NSMenuItem separatorItem] atIndex:1];
//	});
//}
//static void bentoAddNewSpace(const char *title) {
//	NSString *name = [NSString stringWithUTF8String:title];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenu *menu = [[NSApp mainMenu] itemAtIndex:0].submenu;
//		if (menu == nil || [menu itemWithTag:bentoNewSpaceTag] != nil) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:name action:@selector(newSpace:) keyEquivalent:@""];
//		item.target = bentoTarget;
//		item.tag = bentoNewSpaceTag;
//		NSInteger at = [menu indexOfItemWithTag:bentoSettingsTag];
//		[menu insertItem:item atIndex:at < 0 ? 0 : at + 1];
//	});
//}
//static const NSInteger bentoInstallCommandTag = 0x68696373;
//static BOOL bentoInstallCommandShown = NO;
//static void bentoAddInstallCommand(const char *title) {
//	NSString *name = [NSString stringWithUTF8String:title];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenu *menu = [[NSApp mainMenu] itemAtIndex:0].submenu;
//		if (menu == nil || [menu itemWithTag:bentoInstallCommandTag] != nil) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:name action:@selector(installCommand:) keyEquivalent:@""];
//		item.target = bentoTarget;
//		item.tag = bentoInstallCommandTag;
//		item.hidden = !bentoInstallCommandShown;
//		NSInteger at = [menu indexOfItemWithTag:bentoNewSpaceTag];
//		[menu insertItem:item atIndex:at < 0 ? 0 : at + 1];
//	});
//}
//static void bentoShowInstallCommand(int shown) {
//	dispatch_async(dispatch_get_main_queue(), ^{
//		bentoInstallCommandShown = shown != 0;
//		NSMenu *menu = [[NSApp mainMenu] itemAtIndex:0].submenu;
//		[menu itemWithTag:bentoInstallCommandTag].hidden = !bentoInstallCommandShown;
//	});
//}
//static void bentoApplySecure(NSMenu *menu) {
//	NSMenuItem *entry = [menu itemWithTag:bentoSecureEntryTag];
//	NSMenuItem *off = [menu itemWithTag:bentoTurnOffSecureTag];
//	entry.state = bentoSecureTicked ? NSControlStateValueOn : NSControlStateValueOff;
//	entry.toolTip = bentoSecureWhy.length == 0 ? nil : bentoSecureWhy;
//	(void)off;
//}
//static void bentoAddSecure(const char *entryTitle, const char *offTitle) {
//	NSString *e = [NSString stringWithUTF8String:entryTitle];
//	NSString *o = [NSString stringWithUTF8String:offTitle];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenu *menu = [[NSApp mainMenu] itemAtIndex:0].submenu;
//		if (menu == nil || [menu itemWithTag:bentoSecureEntryTag] != nil) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSInteger at = [menu indexOfItemWithTag:bentoNewSpaceTag];
//		if (at < 0) {
//			at = [menu indexOfItemWithTag:bentoSettingsTag];
//		}
//		at = at < 0 ? 0 : at + 1;
//		NSMenuItem *entry = [[NSMenuItem alloc] initWithTitle:e action:@selector(secure:) keyEquivalent:@""];
//		entry.target = bentoTarget;
//		entry.tag = bentoSecureEntryTag;
//		NSMenuItem *off = [[NSMenuItem alloc] initWithTitle:o action:@selector(secure:) keyEquivalent:@""];
//		off.target = bentoTarget;
//		off.tag = bentoTurnOffSecureTag;
//		[menu insertItem:[NSMenuItem separatorItem] atIndex:at];
//		[menu insertItem:entry atIndex:at + 1];
//		[menu insertItem:off atIndex:at + 2];
//		bentoApplySecure(menu);
//	});
//}
//static void bentoSetSecure(int ticked, int held, const char *why) {
//	NSString *w = [NSString stringWithUTF8String:why];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		bentoSecureTicked = ticked;
//		bentoSecureHeld = held;
//		bentoSecureWhy = w;
//		bentoApplySecure([[NSApp mainMenu] itemAtIndex:0].submenu);
//	});
//}
//static void bentoApplyAwake(NSMenu *menu) {
//	[menu itemWithTag:bentoAwakeTag].state = bentoAwakeTicked ? NSControlStateValueOn : NSControlStateValueOff;
//}
//static void bentoAddAwake(const char *title) {
//	NSString *t = [NSString stringWithUTF8String:title];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenu *menu = [[NSApp mainMenu] itemAtIndex:0].submenu;
//		if (menu == nil || [menu itemWithTag:bentoAwakeTag] != nil) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSInteger at = [menu indexOfItemWithTag:bentoTurnOffSecureTag];
//		if (at < 0) {
//			at = [menu indexOfItemWithTag:bentoSettingsTag];
//		}
//		at = at < 0 ? 0 : at + 1;
//		NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:t action:@selector(awake:) keyEquivalent:@""];
//		item.target = bentoTarget;
//		item.tag = bentoAwakeTag;
//		[menu insertItem:[NSMenuItem separatorItem] atIndex:at];
//		[menu insertItem:item atIndex:at + 1];
//		bentoApplyAwake(menu);
//	});
//}
//static void bentoSetAwake(int ticked) {
//	dispatch_async(dispatch_get_main_queue(), ^{
//		bentoAwakeTicked = ticked;
//		bentoApplyAwake([[NSApp mainMenu] itemAtIndex:0].submenu);
//	});
//}
//static void bentoAddUndo(void) {
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenu *bar = [NSApp mainMenu];
//		if (bar == nil || [bar itemWithTag:bentoEditTag] != nil) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSMenu *edit = [[NSMenu alloc] initWithTitle:@"Edit"];
//		edit.autoenablesItems = NO;
//		NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:@"Undo" action:@selector(undoOverview:) keyEquivalent:@""];
//		it.target = bentoTarget;
//		it.enabled = NO;
//		[edit addItem:it];
//		NSMenuItem *top = [[NSMenuItem alloc] initWithTitle:@"Edit" action:nil keyEquivalent:@""];
//		top.tag = bentoEditTag;
//		top.submenu = edit;
//		top.hidden = YES;
//		[bar insertItem:top atIndex:MIN((NSInteger)1, bar.numberOfItems)];
//	});
//}
//static void bentoAddHelp(const char *title) {
//	NSString *name = [NSString stringWithUTF8String:title];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenu *bar = [NSApp mainMenu];
//		if (bar == nil || [bar itemWithTag:bentoHelpTag] != nil) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSMenu *help = [[NSMenu alloc] initWithTitle:@"Help"];
//		NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:name action:@selector(watchDemo:) keyEquivalent:@""];
//		it.target = bentoTarget;
//		[help addItem:it];
//		NSMenuItem *top = [[NSMenuItem alloc] initWithTitle:@"Help" action:nil keyEquivalent:@""];
//		top.tag = bentoHelpTag;
//		top.submenu = help;
//		[bar addItem:top];
//		NSApp.helpMenu = help;
//	});
//}
//static const NSInteger bentoSetUpTag = 0x68737570;
//static NSString *bentoSetUpWhy = @"";
//static void bentoAddSetUp(const char *title) {
//	NSString *name = [NSString stringWithUTF8String:title];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenuItem *top = [[NSApp mainMenu] itemWithTag:bentoHelpTag];
//		if (top == nil || [top.submenu itemWithTag:bentoSetUpTag] != nil) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:name action:@selector(setUp:) keyEquivalent:@""];
//		it.target = bentoTarget;
//		it.tag = bentoSetUpTag;
//		top.submenu.autoenablesItems = NO;
//		it.enabled = bentoSetUpWhy.length == 0;
//		it.toolTip = bentoSetUpWhy.length == 0 ? nil : bentoSetUpWhy;
//		[top.submenu insertItem:it atIndex:0];
//	});
//}
//static const NSInteger bentoKeysTag = 0x686b6579;
//static void bentoAddKeys(const char *title) {
//	NSString *name = [NSString stringWithUTF8String:title];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenuItem *top = [[NSApp mainMenu] itemWithTag:bentoHelpTag];
//		if (top == nil || [top.submenu itemWithTag:bentoKeysTag] != nil) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:name action:@selector(keys:) keyEquivalent:@""];
//		it.target = bentoTarget;
//		it.tag = bentoKeysTag;
//		[top.submenu addItem:it];
//	});
//}
//static const NSInteger bentoFeedbackTag = 0x6866626b;
//static void bentoAddFeedback(const char *title) {
//	NSString *name = [NSString stringWithUTF8String:title];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenuItem *top = [[NSApp mainMenu] itemWithTag:bentoHelpTag];
//		if (top == nil || [top.submenu itemWithTag:bentoFeedbackTag] != nil) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:name action:@selector(feedback:) keyEquivalent:@""];
//		it.target = bentoTarget;
//		it.tag = bentoFeedbackTag;
//		NSInteger keys = [top.submenu indexOfItemWithTag:bentoKeysTag];
//		if (keys >= 0) {
//			[top.submenu insertItem:it atIndex:keys + 1];
//		} else {
//			[top.submenu addItem:it];
//		}
//	});
//}
//static const NSInteger bentoWhatsNewTag = 0x68776e77;
//static void bentoAddWhatsNew(const char *title) {
//	NSString *name = [NSString stringWithUTF8String:title];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenuItem *top = [[NSApp mainMenu] itemWithTag:bentoHelpTag];
//		if (top == nil || [top.submenu itemWithTag:bentoWhatsNewTag] != nil) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:name action:@selector(whatsNew:) keyEquivalent:@""];
//		it.target = bentoTarget;
//		it.tag = bentoWhatsNewTag;
//		NSInteger keys = [top.submenu indexOfItemWithTag:bentoKeysTag];
//		if (keys >= 0) {
//			[top.submenu insertItem:it atIndex:keys];
//		} else {
//			[top.submenu addItem:it];
//		}
//	});
//}
//static const NSInteger bentoDocsTag = 0x68646f63;
//static void bentoAddDocs(const char *title) {
//	NSString *name = [NSString stringWithUTF8String:title];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenuItem *top = [[NSApp mainMenu] itemWithTag:bentoHelpTag];
//		if (top == nil || [top.submenu itemWithTag:bentoDocsTag] != nil) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:name action:@selector(docs:) keyEquivalent:@""];
//		it.target = bentoTarget;
//		it.tag = bentoDocsTag;
//		NSInteger news = [top.submenu indexOfItemWithTag:bentoWhatsNewTag];
//		if (news >= 0) {
//			[top.submenu insertItem:it atIndex:news];
//		} else {
//			[top.submenu addItem:it];
//		}
//	});
//}
//static void bentoSetFeedback(const char *title) {
//	NSString *name = [NSString stringWithUTF8String:title];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenuItem *top = [[NSApp mainMenu] itemWithTag:bentoHelpTag];
//		NSMenuItem *it = [top.submenu itemWithTag:bentoFeedbackTag];
//		if (it != nil) {
//			it.title = name;
//		}
//	});
//}
//static const NSInteger bentoStarTag = 0x68737472;
//static void bentoAddStar(const char *title) {
//	NSString *name = [NSString stringWithUTF8String:title];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenuItem *top = [[NSApp mainMenu] itemWithTag:bentoHelpTag];
//		if (top == nil || [top.submenu itemWithTag:bentoStarTag] != nil) {
//			return;
//		}
//		if (bentoTarget == nil) {
//			bentoTarget = [BentoMenuTarget new];
//		}
//		[top.submenu addItem:[NSMenuItem separatorItem]];
//		NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:name action:@selector(star:) keyEquivalent:@""];
//		it.target = bentoTarget;
//		it.tag = bentoStarTag;
//		[top.submenu addItem:it];
//	});
//}
//static void bentoSetSetUp(const char *why) {
//	NSString *w = [NSString stringWithUTF8String:why];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		bentoSetUpWhy = w;
//		NSMenuItem *top = [[NSApp mainMenu] itemWithTag:bentoHelpTag];
//		NSMenuItem *it = [top.submenu itemWithTag:bentoSetUpTag];
//		it.enabled = w.length == 0;
//		it.toolTip = w.length == 0 ? nil : w;
//	});
//}
//static void bentoSetUndo(const char *title, int shown, int enabled) {
//	NSString *name = [NSString stringWithUTF8String:title];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSMenuItem *top = [[NSApp mainMenu] itemWithTag:bentoEditTag];
//		if (top == nil || top.submenu.numberOfItems == 0) {
//			return;
//		}
//		top.hidden = shown == 0;
//		NSMenuItem *it = [top.submenu itemAtIndex:0];
//		it.title = name;
//		it.enabled = enabled != 0;
//	});
//}
import "C"

import "unsafe"

const Supported = true

func addRestart() {
	title := C.CString(RestartTitle)
	defer C.free(unsafe.Pointer(title))
	C.bentoAddRestart(title)
}

func addQuit() { C.bentoAddQuit() }

func addQuitAndEnd(title string) {
	t := C.CString(title)
	defer C.free(unsafe.Pointer(t))
	C.bentoAddQuitAndEnd(t)
}

func addRebuild(withBuild bool) {
	w := C.int(0)
	if withBuild {
		w = 1
	}
	C.bentoAddRebuild(w)
}

func addAppearance(titles []string) {
	cs := make([]*C.char, len(titles))
	for i, t := range titles {
		cs[i] = C.CString(t)
	}
	C.bentoAddAppearance((**C.char)(unsafe.Pointer(&cs[0])), C.int(len(cs)))
	for _, c := range cs {
		C.free(unsafe.Pointer(c))
	}
}

func tickAppearance(i int) { C.bentoTickAppearance(C.int(i)) }

func addUndo() { C.bentoAddUndo() }

func addSettings() {
	t := C.CString(SettingsTitle)
	defer C.free(unsafe.Pointer(t))
	C.bentoAddSettings(t)
}

func addNewSpace() {
	t := C.CString(NewSpaceTitle)
	defer C.free(unsafe.Pointer(t))
	C.bentoAddNewSpace(t)
}

func addHelp() {
	t := C.CString(WatchDemoTitle)
	defer C.free(unsafe.Pointer(t))
	C.bentoAddHelp(t)
}

func addSetUp() {
	t := C.CString(SetUpTitle)
	defer C.free(unsafe.Pointer(t))
	C.bentoAddSetUp(t)
}

func addKeyboardShortcuts() {
	t := C.CString(KeyboardShortcutsTitle)
	defer C.free(unsafe.Pointer(t))
	C.bentoAddKeys(t)
}

func addShareFeedback() {
	t := C.CString(ShareFeedbackTitle)
	defer C.free(unsafe.Pointer(t))
	C.bentoAddFeedback(t)
}

func addWhatsNew() {
	t := C.CString(WhatsNewTitle)
	defer C.free(unsafe.Pointer(t))
	C.bentoAddWhatsNew(t)
}

func addInstallCommand() {
	t := C.CString(InstallCommandTitle)
	defer C.free(unsafe.Pointer(t))
	C.bentoAddInstallCommand(t)
}

func showInstallCommand(shown bool) {
	n := C.int(0)
	if shown {
		n = 1
	}
	C.bentoShowInstallCommand(n)
}

func addDocs() {
	t := C.CString(DocsTitle)
	defer C.free(unsafe.Pointer(t))
	C.bentoAddDocs(t)
}

func setShareFeedback(title string) {
	t := C.CString(title)
	defer C.free(unsafe.Pointer(t))
	C.bentoSetFeedback(t)
}

func addStar() {
	t := C.CString(StarTitle)
	defer C.free(unsafe.Pointer(t))
	C.bentoAddStar(t)
}

func setSetUp(why string) {
	w := C.CString(why)
	defer C.free(unsafe.Pointer(w))
	C.bentoSetSetUp(w)
}

func setUndo(title string, shown, enabled bool) {
	t := C.CString(title)
	defer C.free(unsafe.Pointer(t))
	C.bentoSetUndo(t, cbool(shown), cbool(enabled))
}

func addSecure() {
	e := C.CString(SecureEntryTitle)
	defer C.free(unsafe.Pointer(e))
	o := C.CString(TurnOffSecureTitle)
	defer C.free(unsafe.Pointer(o))
	C.bentoAddSecure(e, o)
}

func setSecure(ticked, held bool, why string) {
	w := C.CString(why)
	defer C.free(unsafe.Pointer(w))
	C.bentoSetSecure(cbool(ticked), cbool(held), w)
}

func addAwake(title string) {
	t := C.CString(title)
	defer C.free(unsafe.Pointer(t))
	C.bentoAddAwake(t)
}

func setAwake(ticked bool) { C.bentoSetAwake(cbool(ticked)) }

func cbool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}
