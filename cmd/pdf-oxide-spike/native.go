//go:build pdf_oxide_spike

package main

/*
#include <pdf_oxide_c/pdf_oxide.h>
*/
import "C"

func nativePDFoxideVersion() string {
	return C.GoString(C.pdf_oxide_version())
}
