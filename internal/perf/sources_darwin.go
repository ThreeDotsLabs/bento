//go:build darwin && cgo

package perf

//#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
//#include <errno.h>
//#include <libproc.h>
//#include <stdlib.h>
//#include <string.h>
//#include <sys/proc_info.h>
//#include <sys/resource.h>
//#include <sys/sysctl.h>
//#include <mach/mach.h>
//#include <mach/mach_time.h>
//#include <IOKit/IOKitLib.h>
//#include <CoreFoundation/CoreFoundation.h>
//static int bento_rusage(int pid, uint64_t *cpu_ns, uint64_t *footprint) {
//	static mach_timebase_info_data_t tb;
//	if (tb.denom == 0 && mach_timebase_info(&tb) != KERN_SUCCESS) {
//		return -1;
//	}
//	struct rusage_info_v4 ri;
//	if (proc_pid_rusage(pid, RUSAGE_INFO_V4, (rusage_info_t *)&ri) != 0) {
//		return -1;
//	}
//	__uint128_t ticks = (__uint128_t)ri.ri_user_time + ri.ri_system_time;
//	*cpu_ns = (uint64_t)(ticks * tb.numer / tb.denom);
//	*footprint = ri.ri_phys_footprint;
//	return 0;
//}
//static int bento_threads(int pid, int max, uint64_t *ids, uint64_t *cpu_ns, char *names) {
//	uint64_t *tids = calloc(max, sizeof(uint64_t));
//	if (tids == NULL) {
//		return -1;
//	}
//	int size = proc_pidinfo(pid, PROC_PIDLISTTHREADS, 0, tids, max * sizeof(uint64_t));
//	if (size <= 0) {
//		free(tids);
//		return -1;
//	}
//	int n = size / sizeof(uint64_t);
//	int out = 0;
//	for (int i = 0; i < n && out < max; i++) {
//		struct proc_threadinfo ti;
//		if (proc_pidinfo(pid, PROC_PIDTHREADINFO, tids[i], &ti, sizeof(ti)) <= 0) {
//			continue;
//		}
//		ids[out] = tids[i];
//		cpu_ns[out] = ti.pth_user_time + ti.pth_system_time;
//		memcpy(names + (size_t)out * 64, ti.pth_name, sizeof(ti.pth_name) < 64 ? sizeof(ti.pth_name) : 64);
//		names[(size_t)out * 64 + 63] = '\0';
//		out++;
//	}
//	free(tids);
//	return out;
//}
//static int bento_memory(uint32_t *faults, uint32_t *pageins, uint32_t *decompressed) {
//	task_events_info_data_t ev;
//	mach_msg_type_number_t n = TASK_EVENTS_INFO_COUNT;
//	if (task_info(mach_task_self(), TASK_EVENTS_INFO, (task_info_t)&ev, &n) != KERN_SUCCESS) {
//		return -1;
//	}
//	task_vm_info_data_t vm;
//	n = TASK_VM_INFO_COUNT;
//	if (task_info(mach_task_self(), TASK_VM_INFO, (task_info_t)&vm, &n) != KERN_SUCCESS) {
//		return -1;
//	}
//	*faults = (uint32_t)ev.faults;
//	*pageins = (uint32_t)ev.pageins;
//	*decompressed = (uint32_t)vm.decompressions;
//	return 0;
//}
//static int bento_name(int pid, char *buf, int len) {
//	int n = proc_name(pid, buf, len);
//	return n <= 0 ? -1 : n;
//}
//static int bento_machine_cpu(uint64_t *busy_ticks) {
//	natural_t cpus = 0;
//	processor_info_array_t info = NULL;
//	mach_msg_type_number_t count = 0;
//	if (host_processor_info(mach_host_self(), PROCESSOR_CPU_LOAD_INFO, &cpus, &info, &count) != KERN_SUCCESS) {
//		return -1;
//	}
//	processor_cpu_load_info_t load = (processor_cpu_load_info_t)info;
//	uint64_t busy = 0;
//	for (natural_t i = 0; i < cpus; i++) {
//		busy += load[i].cpu_ticks[CPU_STATE_USER] + load[i].cpu_ticks[CPU_STATE_SYSTEM] + load[i].cpu_ticks[CPU_STATE_NICE];
//	}
//	vm_deallocate(mach_task_self(), (vm_address_t)info, count * sizeof(int));
//	*busy_ticks = busy;
//	return 0;
//}
//static int number_for(CFDictionaryRef dict, CFStringRef key, long long *out) {
//	CFNumberRef n = (CFNumberRef)CFDictionaryGetValue(dict, key);
//	if (n == NULL || CFGetTypeID(n) != CFNumberGetTypeID()) {
//		return -1;
//	}
//	return CFNumberGetValue(n, kCFNumberLongLongType, out) ? 0 : -1;
//}
//static int64_t usage_of(io_object_t entry) {
//	CFArrayRef usage = (CFArrayRef)IORegistryEntryCreateCFProperty(entry, CFSTR("AppUsage"), kCFAllocatorDefault, 0);
//	if (usage == NULL) {
//		return -1;
//	}
//	int64_t total = -1;
//	if (CFGetTypeID(usage) == CFArrayGetTypeID()) {
//		total = 0;
//		CFIndex n = CFArrayGetCount(usage);
//		for (CFIndex i = 0; i < n; i++) {
//			CFDictionaryRef u = (CFDictionaryRef)CFArrayGetValueAtIndex(usage, i);
//			long long acc = 0;
//			if (u != NULL && CFGetTypeID(u) == CFDictionaryGetTypeID() &&
//			    number_for(u, CFSTR("accumulatedGPUTime"), &acc) == 0 && acc > 0) {
//				total += acc;
//			}
//		}
//	}
//	CFRelease(usage);
//	return total;
//}
//#define MAX_CLIENTS 8
//static io_object_t g_clients[MAX_CLIENTS];
//static int g_client_count = 0;
//static int g_client_pid = -1;
//static double g_searched_at = -1e9;
//static io_object_t g_accel = IO_OBJECT_NULL;
//static double device_utilization(io_object_t accel) {
//	CFDictionaryRef stats = (CFDictionaryRef)IORegistryEntryCreateCFProperty(accel, CFSTR("PerformanceStatistics"), kCFAllocatorDefault, 0);
//	if (stats == NULL) {
//		return -1;
//	}
//	double out = -1;
//	long long v = 0;
//	if (CFGetTypeID(stats) == CFDictionaryGetTypeID() && number_for(stats, CFSTR("Device Utilization %"), &v) == 0) {
//		out = (double)v;
//	}
//	CFRelease(stats);
//	return out;
//}
//static int bento_gpu(int pid, double now_seconds, double search_again_after, uint64_t *proc_ns, double *machine_pct, int *found_machine, int *found_proc) {
//	*found_machine = 0;
//	*found_proc = 0;
//	*proc_ns = 0;
//	*machine_pct = 0;
//	io_iterator_t it = IO_OBJECT_NULL;
//	if (g_accel == IO_OBJECT_NULL) {
//		if (IOServiceGetMatchingServices(kIOMainPortDefault, IOServiceMatching("IOAccelerator"), &it) == KERN_SUCCESS) {
//			io_object_t entry;
//			while ((entry = IOIteratorNext(it)) != IO_OBJECT_NULL) {
//				if (g_accel == IO_OBJECT_NULL && device_utilization(entry) >= 0) {
//					IOObjectRetain(entry);
//					g_accel = entry;
//				}
//				IOObjectRelease(entry);
//			}
//			IOObjectRelease(it);
//		}
//	}
//	if (g_accel != IO_OBJECT_NULL) {
//		double util = device_utilization(g_accel);
//		if (util >= 0) {
//			*machine_pct = util;
//			*found_machine = 1;
//		} else {
//			IOObjectRelease(g_accel);
//			g_accel = IO_OBJECT_NULL;
//		}
//	}
//	if (g_client_count > 0 && g_client_pid == pid) {
//		uint64_t total = 0;
//		int ok = 1;
//		for (int i = 0; i < g_client_count; i++) {
//			int64_t acc = usage_of(g_clients[i]);
//			if (acc < 0) {
//				ok = 0;
//				break;
//			}
//			total += (uint64_t)acc;
//		}
//		if (ok) {
//			*proc_ns = total;
//			*found_proc = 1;
//			return 0;
//		}
//		for (int i = 0; i < g_client_count; i++) {
//			IOObjectRelease(g_clients[i]);
//		}
//		g_client_count = 0;
//		g_client_pid = -1;
//	}
//	if (now_seconds - g_searched_at < search_again_after) {
//		return 0;
//	}
//	char want[64];
//	snprintf(want, sizeof(want), "pid %d,", pid);
//	it = IO_OBJECT_NULL;
//	if (IOServiceGetMatchingServices(kIOMainPortDefault, IOServiceMatching("IOAccelerator"), &it) == KERN_SUCCESS) {
//		io_object_t accel;
//		while ((accel = IOIteratorNext(it)) != IO_OBJECT_NULL) {
//			io_iterator_t kids = IO_OBJECT_NULL;
//			if (IORegistryEntryCreateIterator(accel, kIOServicePlane, kIORegistryIterateRecursively, &kids) == KERN_SUCCESS) {
//				io_object_t entry;
//				while ((entry = IOIteratorNext(kids)) != IO_OBJECT_NULL) {
//					CFStringRef creator = (CFStringRef)IORegistryEntryCreateCFProperty(entry, CFSTR("IOUserClientCreator"), kCFAllocatorDefault, 0);
//					int mine = 0;
//					if (creator != NULL) {
//						char owner[128] = {0};
//						mine = CFGetTypeID(creator) == CFStringGetTypeID() &&
//						       CFStringGetCString(creator, owner, sizeof(owner), kCFStringEncodingUTF8) &&
//						       strncmp(owner, want, strlen(want)) == 0;
//						CFRelease(creator);
//					}
//					if (mine) {
//						int64_t acc = usage_of(entry);
//						if (acc >= 0) {
//							*proc_ns += (uint64_t)acc;
//							*found_proc = 1;
//							if (g_client_count < MAX_CLIENTS) {
//								IOObjectRetain(entry);
//								g_clients[g_client_count++] = entry;
//								g_client_pid = pid;
//							}
//						}
//					}
//					IOObjectRelease(entry);
//				}
//				IOObjectRelease(kids);
//			}
//			IOObjectRelease(accel);
//		}
//		IOObjectRelease(it);
//	}
//	if (*found_proc == 0) {
//		g_searched_at = now_seconds;
//	}
//	return 0;
//}
//static int bento_proc_all(void *buf, size_t cap, size_t *len) {
//	int mib[3] = {CTL_KERN, KERN_PROC, KERN_PROC_ALL};
//	size_t n = cap;
//	if (cap > 0 && sysctl(mib, 3, buf, &n, NULL, 0) == 0) {
//		*len = n;
//		return 0;
//	}
//	if (cap > 0 && errno != ENOMEM) {
//		return -1;
//	}
//	n = 0;
//	if (sysctl(mib, 3, NULL, &n, NULL, 0) != 0) {
//		return -1;
//	}
//	*len = n;
//	return 1;
//}
import "C"

import (
	"fmt"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

type darwinSources struct{}

func NewSources() Sources { return darwinSources{} }

const Supported = true

func (darwinSources) Process(pid int) (ProcStat, error) {
	var cpu, footprint C.uint64_t
	if C.bento_rusage(C.int(pid), &cpu, &footprint) != 0 {
		return ProcStat{}, fmt.Errorf("rusage of pid %d: not available", pid)
	}
	return ProcStat{Pid: pid, CPU: time.Duration(cpu), Footprint: uint64(footprint)}, nil
}

func (darwinSources) Memory() (MemStat, error) {
	var faults, pageins, decompressed C.uint32_t
	if C.bento_memory(&faults, &pageins, &decompressed) != 0 {
		return MemStat{}, fmt.Errorf("task info: not available")
	}
	return MemStat{Faults: uint32(faults), PageIns: uint32(pageins), Decompressed: uint32(decompressed)}, nil
}

const maxThreads = 512

func (darwinSources) Threads(pid int) ([]ThreadStat, error) {
	ids := make([]C.uint64_t, maxThreads)
	cpus := make([]C.uint64_t, maxThreads)
	names := make([]C.char, maxThreads*64)
	n := C.bento_threads(C.int(pid), C.int(maxThreads), &ids[0], &cpus[0], &names[0])
	if n < 0 {
		return nil, fmt.Errorf("threads of pid %d: not available", pid)
	}
	out := make([]ThreadStat, 0, int(n))
	for i := range int(n) {
		name := C.GoString(&names[i*64])
		out = append(out, ThreadStat{ID: uint64(ids[i]), Name: name, CPU: time.Duration(cpus[i])})
	}
	return out, nil
}

const maxTree = 256

func (d darwinSources) Tree(pid int) ([]ProcStat, error) {
	kids := childMap()
	out := make([]ProcStat, 0, 8)
	seen := map[int]bool{}
	queue := []int{pid}
	for len(queue) > 0 && len(out) < maxTree {
		cur := queue[0]
		queue = queue[1:]
		if seen[cur] {
			continue
		}
		seen[cur] = true
		st, err := d.Process(cur)
		if err != nil {
			st = ProcStat{Pid: cur, Unknown: true}
		} else {
			st.Name = processName(cur)
		}
		out = append(out, st)
		queue = append(queue, kids[cur]...)
	}
	return out, nil
}

var procTable struct {
	mu    sync.Mutex
	at    time.Time
	kids  map[int][]int
	names map[int]string
	buf   []byte
}

func readProcTable() ([]unix.KinfoProc, error) {
	for range 4 {
		var n C.size_t
		var p unsafe.Pointer
		if len(procTable.buf) > 0 {
			p = unsafe.Pointer(&procTable.buf[0])
		}
		switch C.bento_proc_all(p, C.size_t(len(procTable.buf)), &n) {
		case 0:
			return unsafe.Slice((*unix.KinfoProc)(p), int(n)/unix.SizeofKinfoProc), nil
		case 1:
			procTable.buf = make([]byte, int(n)+int(n)/8+16*unix.SizeofKinfoProc)
		default:
			return nil, fmt.Errorf("reading the process table failed")
		}
	}
	return nil, fmt.Errorf("the process table keeps outgrowing its buffer")
}

const procTableFresh = 500 * time.Millisecond

func childMap() map[int][]int {
	procTable.mu.Lock()
	defer procTable.mu.Unlock()
	if time.Since(procTable.at) < procTableFresh && procTable.kids != nil {
		return procTable.kids
	}
	procs, err := readProcTable()
	if err != nil {
		return procTable.kids
	}
	kids := make(map[int][]int, len(procs))
	names := make(map[int]string, len(procs))
	for i := range procs {
		p := &procs[i]
		pid, ppid := int(p.Proc.P_pid), int(p.Eproc.Ppid)
		if pid > 0 && ppid > 0 {
			kids[ppid] = append(kids[ppid], pid)
		}
		names[pid] = unix.ByteSliceToString(p.Proc.P_comm[:])
	}
	procTable.at, procTable.kids, procTable.names = time.Now(), kids, names
	return kids
}

func (darwinSources) FindProcess(names []string) (int, bool) {
	childMap()
	procTable.mu.Lock()
	defer procTable.mu.Unlock()
	for _, want := range names {
		for pid, comm := range procTable.names {
			if matchesProcess(comm, want) {
				return pid, true
			}
		}
	}
	return 0, false
}

func processName(pid int) string {
	buf := make([]C.char, 256)
	if C.bento_name(C.int(pid), &buf[0], C.int(len(buf))) < 0 {
		return ""
	}
	return C.GoString(&buf[0])
}

func (darwinSources) GPU(pid int) (GPUStat, error) {
	var procNs C.uint64_t
	var machine C.double
	var foundMachine, foundProc C.int
	now := C.double(time.Now().UnixNano()) / 1e9
	C.bento_gpu(C.int(pid), now, C.double(gpuSearchAgain.Seconds()), &procNs, &machine, &foundMachine, &foundProc)
	if foundMachine == 0 && foundProc == 0 {
		return GPUStat{}, nil
	}
	return GPUStat{Process: time.Duration(procNs), MachinePercent: float64(machine), Known: true}, nil
}

const gpuSearchAgain = 30 * time.Second

const machineTick = 10 * time.Millisecond

func (darwinSources) MachineCPU() (time.Duration, error) {
	var busy C.uint64_t
	if C.bento_machine_cpu(&busy) != 0 {
		return 0, fmt.Errorf("machine cpu: not available")
	}
	return time.Duration(busy) * machineTick, nil
}
