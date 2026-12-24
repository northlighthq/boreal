//go:build darwin && cgo

package keyring

/*
#cgo LDFLAGS: -framework CoreFoundation -framework Security
#include <stdlib.h>
#include <string.h>
#include <CoreFoundation/CoreFoundation.h>
#include <Security/Security.h>

static CFMutableDictionaryRef kr_query(const char *service, const char *account) {
	CFMutableDictionaryRef query = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFStringRef serviceText = CFStringCreateWithCString(NULL, service, kCFStringEncodingUTF8);
	CFStringRef accountText = CFStringCreateWithCString(NULL, account, kCFStringEncodingUTF8);
	CFDictionarySetValue(query, kSecClass, kSecClassGenericPassword);
	CFDictionarySetValue(query, kSecAttrService, serviceText);
	CFDictionarySetValue(query, kSecAttrAccount, accountText);
	CFRelease(serviceText);
	CFRelease(accountText);
	return query;
}

static OSStatus kr_set(const char *service, const char *account, const char *label, const void *data, int len) {
	CFMutableDictionaryRef query = kr_query(service, account);
	SecItemDelete(query);
	CFDataRef contents = CFDataCreate(NULL, data, len);
	CFStringRef labelText = CFStringCreateWithCString(NULL, label, kCFStringEncodingUTF8);
	CFDictionarySetValue(query, kSecValueData, contents);
	CFDictionarySetValue(query, kSecAttrLabel, labelText);
	OSStatus st = SecItemAdd(query, NULL);
	CFRelease(contents);
	CFRelease(labelText);
	CFRelease(query);
	return st;
}

static OSStatus kr_get(const char *service, const char *account, void **out, int *len) {
	CFMutableDictionaryRef query = kr_query(service, account);
	CFDictionarySetValue(query, kSecReturnData, kCFBooleanTrue);
	CFDictionarySetValue(query, kSecMatchLimit, kSecMatchLimitOne);
	CFTypeRef found = NULL;
	OSStatus st = SecItemCopyMatching(query, &found);
	CFRelease(query);

	if (st != errSecSuccess) {
		return st;
	}

	CFDataRef contents = (CFDataRef)found;
	*len = (int)CFDataGetLength(contents);
	*out = malloc(*len > 0 ? *len : 1);
	memcpy(*out, CFDataGetBytePtr(contents), *len);
	CFRelease(found);
	return st;
}

static OSStatus kr_delete(const char *service, const char *account) {
	CFMutableDictionaryRef query = kr_query(service, account);
	OSStatus st = SecItemDelete(query);
	CFRelease(query);
	return st;
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

const (
	appService    = "Windgate"
	legacyService = "Boreal"
	itemNotFound  = -25300
)

func status(st C.OSStatus) error {
	switch st {
	case 0:
		return nil
	case itemNotFound:
		return ErrNotFound
	}

	return fmt.Errorf("keyring: keychain error %d", int(st))
}

func systemSet(service, id, label string, value []byte) error {
	cs, ca, cl := C.CString(service), C.CString(id), C.CString(label)
	defer C.free(unsafe.Pointer(cs))
	defer C.free(unsafe.Pointer(ca))
	defer C.free(unsafe.Pointer(cl))

	var secret unsafe.Pointer

	if len(value) > 0 {
		secret = unsafe.Pointer(&value[0])
	}

	return status(C.kr_set(cs, ca, cl, secret, C.int(len(value))))
}

func systemGet(service, id string) ([]byte, error) {
	cs, ca := C.CString(service), C.CString(id)
	defer C.free(unsafe.Pointer(cs))
	defer C.free(unsafe.Pointer(ca))

	var out unsafe.Pointer
	var size C.int

	if err := status(C.kr_get(cs, ca, &out, &size)); err != nil {
		return nil, err
	}

	defer C.free(out)

	if size == 0 {
		return nil, ErrNotFound
	}

	return C.GoBytes(out, size), nil
}

func systemDelete(service, id string) error {
	cs, ca := C.CString(service), C.CString(id)
	defer C.free(unsafe.Pointer(cs))
	defer C.free(unsafe.Pointer(ca))

	return status(C.kr_delete(cs, ca))
}
