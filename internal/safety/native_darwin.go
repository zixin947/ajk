//go:build desktop && cgo

package safety

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
static char *displayName(const char *path) {
 @autoreleasepool {
 NSBundle *bundle = [NSBundle bundleWithPath:[NSString stringWithUTF8String:path]];
 id name = [bundle objectForInfoDictionaryKey:@"CFBundleDisplayName"];
 if (![name isKindOfClass:[NSString class]]) return NULL;
 return strdup([name UTF8String]);
 }
}
static int requestQuit(int pid){
 @autoreleasepool {
 NSRunningApplication *app=[NSRunningApplication runningApplicationWithProcessIdentifier:pid];
 return app ? [app terminate] : -1;
 }
}
*/
import "C"
import "unsafe"
import "golang.org/x/sys/unix"

func appName(path string) string {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	n := C.displayName(p)
	if n == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(n))
	return C.GoString(n)
}

func terminateApp(pid int) bool {
	r := C.requestQuit(C.int(pid))
	if r < 0 {
		return unix.Kill(pid, unix.SIGTERM) == nil
	}
	return r != 0
}
