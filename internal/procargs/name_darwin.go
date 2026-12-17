//go:build darwin && cgo

package procargs

//#include <libproc.h>
//#include <string.h>
//#include <sys/proc_info.h>
//static int pid_name(int pid, char *out, int size) {
//	struct proc_bsdshortinfo info;
//	int n = proc_pidinfo(pid, PROC_PIDT_SHORTBSDINFO, 1, &info, sizeof(info));
//	if (n != sizeof(info)) {
//		return -1;
//	}
//	strlcpy(out, info.pbsi_comm, size);
//	return 0;
//}
import "C"

import "fmt"

func Name(pid int) (string, error) {
	var buf [C.MAXCOMLEN + 1]C.char
	if C.pid_name(C.int(pid), &buf[0], C.int(len(buf))) != 0 {
		return "", fmt.Errorf("reading the name of pid %d: proc_pidinfo failed", pid)
	}
	return C.GoString(&buf[0]), nil
}
