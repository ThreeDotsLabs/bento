//go:build darwin

package soundout

//#cgo LDFLAGS: -framework CoreAudio -framework CoreFoundation
//#include <CoreAudio/CoreAudio.h>
//#include <CoreFoundation/CoreFoundation.h>
//static int bentoOutput(char *name, int size, int *muted) {
//	AudioObjectPropertyAddress a = {kAudioHardwarePropertyDefaultOutputDevice, kAudioObjectPropertyScopeGlobal, kAudioObjectPropertyElementMain};
//	AudioDeviceID dev = kAudioObjectUnknown;
//	UInt32 n = sizeof(dev);
//	if (AudioObjectGetPropertyData(kAudioObjectSystemObject, &a, 0, NULL, &n, &dev) != noErr || dev == kAudioObjectUnknown) {
//		return 0;
//	}
//	name[0] = 0;
//	CFStringRef s = NULL;
//	a.mSelector = kAudioObjectPropertyName;
//	n = sizeof(s);
//	if (AudioObjectGetPropertyData(dev, &a, 0, NULL, &n, &s) == noErr && s != NULL) {
//		CFStringGetCString(s, name, size, kCFStringEncodingUTF8);
//		CFRelease(s);
//	}
//	*muted = 0;
//	UInt32 m = 0;
//	a.mSelector = kAudioDevicePropertyMute;
//	a.mScope = kAudioDevicePropertyScopeOutput;
//	n = sizeof(m);
//	if (AudioObjectHasProperty(dev, &a) && AudioObjectGetPropertyData(dev, &a, 0, NULL, &n, &m) == noErr && m) {
//		*muted = 1;
//	}
//	Float32 v = 1;
//	a.mSelector = kAudioDevicePropertyVolumeScalar;
//	n = sizeof(v);
//	if (AudioObjectHasProperty(dev, &a) && AudioObjectGetPropertyData(dev, &a, 0, NULL, &n, &v) == noErr && v <= 0.001) {
//		*muted = 1;
//	} else {
//		a.mElement = 1;
//		if (AudioObjectHasProperty(dev, &a) && AudioObjectGetPropertyData(dev, &a, 0, NULL, &n, &v) == noErr && v <= 0.001) {
//			*muted = 1;
//		}
//	}
//	return 1;
//}
import "C"

import "unsafe"

func read() Output {
	buf := make([]byte, 256)
	var muted C.int
	if C.bentoOutput((*C.char)(unsafe.Pointer(&buf[0])), C.int(len(buf)), &muted) == 0 {
		return Output{Known: true, None: true}
	}
	return Output{Known: true, Name: C.GoString((*C.char)(unsafe.Pointer(&buf[0]))), Muted: muted != 0}
}
