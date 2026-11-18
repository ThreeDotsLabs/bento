//go:build darwin

package appmenu

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#import <AppKit/AppKit.h>
//#include <stdlib.h>
//extern void bentoMenuRestart(void);
//extern void bentoMenuQuit(void);
//extern void bentoMenuRebuild(int);
//extern void bentoMenuAppearance(int);
//extern void bentoMenuUndo(void);
//extern void bentoMenuSettings(void);
//extern void bentoMenuNewSpace(void);
//extern void bentoMenuWatchDemo(void);
//extern void bentoMenuSetUp(void);
//static const NSInteger bentoQuitTag = 0x68717574;
//static const NSInteger bentoRestartTag = 0x68727374;
//static const NSInteger bentoRebuildTag = 0x68626c64;
//static const NSInteger bentoAppearanceTag = 0x68617070;
//static const NSInteger bentoEditTag = 0x68656474;
//static const NSInteger bentoSettingsTag = 0x68737467;
//static const NSInteger bentoNewSpaceTag = 0x686e7370;
//static const NSInteger bentoHelpTag = 0x68686c70;
//@interface BentoMenuTarget : NSObject
//- (void)restart:(id)sender;
//- (void)quit:(id)sender;
//- (void)rebuild:(id)sender;
//- (void)appearance:(id)sender;
//- (void)undoOverview:(id)sender;
//- (void)settings:(id)sender;
//- (void)newSpace:(id)sender;
//- (void)watchDemo:(id)sender;
//- (void)setUp:(id)sender;
//@end
//@implementation BentoMenuTarget
//- (void)restart:(id)sender {
//	bentoMenuRestart();
//}
//- (void)quit:(id)sender {
//	bentoMenuQuit();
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
//	bentoMenuSettings();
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

func cbool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}
