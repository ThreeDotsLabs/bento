//go:build darwin && cgo

package perf

//#include <dispatch/dispatch.h>
//#include <stdatomic.h>
//#include <stdint.h>
//static _Atomic uint64_t bentoMainAnswered;
//static void bentoMainPong(void *seq) {
//	atomic_store(&bentoMainAnswered, (uint64_t)(uintptr_t)seq);
//}
//static void bentoMainPing(uint64_t seq) {
//	dispatch_async_f(dispatch_get_main_queue(), (void *)(uintptr_t)seq, bentoMainPong);
//}
//static uint64_t bentoMainLastAnswer(void) {
//	return atomic_load(&bentoMainAnswered);
//}
import "C"

type mainQueue struct{}

func NewMainThread() LoopProbe { return mainQueue{} }

func (mainQueue) Ping(seq uint64) { C.bentoMainPing(C.uint64_t(seq)) }

func (mainQueue) Answered() uint64 { return uint64(C.bentoMainLastAnswer()) }

func (mainQueue) Waiting() {}
func (mainQueue) Busy()    {}
