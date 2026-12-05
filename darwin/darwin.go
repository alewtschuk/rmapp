//go:build darwin

// + build darwin
// This Go file contains all the Go code to bridge MacOS native APIs from darwin.mm
package darwin

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework CoreServices
#include <stdlib.h>
#include <stdbool.h>
#include "darwin.mm"

extern char *TrashItem(const char *path);
extern char *BundleIdentifier(const char *path);
extern char *BundleInfoString(const char *path, const char *key);
extern bool LastUsedDate(const char *path, double *out);
*/
import "C"
import (
	"math"
	"time"
	"unsafe"
)

// MoveFileToTrash attempts to use CGo and unsafe to move a file to trash
// by interfacing with native NSFileManager API
func MoveFileToTrash(path string) bool {
	_, ok := TrashItem(path)
	return ok
}

// TrashItem moves the file at path to the Trash, returning the path the item
// now has in the Trash. The returned path is empty if macOS did not report it
func TrashItem(path string) (string, bool) {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	cResult := C.TrashItem(cPath)
	if cResult == nil {
		return "", false
	}
	defer C.free(unsafe.Pointer(cResult))

	return C.GoString(cResult), true
}

// GetAllocatedFileSize returns the actual disk usage of the file in bytes
func GetDiskUsageAtPath(path string) int64 {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	return int64(C.GetDiskUsageAtPath(cPath))
}

// GetBundleIdentifier reads the CFBundleIdentifier from the Info.plist of the
// bundle at path, returning false if the path is not a bundle or has no identifier
func GetBundleIdentifier(path string) (string, bool) {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	cBundleID := C.BundleIdentifier(cPath)
	if cBundleID == nil {
		return "", false
	}
	defer C.free(unsafe.Pointer(cBundleID))

	return C.GoString(cBundleID), true
}

// GetBundleVersion reads the user facing version (CFBundleShortVersionString)
// of the bundle at path, falling back to CFBundleVersion
func GetBundleVersion(path string) (string, bool) {
	for _, key := range []string{"CFBundleShortVersionString", "CFBundleVersion"} {
		if version, ok := bundleInfoString(path, key); ok && version != "" {
			return version, true
		}
	}
	return "", false
}

// Reads the string value of key from the Info.plist of the bundle at path
func bundleInfoString(path, key string) (string, bool) {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))
	cKey := C.CString(key)
	defer C.free(unsafe.Pointer(cKey))

	cValue := C.BundleInfoString(cPath, cKey)
	if cValue == nil {
		return "", false
	}
	defer C.free(unsafe.Pointer(cValue))

	return C.GoString(cValue), true
}

// GetLastUsedDate returns Spotlight's kMDItemLastUsedDate for path, returning
// false if Spotlight has no record of the item being used
func GetLastUsedDate(path string) (time.Time, bool) {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	var seconds C.double
	if !C.LastUsedDate(cPath, &seconds) {
		return time.Time{}, false
	}

	whole, frac := math.Modf(float64(seconds))
	return time.Unix(int64(whole), int64(frac*1e9)), true
}
