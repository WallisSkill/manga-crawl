//go:build mobile && ios

package main

// #include <stdlib.h>
import "C"

// WisStart returns the URL the web view opens; the caller frees it
//
//export WisStart
func WisStart(data, downloads *C.char) *C.char {
	return C.CString(startMobile(C.GoString(data), C.GoString(downloads), mobileAddr))
}

//export WisResume
func WisResume() {
	resumeMobile()
}

func main() {}
