//go:build windows

package main

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	ole "github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
)

// The Store's own update check, StoreContext.GetAppAndOptionalStorePackageUpdatesAsync
// (Windows.Services.Store), called through WinRT.
//
// Libraries checked first (2026-12-02): saltosystems/winrt-go's generator
// writes Go that does not compile for Windows.Services.Store.StoreContext
// ("expected ')', found 'package'"; its README says it was built out only for
// Bluetooth), and zandercodes/gowinrt is GPL-3.0. go-ole (MIT, already a
// dependency through Wails) does the activation and strings; the Store and
// async interfaces are called by vtable position, and the IIDs and positions
// are taken from the Windows SDK 10.0.26100.0 headers
// winrt/windows.services.store.h and winrt/asyncinfo.h. Positions 0-2 are
// IUnknown and 3-5 IInspectable, so an interface's own methods start at 6.

var (
	iidStoreContextStatics = ole.NewGUID("{9C06EE5F-15C0-4E72-9330-D6191CEBD19C}")
	iidAsyncInfo           = ole.NewGUID("{00000036-0000-0000-C000-000000000046}")
	// AsyncOperationCompletedHandler<IVectorView<StorePackageUpdate>>
	iidUpdatesCompletedHandler = ole.NewGUID("{F8491BCD-2DB5-58E0-8C47-44E6EB10C12D}")
	iidUnknown                 = ole.NewGUID("{00000000-0000-0000-C000-000000000046}")
	// IAgileObject: the handler may be called on any thread.
	iidAgileObject = ole.NewGUID("{94EA2B94-E9CC-49E0-C0FF-EE64CA8F5B90}")

	procRoUninitialize = windows.NewLazySystemDLL("combase.dll").NewProc("RoUninitialize")
)

const (
	vtStoreContextStaticsGetDefault             = 6  // IStoreContextStatics.GetDefault
	vtGetAppAndOptionalStorePackageUpdatesAsync = 23 // IStoreContext, its 18th own method
	vtAsyncInfoErrorCode                        = 8  // IAsyncInfo.get_ErrorCode
	vtAsyncOperationPutCompleted                = 6  // IAsyncOperation<T>.put_Completed
	vtAsyncOperationGetResults                  = 8  // IAsyncOperation<T>.GetResults
	vtVectorViewSize                            = 7  // IVectorView<T>.get_Size

	asyncCompleted = 1 // AsyncStatus
	asyncCanceled  = 2

	roInitMultithreaded = 1
	sFalse              = 1 // S_FALSE: WinRT was already initialised on this thread
	eNoInterface        = 0x80004002
)

// comCall calls method index of the COM object obj with one pointer argument
// (nil for none) and returns its HRESULT.
func comCall(obj unsafe.Pointer, index int, arg unsafe.Pointer) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, index*int(unsafe.Sizeof(uintptr(0)))))
	hr, _, _ := syscall.SyscallN(fn, uintptr(obj), uintptr(arg))
	return hr
}

func comRelease(obj unsafe.Pointer) {
	if obj != nil {
		(*ole.IUnknown)(obj).Release()
	}
}

func hresult(what string, hr uintptr) error {
	return fmt.Errorf("%s failed (HRESULT 0x%08X)", what, uint32(hr))
}

// completedHandler is a COM object the Store calls when the update check
// finishes: a pointer to a vtable, then Go state. Live handlers are kept in
// handlers, keyed by their address, so the GC keeps them and the callbacks
// can find them from the bare address COM passes.
type completedHandler struct {
	vtbl *[4]uintptr // QueryInterface, AddRef, Release, Invoke
	refs atomic.Int32
	done chan int32 // receives the AsyncStatus
}

var (
	handlers sync.Map // uintptr -> *completedHandler

	handlerVtbl = [4]uintptr{
		syscall.NewCallback(handlerQueryInterface),
		syscall.NewCallback(handlerAddRef),
		syscall.NewCallback(handlerRelease),
		syscall.NewCallback(handlerInvoke),
	}
)

func lookupHandler(this uintptr) *completedHandler {
	h, ok := handlers.Load(this)
	if !ok {
		return nil
	}
	return h.(*completedHandler)
}

func handlerQueryInterface(this uintptr, iid *ole.GUID, ppv *uintptr) uintptr {
	if ole.IsEqualGUID(iid, iidUnknown) || ole.IsEqualGUID(iid, iidUpdatesCompletedHandler) || ole.IsEqualGUID(iid, iidAgileObject) {
		*ppv = this
		handlerAddRef(this)
		return 0
	}
	*ppv = 0
	return eNoInterface
}

func handlerAddRef(this uintptr) uintptr {
	if h := lookupHandler(this); h != nil {
		return uintptr(h.refs.Add(1))
	}
	return 0
}

func handlerRelease(this uintptr) uintptr {
	h := lookupHandler(this)
	if h == nil {
		return 0
	}
	n := h.refs.Add(-1)
	if n == 0 {
		handlers.Delete(this)
	}
	return uintptr(n)
}

func handlerInvoke(this, asyncInfo, status uintptr) uintptr {
	if h := lookupHandler(this); h != nil {
		h.done <- int32(status)
	}
	return 0
}

// storeUpdateCount asks the Store how many updates it has for this app and its
// optional packages, and waits until the Store says it has finished.
func storeUpdateCount() (int, error) {
	// WinRT is initialised per thread, so the goroutine stays on one.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.RoInitialize(roInitMultithreaded); err != nil {
		var oe *ole.OleError
		if !errors.As(err, &oe) || oe.Code() != sFalse {
			return 0, err
		}
	}
	defer procRoUninitialize.Call()

	statics, err := ole.RoGetActivationFactory("Windows.Services.Store.StoreContext", iidStoreContextStatics)
	if err != nil {
		return 0, err
	}
	defer comRelease(unsafe.Pointer(statics))

	var ctx unsafe.Pointer
	if hr := comCall(unsafe.Pointer(statics), vtStoreContextStaticsGetDefault, unsafe.Pointer(&ctx)); hr != 0 {
		return 0, hresult("StoreContext.GetDefault", hr)
	}
	defer comRelease(ctx)

	var op unsafe.Pointer
	if hr := comCall(ctx, vtGetAppAndOptionalStorePackageUpdatesAsync, unsafe.Pointer(&op)); hr != 0 {
		return 0, hresult("GetAppAndOptionalStorePackageUpdatesAsync", hr)
	}
	defer comRelease(op)

	h := &completedHandler{vtbl: &handlerVtbl, done: make(chan int32, 1)}
	h.refs.Store(1) // this function's reference
	key := uintptr(unsafe.Pointer(h))
	handlers.Store(key, h)
	defer handlerRelease(key)
	if hr := comCall(op, vtAsyncOperationPutCompleted, unsafe.Pointer(h)); hr != 0 {
		return 0, hresult("IAsyncOperation.put_Completed", hr)
	}

	switch <-h.done {
	case asyncCompleted:
	case asyncCanceled:
		return 0, errors.New("the Store update check was cancelled")
	default:
		return 0, asyncError(op)
	}

	var view unsafe.Pointer
	if hr := comCall(op, vtAsyncOperationGetResults, unsafe.Pointer(&view)); hr != 0 {
		return 0, hresult("IAsyncOperation.GetResults", hr)
	}
	defer comRelease(view)
	var n uint32
	if hr := comCall(view, vtVectorViewSize, unsafe.Pointer(&n)); hr != 0 {
		return 0, hresult("IVectorView.get_Size", hr)
	}
	return int(n), nil
}

// asyncError is the error the failed operation reports through IAsyncInfo.
func asyncError(op unsafe.Pointer) error {
	disp, err := (*ole.IUnknown)(op).QueryInterface(iidAsyncInfo)
	if err != nil {
		return err
	}
	info := unsafe.Pointer(disp)
	defer comRelease(info)
	var code int32
	if hr := comCall(info, vtAsyncInfoErrorCode, unsafe.Pointer(&code)); hr != 0 {
		return hresult("IAsyncInfo.get_ErrorCode", hr)
	}
	return hresult("the Store update check", uintptr(uint32(code)))
}
