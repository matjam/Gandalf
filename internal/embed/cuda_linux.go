//go:build linux && cgo && (ORT || ALL)

package embed

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdlib.h>

static int preloadGlobal(const char *name) {
	// Intentional handle retention: cuDNN symbols must remain globally
	// visible for the lifetime of the ONNX Runtime CUDA provider.
	return dlopen(name, RTLD_LAZY | RTLD_GLOBAL) != NULL;
}
*/
import "C"

import (
	"sync"
	"unsafe"
)

var preloadCUDAOnce sync.Once

// prepareCUDAProvider ensures cuDNN symbols are globally visible before ONNX
// Runtime dlopens libonnxruntime_providers_cuda.so. Some Linux builds (such as
// Arch's onnxruntime-opt-cuda) omit DT_NEEDED for libcudnn.so.9, causing CUDA
// provider loading to fail with unresolved cuDNN symbols unless preloaded with
// RTLD_GLOBAL.
func prepareCUDAProvider() {
	preloadCUDAOnce.Do(func() {
		for _, name := range []string{"libcudnn.so.9", "libcudnn.so"} {
			cName := C.CString(name)
			ok := C.preloadGlobal(cName) != 0
			C.free(unsafe.Pointer(cName))
			if ok {
				return
			}
		}
	})
}
