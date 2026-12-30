//go:build pdf_oxide_native && cgo

package pdf

/*
#include <pdf_oxide_c/pdf_oxide.h>
*/
import "C"

func linkedNativeVersion() string {
	return C.GoString(C.pdf_oxide_version())
}

func silenceNativeLogs() {
	C.pdf_oxide_set_log_level(0)
}
