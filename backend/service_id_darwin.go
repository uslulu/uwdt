package backend

/*
#cgo LDFLAGS: -framework SystemConfiguration -framework CoreFoundation
#include <SystemConfiguration/SystemConfiguration.h>
#include <stdlib.h>

// Resolve only the current network location. A service name or BSD device
// alone can be reused after removal of a service or a location switch.
static int uwdtServiceID(const char *dev, const char *name, char *out, int size) {
 SCPreferencesRef prefs = SCPreferencesCreate(NULL, CFSTR("UWDT DNS"), NULL);
 if (!prefs) return 0;
 SCNetworkSetRef set = SCNetworkSetCopyCurrent(prefs);
 CFArrayRef services = set ? SCNetworkSetCopyServices(set) : NULL;
 CFStringRef device = CFStringCreateWithCString(NULL, dev, kCFStringEncodingUTF8);
 CFStringRef label = CFStringCreateWithCString(NULL, name, kCFStringEncodingUTF8);
 int found = 0;
 if (services && device && label) {
   for (CFIndex i=0; i<CFArrayGetCount(services); i++) {
     SCNetworkServiceRef service = (SCNetworkServiceRef)CFArrayGetValueAtIndex(services,i);
     CFStringRef n = SCNetworkServiceGetName(service);
     if (!n || !CFEqual(label,n)) continue;
     SCNetworkInterfaceRef iface = SCNetworkServiceGetInterface(service);
     CFStringRef bsd = iface ? SCNetworkInterfaceGetBSDName(iface) : NULL;
     CFStringRef sid = SCNetworkServiceGetServiceID(service);
     if (found || !bsd || !CFEqual(bsd,device) || !sid ||
         !CFStringGetCString(sid,out,size,kCFStringEncodingUTF8)) { found=0; break; }
     found=1;
   }
 }
 if (label) CFRelease(label);
 if (device) CFRelease(device);
 if (services) CFRelease(services);
 if (set) CFRelease(set);
 CFRelease(prefs);
 return found;
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

func networkServiceID(device, name string) (string, error) {
	dev := C.CString(device)
	defer C.free(unsafe.Pointer(dev))
	label := C.CString(name)
	defer C.free(unsafe.Pointer(label))
	var id [128]C.char
	if C.uwdtServiceID(dev, label, &id[0], C.int(len(id))) != 1 {
		return "", errors.New("не удалось подтвердить идентификатор сетевой службы")
	}
	return C.GoString(&id[0]), nil
}
