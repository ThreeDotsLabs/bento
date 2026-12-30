//go:build darwin

package notify

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework Foundation -framework UserNotifications
//#include <stdlib.h>
//#import <Foundation/Foundation.h>
//#import <UserNotifications/UserNotifications.h>
//extern void bentoNotificationClicked(char *ident);
//extern void bentoNotificationsAuthorized(int state, char *why);
//extern void bentoNotificationPosted(char *ident, char *err);
//@interface BentoNotificationDelegate : NSObject <UNUserNotificationCenterDelegate>
//@end
//@implementation BentoNotificationDelegate
//- (void)userNotificationCenter:(UNUserNotificationCenter *)center
//    didReceiveNotificationResponse:(UNNotificationResponse *)response
//             withCompletionHandler:(void (^)(void))done {
//	NSString *ident = response.notification.request.identifier;
//	if ([response.actionIdentifier isEqualToString:UNNotificationDefaultActionIdentifier]) {
//		bentoNotificationClicked((char *)ident.UTF8String);
//	} else if (![response.actionIdentifier isEqualToString:UNNotificationDismissActionIdentifier]) {
//		NSString *click = [NSString stringWithFormat:@"%@#%@", ident, response.actionIdentifier];
//		bentoNotificationClicked((char *)click.UTF8String);
//	}
//	done();
//}
//- (void)userNotificationCenter:(UNUserNotificationCenter *)center
//       willPresentNotification:(UNNotification *)notification
//         withCompletionHandler:(void (^)(UNNotificationPresentationOptions))done {
//	done(UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionList);
//}
//@end
//static BentoNotificationDelegate *bentoDelegate;
//enum { bentoAuthFailed = -1, bentoAuthDenied = 0, bentoAuthGranted = 1, bentoAuthNotAsked = 2 };
//static void bentoNotificationsRefresh(void);
//static int bentoNotificationsStart(void) {
//	if (NSBundle.mainBundle.bundleIdentifier == nil) {
//		return 0;
//	}
//	UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
//	bentoDelegate = [BentoNotificationDelegate new];
//	center.delegate = bentoDelegate;
//	bentoNotificationsRefresh();
//	return 1;
//}
//static void bentoNotificationsAsk(void) {
//	[[UNUserNotificationCenter currentNotificationCenter] requestAuthorizationWithOptions:UNAuthorizationOptionAlert
//	                                                                    completionHandler:^(BOOL granted, NSError *err) {
//		if (err != nil) {
//			bentoNotificationsAuthorized(bentoAuthFailed, (char *)err.localizedDescription.UTF8String);
//			bentoNotificationsRefresh();
//			return;
//		}
//		bentoNotificationsAuthorized(granted ? bentoAuthGranted : bentoAuthDenied, NULL);
//	}];
//}
//static void bentoNotificationsRefresh(void) {
//	[[UNUserNotificationCenter currentNotificationCenter] getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *settings) {
//		switch (settings.authorizationStatus) {
//		case UNAuthorizationStatusNotDetermined:
//			bentoNotificationsAuthorized(bentoAuthNotAsked, NULL);
//			break;
//		case UNAuthorizationStatusDenied:
//			bentoNotificationsAuthorized(bentoAuthDenied, NULL);
//			break;
//		default:
//			bentoNotificationsAuthorized(bentoAuthGranted, NULL);
//		}
//	}];
//}
//static NSMutableDictionary<NSString *, UNNotificationCategory *> *bentoCategories;
//static NSString *bentoCategory(NSString *actionID, NSString *actionTitle) {
//	NSString *cid = [NSString stringWithFormat:@"bento.%@.%@", actionID, actionTitle];
//	@synchronized ([UNUserNotificationCenter class]) {
//		if (bentoCategories == nil) {
//			bentoCategories = [NSMutableDictionary new];
//		}
//		if (bentoCategories[cid] == nil) {
//			UNNotificationAction *action = [UNNotificationAction actionWithIdentifier:actionID
//			                                                                    title:actionTitle
//			                                                                  options:UNNotificationActionOptionForeground];
//			bentoCategories[cid] = [UNNotificationCategory categoryWithIdentifier:cid
//			                                                              actions:@[action]
//			                                                    intentIdentifiers:@[]
//			                                                              options:UNNotificationCategoryOptionNone];
//			[[UNUserNotificationCenter currentNotificationCenter] setNotificationCategories:[NSSet setWithArray:bentoCategories.allValues]];
//		}
//	}
//	return cid;
//}
//static void bentoNotificationsPost(const char *ident, const char *title, const char *subtitle, const char *body, const char *actionID, const char *actionTitle) {
//	UNMutableNotificationContent *content = [UNMutableNotificationContent new];
//	content.title = [NSString stringWithUTF8String:title];
//	content.subtitle = [NSString stringWithUTF8String:subtitle];
//	content.body = [NSString stringWithUTF8String:body];
//	if (actionID[0] != 0) {
//		content.categoryIdentifier = bentoCategory([NSString stringWithUTF8String:actionID], [NSString stringWithUTF8String:actionTitle]);
//	}
//	NSString *identifier = [NSString stringWithUTF8String:ident];
//	UNNotificationRequest *req = [UNNotificationRequest requestWithIdentifier:identifier
//	                                                                  content:content
//	                                                                  trigger:nil];
//	[[UNUserNotificationCenter currentNotificationCenter] addNotificationRequest:req withCompletionHandler:^(NSError *err) {
//		bentoNotificationPosted((char *)identifier.UTF8String, err == nil ? NULL : (char *)err.localizedDescription.UTF8String);
//	}];
//}
//static void bentoNotificationsWithdraw(const char *ident) {
//	NSArray<NSString *> *ids = @[[NSString stringWithUTF8String:ident]];
//	UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
//	[center removePendingNotificationRequestsWithIdentifiers:ids];
//	[center removeDeliveredNotificationsWithIdentifiers:ids];
//}
import "C"

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const (
	authPending int32 = iota
	authNotAsked
	authGranted
	authDenied
	authFailed
)

const permissionFresh = 2 * time.Second

const postWait = 2 * time.Second

var native struct {
	once    sync.Once
	started bool
	auth    atomic.Int32
	why     atomic.Pointer[string]
	waiting sync.Map
	asked   atomic.Int64
	onClick atomic.Pointer[func(id string)]
	log     atomic.Pointer[Log]
}

type NativeToaster struct{ fallback Toaster }

func NewNativeToaster(_ files.FS, fallback Toaster, onClick func(id string), log *Log) (*NativeToaster, bool) {
	native.onClick.Store(&onClick)
	native.log.Store(log)
	native.once.Do(func() { native.started = C.bentoNotificationsStart() == 1 })
	if !native.started {
		return nil, false
	}
	return &NativeToaster{fallback: fallback}, true
}

func (n *NativeToaster) Toast(t Toast) error {
	auth := native.auth.Load()
	if auth != authGranted {
		refresh()
	}
	e := Entry{At: time.Now(), Event: "toast", Key: t.ID, Title: t.Title, Result: "native"}
	why := refusedWhy()
	if err := WayFor(true, permissionOf(auth)).Err(why); err != nil {
		switch {
		case errors.Is(err, ErrDenied):
			e.Result = "denied"
		case errors.Is(err, ErrNotAsked):
			e.Result = "not asked"
		default:
			e.Result, e.Error = "refused", why
		}
		native.log.Load().Record(e)
		return err
	}
	if auth == authPending {
		e.Result = "native, authorization pending"
	}
	native.log.Load().Record(e)
	cs := []*C.char{C.CString(t.ID), C.CString(t.Title), C.CString(t.Subtitle), C.CString(t.Body), C.CString(t.Action.ID), C.CString(t.Action.Title)}
	defer func() {
		for _, c := range cs {
			C.free(unsafe.Pointer(c))
		}
	}()
	C.bentoNotificationsPost(cs[0], cs[1], cs[2], cs[3], cs[4], cs[5])
	return nil
}

func (n *NativeToaster) ToastNow(t Toast) error {
	answer := make(chan string, 1)
	native.waiting.Store(t.ID, answer)
	defer native.waiting.Delete(t.ID)
	if err := n.Toast(t); err != nil {
		return err
	}
	select {
	case why := <-answer:
		if why != "" {
			return &RefusedError{Why: why}
		}
		return nil
	case <-time.After(postWait):
		return errors.New("macOS's notification center didn't answer in time")
	}
}

func (n *NativeToaster) Replaces() bool { return true }

func (n *NativeToaster) Withdraw(id string) {
	c := C.CString(id)
	defer C.free(unsafe.Pointer(c))
	C.bentoNotificationsWithdraw(c)
	native.log.Load().Record(Entry{At: time.Now(), Event: "toast", Key: id, Result: "withdrawn"})
}

func refresh() {
	if !native.started {
		return
	}
	now := time.Now().UnixNano()
	if last := native.asked.Load(); now-last > int64(permissionFresh) && native.asked.CompareAndSwap(last, now) {
		C.bentoNotificationsRefresh()
	}
}

func (n *NativeToaster) Permission() Permission {
	if n == nil || !native.started {
		return PermissionNone
	}
	refresh()
	return permissionOf(native.auth.Load())
}

func (n *NativeToaster) PermissionWhy() string { return refusedWhy() }

func refusedWhy() string {
	if why := native.why.Load(); why != nil {
		return *why
	}
	return ""
}

func permissionOf(auth int32) Permission {
	switch auth {
	case authGranted:
		return PermissionGranted
	case authDenied:
		return PermissionDenied
	case authFailed:
		return PermissionRefused
	case authNotAsked:
		return PermissionNotAsked
	}
	return PermissionPending
}

func (n *NativeToaster) Ask() {
	if native.started {
		C.bentoNotificationsAsk()
	}
}

func clicked(id string) {
	native.log.Load().Record(Entry{At: time.Now(), Event: "click", Key: id})
	if f := native.onClick.Load(); f != nil && *f != nil {
		crash.Go("opening a clicked notification", func() { (*f)(id) })
	}
}

func posted(id, err string) {
	e := Entry{At: time.Now(), Event: "posted", Key: id, Result: "accepted"}
	if err != "" {
		e.Result, e.Error = "refused", err
	}
	native.log.Load().Record(e)
	if answer, ok := native.waiting.LoadAndDelete(id); ok {
		answer.(chan string) <- err
	}
}

func authorized(state int, why string) {
	e := Entry{At: time.Now(), Event: "auth"}
	to := authFailed
	switch state {
	case 1:
		to, e.Result = authGranted, "granted"
	case 0:
		to, e.Result = authDenied, "denied"
	case 2:
		if native.auth.Load() == authFailed {
			return
		}
		to, e.Result = authNotAsked, "not asked"
	default:
		e.Result, e.Error = "failed", why
		native.why.Store(&why)
	}
	if native.auth.Swap(to) != to {
		native.log.Load().Record(e)
	}
	if to != authFailed {
		native.why.Store(nil)
	}
}
