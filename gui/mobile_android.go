//go:build mobile && android

package main

/*
#include <jni.h>
static const char* wisChars(JNIEnv* env, jstring s) { return (*env)->GetStringUTFChars(env, s, 0); }
static void wisRelease(JNIEnv* env, jstring s, const char* c) { (*env)->ReleaseStringUTFChars(env, s, c); }
static jstring wisString(JNIEnv* env, const char* c) { return (*env)->NewStringUTF(env, c); }
#include <stdlib.h>
*/
import "C"

import "unsafe"

func goString(env *C.JNIEnv, s C.jstring) string {
	c := C.wisChars(env, s)
	defer C.wisRelease(env, s, c)
	return C.GoString(c)
}

//export Java_online_wis_manga_Backend_start
func Java_online_wis_manga_Backend_start(env *C.JNIEnv, cls C.jclass, data, downloads C.jstring) C.jstring {
	url := C.CString(startMobile(goString(env, data), goString(env, downloads), mobileAddr))
	defer C.free(unsafe.Pointer(url))
	return C.wisString(env, url)
}

//export Java_online_wis_manga_Backend_resume
func Java_online_wis_manga_Backend_resume(env *C.JNIEnv, cls C.jclass) {
	resumeMobile()
}

func main() {}
