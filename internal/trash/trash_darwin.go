//go:build darwin

package trash

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework Foundation
//#import <Foundation/Foundation.h>
//#include <stdlib.h>
//#include <string.h>
//static char *bentoTrash(const char *path, char **errOut) {
//	@autoreleasepool {
//		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
//		NSURL *out = nil;
//		NSError *err = nil;
//		if (![[NSFileManager defaultManager] trashItemAtURL:url resultingItemURL:&out error:&err] || out == nil) {
//			NSString *msg = err != nil ? err.localizedDescription : @"the Trash took nothing";
//			*errOut = strdup(msg.UTF8String);
//			return NULL;
//		}
//		return strdup(out.path.UTF8String);
//	}
//}
//static char *bentoStage(const char *path, char **errOut) {
//	@autoreleasepool {
//		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path] isDirectory:YES];
//		NSError *err = nil;
//		NSURL *out = [[NSFileManager defaultManager] URLForDirectory:NSItemReplacementDirectory inDomain:NSUserDomainMask appropriateForURL:url create:YES error:&err];
//		if (out == nil) {
//			NSString *msg = err != nil ? err.localizedDescription : @"no folder to pass through";
//			*errOut = strdup(msg.UTF8String);
//			return NULL;
//		}
//		return strdup(out.path.UTF8String);
//	}
//}
import "C"

import (
	"errors"
	"os"
	"path/filepath"
	"unsafe"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type System = Mac

type Mac struct{}

func (Mac) Trash(path string) (string, error) {
	cs := C.CString(path)
	defer C.free(unsafe.Pointer(cs))
	var cerr *C.char
	out := C.bentoTrash(cs, &cerr)
	if out == nil {
		defer C.free(unsafe.Pointer(cerr))
		return "", errors.New(C.GoString(cerr))
	}
	defer C.free(unsafe.Pointer(out))
	return C.GoString(out), nil
}

func (m Mac) TrashIn(r files.Root, dir, name string) (string, error) {
	if _, err := r.Lstat(name); err != nil {
		return "", err
	}
	stage, err := stageFor(dir)
	if err != nil {
		return "", err
	}
	defer os.Remove(stage)
	at := filepath.Join(stage, filepath.Base(name))
	if err := files.MoveOut(r, name, at); err != nil {
		return "", err
	}
	to, err := m.Trash(at)
	if err != nil {
		return "", errors.Join(err, files.MoveIn(at, r, name))
	}
	return to, nil
}

func stageFor(dir string) (string, error) {
	cs := C.CString(dir)
	defer C.free(unsafe.Pointer(cs))
	var cerr *C.char
	out := C.bentoStage(cs, &cerr)
	if out == nil {
		defer C.free(unsafe.Pointer(cerr))
		return "", errors.New(C.GoString(cerr))
	}
	defer C.free(unsafe.Pointer(out))
	return C.GoString(out), nil
}
