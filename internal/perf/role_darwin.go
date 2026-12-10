//go:build darwin && cgo

package perf

//#include <mach/mach.h>
//#include <mach/task_policy.h>
//static int bento_role_in_front(void) {
//	task_category_policy_data_t p;
//	p.role = TASK_FOREGROUND_APPLICATION;
//	return task_policy_set(mach_task_self(), TASK_CATEGORY_POLICY, (task_policy_t)&p, TASK_CATEGORY_POLICY_COUNT);
//}
import "C"

import "fmt"

func RoleInFront() error {
	if kr := C.bento_role_in_front(); kr != 0 {
		return fmt.Errorf("task_policy_set: kern_return %d", int(kr))
	}
	return nil
}
