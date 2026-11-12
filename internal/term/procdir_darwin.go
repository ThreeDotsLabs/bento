//go:build darwin && cgo

package term

//#include <libproc.h>
//#include <string.h>
//#include <sys/proc_info.h>
//static int pid_cwd(int pid, char *out, int size) {
//	struct proc_vnodepathinfo info;
//	int n = proc_pidinfo(pid, PROC_PIDVNODEPATHINFO, 0, &info, sizeof(info));
//	if (n != sizeof(info)) {
//		return -1;
//	}
//	strlcpy(out, info.pvi_cdir.vip_path, size);
//	return 0;
//}
import "C"

import (
	"fmt"
	"unsafe"
)

func processDir(pid int) (string, error) {
	buf := make([]byte, C.PATH_MAX)
	p := (*C.char)(unsafe.Pointer(&buf[0]))
	if C.pid_cwd(C.int(pid), p, C.int(len(buf))) != 0 {
		return "", fmt.Errorf("reading working directory of pid %d: proc_pidinfo failed", pid)
	}
	return C.GoString(p), nil
}
