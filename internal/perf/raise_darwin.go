//go:build darwin && cgo

package perf

//#include <mach/mach.h>
//#include <mach/thread_info.h>
//#include <pthread.h>
//#include <pthread/qos.h>
//#include <stdint.h>
//#include <stdlib.h>
//#define BENTO_RAISED (1ULL << 63)
//#define BENTO_DEFAULT_PRIORITY 31
//static int bento_raise(uint64_t *seen, int nseen, int cap, int *added) {
//	thread_act_array_t threads;
//	mach_msg_type_number_t n;
//	*added = 0;
//	if (task_threads(mach_task_self(), &threads, &n) != KERN_SUCCESS) {
//		return -1;
//	}
//	mach_port_t self = mach_thread_self();
//	int raised = 0;
//	for (mach_msg_type_number_t i = 0; i < n; i++) {
//		thread_identifier_info_data_t id;
//		mach_msg_type_number_t count = THREAD_IDENTIFIER_INFO_COUNT;
//		if (threads[i] != self && nseen + *added < cap &&
//			thread_info(threads[i], THREAD_IDENTIFIER_INFO, (thread_info_t)&id, &count) == KERN_SUCCESS) {
//			int known = 0;
//			for (int k = 0; k < nseen + *added; k++) {
//				if ((seen[k] & ~BENTO_RAISED) == id.thread_id) {
//					known = 1;
//					break;
//				}
//			}
//			struct thread_extended_info info;
//			count = THREAD_EXTENDED_INFO_COUNT;
//			if (!known && thread_info(threads[i], THREAD_EXTENDED_INFO, (thread_info_t)&info, &count) == KERN_SUCCESS) {
//				if (info.pth_name[0] != 0) {
//					seen[nseen + (*added)++] = id.thread_id;
//				} else if (info.pth_priority == BENTO_DEFAULT_PRIORITY) {
//					pthread_t p = pthread_from_mach_thread_np(threads[i]);
//					if (p != NULL && pthread_override_qos_class_start_np(p, QOS_CLASS_USER_INITIATED, 0) != NULL) {
//						raised++;
//						seen[nseen + (*added)++] = id.thread_id | BENTO_RAISED;
//					}
//				}
//			}
//		}
//		mach_port_deallocate(mach_task_self(), threads[i]);
//	}
//	mach_port_deallocate(mach_task_self(), self);
//	vm_deallocate(mach_task_self(), (vm_address_t)threads, n * sizeof(thread_t));
//	return raised;
//}
//static uint64_t bento_thread_id(void) {
//	uint64_t id = 0;
//	pthread_threadid_np(NULL, &id);
//	return id;
//}
//static void bento_name_thread(const char *name) { pthread_setname_np(name); }
//static int bento_raise_self(void) {
//	if (qos_class_self() != QOS_CLASS_DEFAULT) {
//		return 0;
//	}
//	return pthread_set_qos_class_self_np(QOS_CLASS_USER_INITIATED, 0) == 0;
//}
import "C"

import (
	"context"
	"runtime"
	"runtime/pprof"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

const maxRaised = 8192

const (
	raiseEvery  = 250 * time.Millisecond
	raiseAnyway = 30 * time.Second
)

type Raiser struct {
	mu     sync.Mutex
	seen   []C.uint64_t
	n      int
	raised atomic.Int64
}

func (r *Raiser) Raise() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seen == nil {
		r.seen = make([]C.uint64_t, maxRaised)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var added C.int
	n := int(C.bento_raise(&r.seen[0], C.int(r.n), C.int(len(r.seen)), &added))
	r.n += int(added)
	if n < 0 {
		n = 0
	}
	n += int(C.bento_raise_self())
	r.raised.Add(int64(n))
	return n
}

func (r *Raiser) Raised() int { return int(r.raised.Load()) }

func (r *Raiser) raisedThread(id uint64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, seen := range r.seen[:r.n] {
		if uint64(seen) == id|1<<63 {
			return true
		}
	}
	return false
}

func threadID() uint64 { return uint64(C.bento_thread_id()) }

func nameThread(name string) {
	cs := C.CString(name)
	defer C.free(unsafe.Pointer(cs))
	C.bento_name_thread(cs)
}

func (r *Raiser) Keep(ctx context.Context, every time.Duration) {
	if every <= 0 {
		every = raiseEvery
	}
	created := pprof.Lookup("threadcreate")
	last, lastPass := -1, time.Time{}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if n := created.Count(); n != last || time.Since(lastPass) >= raiseAnyway {
			last, lastPass = n, time.Now()
			r.Raise()
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
