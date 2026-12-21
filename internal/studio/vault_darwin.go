//go:build darwin

package studioapp

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <Security/Security.h>
#include <stdlib.h>
#include <string.h>

static CFMutableDictionaryRef vr_query(const char *ref) {
	CFMutableDictionaryRef q = CFDictionaryCreateMutable(NULL,0,&kCFTypeDictionaryKeyCallBacks,&kCFTypeDictionaryValueCallBacks);
	CFStringRef account = CFStringCreateWithCString(NULL,ref,kCFStringEncodingUTF8);
	CFDictionarySetValue(q,kSecClass,kSecClassGenericPassword);
	CFDictionarySetValue(q,kSecAttrService,CFSTR("Vibereal Studio"));
	CFDictionarySetValue(q,kSecAttrAccount,account);
	CFRelease(account);
	return q;
}
static int vr_add(const char *ref,const char *key) {
	CFMutableDictionaryRef q=vr_query(ref);
	CFDataRef d=CFDataCreate(NULL,(const UInt8*)key,strlen(key));
	CFDictionarySetValue(q,kSecValueData,d);
	CFDictionarySetValue(q,kSecAttrLabel,CFSTR("Vibereal Studio – AI API key"));
	OSStatus result=SecItemAdd(q,NULL);
	CFRelease(d); CFRelease(q); return result;
}
static int vr_read(const char *ref, char **out) {
	CFMutableDictionaryRef q=vr_query(ref);
	CFDictionarySetValue(q,kSecReturnData,kCFBooleanTrue);
	CFDataRef d=NULL;
	OSStatus result=SecItemCopyMatching(q,(CFTypeRef*)&d);
	CFRelease(q);
	if(result!=errSecSuccess)return result;
	CFIndex n=CFDataGetLength(d);
	*out=calloc((size_t)n+1,1);
	if(*out!=NULL)memcpy(*out,CFDataGetBytePtr(d),(size_t)n);
	CFRelease(d);return *out==NULL ? errSecAllocate : errSecSuccess;
}
static int vr_del(const char *ref) {
	CFMutableDictionaryRef q=vr_query(ref);
	OSStatus result=SecItemDelete(q);CFRelease(q);
	return result==errSecItemNotFound ? 0 : result;
}
*/
import "C"
import (
	"crypto/rand"
	"fmt"
	"unsafe"
)

type systemVault struct{}

func keychainError(status C.int) error {
	if status != 0 {
		return fmt.Errorf("Keychain (%d)", int(status))
	}
	return nil
}
func (systemVault) save(k string) (string, error) {
	ref := "credential-" + rand.Text()
	r := C.CString(ref)
	defer C.free(unsafe.Pointer(r))
	key := C.CString(k)
	defer C.free(unsafe.Pointer(key))
	return ref, keychainError(C.vr_add(r, key))
}
func (systemVault) read(ref string) (string, error) {
	r := C.CString(ref)
	defer C.free(unsafe.Pointer(r))
	var key *C.char
	if err := keychainError(C.vr_read(r, &key)); err != nil {
		return "", err
	}
	defer C.free(unsafe.Pointer(key))
	return C.GoString(key), nil
}
func (systemVault) remove(ref string) error {
	r := C.CString(ref)
	defer C.free(unsafe.Pointer(r))
	return keychainError(C.vr_del(r))
}
