//go:build darwin && cgo

package computerawake

//#cgo LDFLAGS: -framework IOKit -framework CoreFoundation -framework CoreGraphics
//#include <stdlib.h>
//#include <CoreFoundation/CoreFoundation.h>
//#include <CoreGraphics/CoreGraphics.h>
//#include <IOKit/IOKitLib.h>
//#include <IOKit/ps/IOPowerSources.h>
//#include <IOKit/ps/IOPSKeys.h>
//#include <IOKit/pwr_mgt/IOPMLib.h>
//#ifndef kPMSetClamshellSleepState
//#define kPMSetClamshellSleepState 12
//#endif
//static int32_t bento_awake_take(int display, const char *name, double timeout, uint32_t *id) {
//	CFStringRef n = CFStringCreateWithCString(NULL, name, kCFStringEncodingUTF8);
//	if (n == NULL) {
//		return kIOReturnNoMemory;
//	}
//	IOPMAssertionID out = 0;
//	IOReturn r = IOPMAssertionCreateWithDescription(
//		display ? kIOPMAssertionTypePreventUserIdleDisplaySleep : kIOPMAssertionTypePreventUserIdleSystemSleep,
//		n, NULL, NULL, NULL, timeout, kIOPMAssertionTimeoutActionTurnOff, &out);
//	CFRelease(n);
//	*id = out;
//	return r;
//}
//static int32_t bento_awake_rearm(uint32_t id, const char *name, double timeout) {
//	CFStringRef n = CFStringCreateWithCString(NULL, name, kCFStringEncodingUTF8);
//	CFNumberRef t = CFNumberCreate(NULL, kCFNumberDoubleType, &timeout);
//	IOReturn r = kIOReturnNoMemory;
//	if (n != NULL && t != NULL) {
//		r = IOPMAssertionSetProperty(id, kIOPMAssertionTimeoutKey, t);
//		if (r == kIOReturnSuccess) {
//			r = IOPMAssertionSetProperty(id, kIOPMAssertionNameKey, n);
//		}
//	}
//	if (n != NULL) CFRelease(n);
//	if (t != NULL) CFRelease(t);
//	return r;
//}
//static int32_t bento_awake_drop(uint32_t id) { return IOPMAssertionRelease(id); }
//static int32_t bento_awake_lid_set(int awake) {
//	io_connect_t c = IOPMFindPowerManagement(MACH_PORT_NULL);
//	if (c == IO_OBJECT_NULL) {
//		return kIOReturnNotFound;
//	}
//	uint64_t in = awake ? 1 : 0;
//	IOReturn r = IOConnectCallScalarMethod(c, kPMSetClamshellSleepState, &in, 1, NULL, NULL);
//	IOServiceClose(c);
//	return r;
//}
//static int bento_awake_root_bool(CFStringRef key) {
//	io_service_t root = IOServiceGetMatchingService(MACH_PORT_NULL, IOServiceMatching("IOPMrootDomain"));
//	if (root == IO_OBJECT_NULL) {
//		return -1;
//	}
//	CFTypeRef v = IORegistryEntryCreateCFProperty(root, key, NULL, 0);
//	IOObjectRelease(root);
//	if (v == NULL) {
//		return -1;
//	}
//	int out = CFGetTypeID(v) == CFBooleanGetTypeID() ? CFBooleanGetValue((CFBooleanRef)v) : -1;
//	CFRelease(v);
//	return out;
//}
//static int bento_awake_lid(void) { return bento_awake_root_bool(CFSTR("AppleClamshellState")); }
//static int bento_awake_lid_sleeps(void) { return bento_awake_root_bool(CFSTR("AppleClamshellCausesSleep")); }
//static int bento_awake_full(void) {
//	io_service_t root = IOServiceGetMatchingService(MACH_PORT_NULL, IOServiceMatching("IOPMrootDomain"));
//	if (root == IO_OBJECT_NULL) {
//		return -1;
//	}
//	CFTypeRef v = IORegistryEntryCreateCFProperty(root, CFSTR("System Capabilities"), NULL, 0);
//	IOObjectRelease(root);
//	int64_t caps = 0;
//	int out = -1;
//	if (v != NULL && CFGetTypeID(v) == CFNumberGetTypeID() && CFNumberGetValue((CFNumberRef)v, kCFNumberSInt64Type, &caps)) {
//		out = (caps & 0x02) != 0;
//	}
//	if (v != NULL) CFRelease(v);
//	return out;
//}
//static int bento_awake_external(void) {
//	CGDirectDisplayID ids[32];
//	uint32_t n = 0;
//	if (CGGetOnlineDisplayList(32, ids, &n) != kCGErrorSuccess) {
//		return -1;
//	}
//	int out = 0;
//	for (uint32_t i = 0; i < n; i++) {
//		if (!CGDisplayIsBuiltin(ids[i])) {
//			out++;
//		}
//	}
//	return out;
//}
//static void bento_awake_reason(char *buf, int len) {
//	buf[0] = 0;
//	io_service_t root = IOServiceGetMatchingService(MACH_PORT_NULL, IOServiceMatching("IOPMrootDomain"));
//	if (root == IO_OBJECT_NULL) {
//		return;
//	}
//	CFTypeRef v = IORegistryEntryCreateCFProperty(root, CFSTR("Last Sleep Reason"), NULL, 0);
//	IOObjectRelease(root);
//	if (v == NULL) {
//		return;
//	}
//	if (CFGetTypeID(v) == CFStringGetTypeID()) {
//		CFStringGetCString((CFStringRef)v, buf, len, kCFStringEncodingUTF8);
//	}
//	CFRelease(v);
//}
//static int64_t bento_awake_idle(void) {
//	io_service_t hid = IOServiceGetMatchingService(MACH_PORT_NULL, IOServiceMatching("IOHIDSystem"));
//	if (hid == IO_OBJECT_NULL) {
//		return -1;
//	}
//	CFTypeRef v = IORegistryEntryCreateCFProperty(hid, CFSTR("HIDIdleTime"), NULL, 0);
//	IOObjectRelease(hid);
//	int64_t out = -1;
//	if (v != NULL && CFGetTypeID(v) == CFNumberGetTypeID()) {
//		CFNumberGetValue((CFNumberRef)v, kCFNumberSInt64Type, &out);
//	}
//	if (v != NULL) CFRelease(v);
//	return out;
//}
//static void bento_awake_power(int *battery, int *on_battery, int *percent) {
//	*battery = 0, *on_battery = 0, *percent = -1;
//	CFTypeRef info = IOPSCopyPowerSourcesInfo();
//	if (info == NULL) {
//		return;
//	}
//	CFStringRef from = IOPSGetProvidingPowerSourceType(info);
//	*on_battery = from != NULL && !CFEqual(from, CFSTR(kIOPMACPowerKey));
//	CFArrayRef list = IOPSCopyPowerSourcesList(info);
//	if (list != NULL && CFArrayGetCount(list) > 0) {
//		*battery = 1;
//		CFDictionaryRef d = IOPSGetPowerSourceDescription(info, CFArrayGetValueAtIndex(list, 0));
//		CFNumberRef now = d == NULL ? NULL : CFDictionaryGetValue(d, CFSTR(kIOPSCurrentCapacityKey));
//		CFNumberRef full = d == NULL ? NULL : CFDictionaryGetValue(d, CFSTR(kIOPSMaxCapacityKey));
//		int n = 0, f = 0;
//		if (now != NULL && full != NULL && CFNumberGetValue(now, kCFNumberIntType, &n) && CFNumberGetValue(full, kCFNumberIntType, &f) && f > 0) {
//			*percent = n * 100 / f;
//		}
//	}
//	if (list != NULL) CFRelease(list);
//	CFRelease(info);
//}
import "C"

import (
	"time"
	"unsafe"
)

type iokit struct{}

func (iokit) take(k kind, name string, timeout time.Duration) (uint32, int32) {
	n := C.CString(name)
	defer C.free(unsafe.Pointer(n))
	var id C.uint32_t
	code := C.bento_awake_take(C.int(k), n, C.double(timeout.Seconds()), &id)
	return uint32(id), int32(code)
}

func (iokit) rearm(id uint32, name string, timeout time.Duration) int32 {
	n := C.CString(name)
	defer C.free(unsafe.Pointer(n))
	return int32(C.bento_awake_rearm(C.uint32_t(id), n, C.double(timeout.Seconds())))
}

func (iokit) drop(id uint32) int32 { return int32(C.bento_awake_drop(C.uint32_t(id))) }

func (iokit) setLid(awake bool) int32 {
	on := C.int(0)
	if awake {
		on = 1
	}
	return int32(C.bento_awake_lid_set(on))
}

func (iokit) lid() (closed, present bool) {
	v := C.bento_awake_lid()
	return v == 1, v >= 0
}

func (iokit) lidSleeps() (sleeps, known bool) {
	v := C.bento_awake_lid_sleeps()
	return v == 1, v >= 0
}

func (iokit) external() (online, known bool) {
	n := C.bento_awake_external()
	return n > 0, n >= 0
}

func (iokit) fullWake() (full, known bool) {
	v := C.bento_awake_full()
	return v == 1, v >= 0
}

func (iokit) power() (battery, onBattery bool, percent int) {
	var b, on, p C.int
	C.bento_awake_power(&b, &on, &p)
	return b != 0, on != 0, int(p)
}

func (iokit) sleepReason() string {
	var buf [64]C.char
	C.bento_awake_reason(&buf[0], C.int(len(buf)))
	return C.GoString(&buf[0])
}

func (iokit) idle() int64 { return int64(C.bento_awake_idle()) }
