package fswatch

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const (
	createNoDefer    = 0x02
	createWatchRoot  = 0x04
	createFileEvents = 0x10

	streamFlags = createFileEvents | createNoDefer | createWatchRoot
)

const (
	flagMustScanSubDirs  = 0x00000001
	flagUserDropped      = 0x00000002
	flagKernelDropped    = 0x00000004
	flagHistoryDone      = 0x00000010
	flagRootChanged      = 0x00000020
	flagMount            = 0x00000040
	flagUnmount          = 0x00000080
	flagItemCreated      = 0x00000100
	flagItemRemoved      = 0x00000200
	flagItemInodeMetaMod = 0x00000400
	flagItemRenamed      = 0x00000800
	flagItemModified     = 0x00001000
	flagItemChangeOwner  = 0x00004000
	flagItemIsDir        = 0x00020000
)

const (
	cfStringEncodingUTF8 = 0x08000100
	eventIDSinceNow      = ^uint64(0)
)

type streamContext struct {
	version         int
	info            uintptr
	retain          uintptr
	release         uintptr
	copyDescription uintptr
}

var (
	cfStringCreateWithCString func(alloc uintptr, s string, enc uint32) uintptr
	cfArrayCreate             func(alloc uintptr, values *uintptr, n int, callbacks uintptr) uintptr
	cfRelease                 func(ref uintptr)
	fsEventStreamCreate       func(alloc, callback uintptr, ctx *streamContext, paths uintptr, since uint64, latency float64, flags uint32) uintptr
	fsEventStreamSetQueue     func(stream, queue uintptr)
	fsEventStreamStart        func(stream uintptr) bool
	fsEventStreamStop         func(stream uintptr)
	fsEventStreamInvalidate   func(stream uintptr)
	fsEventStreamRelease      func(stream uintptr)
	dispatchQueueCreate       func(label string, attr uintptr) uintptr
	dispatchSyncF             func(queue, ctx, work uintptr)
	dispatchRelease           func(obj uintptr)

	cfTypeArrayCallBacks uintptr

	eventsCallback uintptr
	noopCallback   uintptr

	loadOnce sync.Once
	loadErr  error
)

var registry = struct {
	sync.RWMutex
	next     uintptr
	watchers map[uintptr]*Watcher
}{watchers: map[uintptr]*Watcher{}}

func load() error {
	loadOnce.Do(func() {
		open := func(path string) uintptr {
			if loadErr != nil {
				return 0
			}
			h, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
			if err != nil {
				loadErr = fmt.Errorf("fswatch: load %s: %w", path, err)
			}
			return h
		}
		cf := open("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
		cs := open("/System/Library/Frameworks/CoreServices.framework/CoreServices")
		sys := open("/usr/lib/libSystem.B.dylib")
		if loadErr != nil {
			return
		}
		defer func() {
			if r := recover(); r != nil {
				loadErr = fmt.Errorf("fswatch: bind FSEvents: %v", r)
			}
		}()
		purego.RegisterLibFunc(&cfStringCreateWithCString, cf, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&cfArrayCreate, cf, "CFArrayCreate")
		purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
		purego.RegisterLibFunc(&fsEventStreamCreate, cs, "FSEventStreamCreate")
		purego.RegisterLibFunc(&fsEventStreamSetQueue, cs, "FSEventStreamSetDispatchQueue")
		purego.RegisterLibFunc(&fsEventStreamStart, cs, "FSEventStreamStart")
		purego.RegisterLibFunc(&fsEventStreamStop, cs, "FSEventStreamStop")
		purego.RegisterLibFunc(&fsEventStreamInvalidate, cs, "FSEventStreamInvalidate")
		purego.RegisterLibFunc(&fsEventStreamRelease, cs, "FSEventStreamRelease")
		purego.RegisterLibFunc(&dispatchQueueCreate, sys, "dispatch_queue_create")
		purego.RegisterLibFunc(&dispatchSyncF, sys, "dispatch_sync_f")
		purego.RegisterLibFunc(&dispatchRelease, sys, "dispatch_release")
		sym, err := purego.Dlsym(cf, "kCFTypeArrayCallBacks")
		if err != nil {
			loadErr = fmt.Errorf("fswatch: kCFTypeArrayCallBacks: %w", err)
			return
		}
		cfTypeArrayCallBacks = sym
		eventsCallback = purego.NewCallback(onEvents)
		noopCallback = purego.NewCallback(func(ctx uintptr) {})
	})
	return loadErr
}

type fsevents struct {
	w       *Watcher
	queue   uintptr
	latency float64
	stream  uintptr
	id      uintptr
}

func newBackend(w *Watcher) (backend, error) {
	if err := load(); err != nil {
		return nil, err
	}
	q := dispatchQueueCreate("com.bento.fswatch", 0)
	if q == 0 {
		return nil, errors.New("fswatch: dispatch_queue_create failed")
	}
	return &fsevents{w: w, queue: q, latency: w.opts.Latency.Seconds()}, nil
}

func (f *fsevents) setRoots(roots []string) error {
	var stream, id uintptr
	if len(roots) > 0 {
		var err error
		stream, id, err = f.start(roots)
		if err != nil {
			return err
		}
	}
	oldStream, oldID := f.stream, f.id
	f.stream, f.id = stream, id
	f.stop(oldStream, oldID)
	return nil
}

func (f *fsevents) close() {
	f.stop(f.stream, f.id)
	f.stream, f.id = 0, 0
	dispatchRelease(f.queue)
	f.queue = 0
}

func (f *fsevents) start(roots []string) (uintptr, uintptr, error) {
	strs := make([]uintptr, len(roots))
	for i, r := range roots {
		strs[i] = cfStringCreateWithCString(0, r, cfStringEncodingUTF8)
		if strs[i] == 0 {
			for _, s := range strs[:i] {
				cfRelease(s)
			}
			return 0, 0, fmt.Errorf("fswatch: CFString for %q failed", r)
		}
	}
	paths := cfArrayCreate(0, &strs[0], len(strs), cfTypeArrayCallBacks)
	for _, s := range strs {
		cfRelease(s)
	}
	if paths == 0 {
		return 0, 0, errors.New("fswatch: CFArrayCreate failed")
	}
	defer cfRelease(paths)

	registry.Lock()
	registry.next++
	id := registry.next
	registry.watchers[id] = f.w
	registry.Unlock()

	ctx := streamContext{info: id}
	stream := fsEventStreamCreate(0, eventsCallback, &ctx, paths, eventIDSinceNow, f.latency, streamFlags)
	if stream == 0 {
		unregister(id)
		return 0, 0, fmt.Errorf("fswatch: FSEventStreamCreate failed for %v", roots)
	}
	fsEventStreamSetQueue(stream, f.queue)
	if !fsEventStreamStart(stream) {
		fsEventStreamInvalidate(stream)
		fsEventStreamRelease(stream)
		unregister(id)
		return 0, 0, fmt.Errorf("fswatch: FSEventStreamStart failed for %v", roots)
	}
	return stream, id, nil
}

func (f *fsevents) stop(stream, id uintptr) {
	if stream == 0 {
		return
	}
	fsEventStreamStop(stream)
	fsEventStreamInvalidate(stream)
	dispatchSyncF(f.queue, 0, noopCallback)
	fsEventStreamRelease(stream)
	unregister(id)
}

func unregister(id uintptr) {
	registry.Lock()
	delete(registry.watchers, id)
	registry.Unlock()
}

func onEvents(stream, info, n uintptr, paths **byte, flags *uint32, ids *uint64) {
	registry.RLock()
	w := registry.watchers[info]
	registry.RUnlock()
	if w == nil || n == 0 {
		return
	}
	ok := crash.Guard("fswatch callback", func() {
		ps := unsafe.Slice(paths, n)
		fs := unsafe.Slice(flags, n)
		events := make([]Event, 0, n)
		for i := range ps {
			op, all := opOf(fs[i])
			if op == 0 {
				continue
			}
			path := ""
			if !all {
				path = filepath.Clean(goString(ps[i]))
			}
			events = append(events, Event{Path: path, Op: op})
		}
		w.push(events)
	})
	if !ok {
		w.push([]Event{{Op: MustRescan}})
	}
}

func opOf(f uint32) (op Op, all bool) {
	if f&(flagUserDropped|flagKernelDropped|flagHistoryDone) != 0 {
		return MustRescan, true
	}
	if f&(flagMustScanSubDirs|flagRootChanged|flagMount|flagUnmount) != 0 {
		return MustRescan, false
	}
	if f&flagItemCreated != 0 {
		op |= Create
	}
	if f&flagItemRemoved != 0 {
		op |= Remove
	}
	if f&flagItemRenamed != 0 {
		op |= Rename
	}
	if f&(flagItemModified|flagItemInodeMetaMod|flagItemChangeOwner) != 0 {
		op |= Modify
	}
	if op != 0 && f&flagItemIsDir != 0 {
		op |= IsDir
	}
	return op, false
}

func goString(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}
