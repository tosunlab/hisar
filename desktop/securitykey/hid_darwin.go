//go:build darwin && cgo

package securitykey

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include <IOKit/hid/IOHIDManager.h>
#include <IOKit/hid/IOHIDKeys.h>
#include <CoreFoundation/CoreFoundation.h>
#include <stdlib.h>
#include <string.h>

// A FIDO HID interface, opened and scheduled on the run loop of the thread that opened it: every call of a ceremony runs
// on that thread (runtime.LockOSThread), and a read runs that run loop in the device's own mode until a report came.
#define HISAR_REPORT_SIZE 64
#define HISAR_QUEUE_SIZE 32

typedef struct {
	IOHIDDeviceRef device;
	CFStringRef mode;
	uint8_t buffer[HISAR_REPORT_SIZE];
	uint8_t queue[HISAR_QUEUE_SIZE][HISAR_REPORT_SIZE];
	int head;
	int count;
	int isRemoved;
} hisar_hid;

static void hisar_hid_on_report(void *context, IOReturn result, void *sender, IOHIDReportType type, uint32_t reportID, uint8_t *report, CFIndex length) {
	hisar_hid *hid = context;
	if (result != kIOReturnSuccess || hid->count == HISAR_QUEUE_SIZE) {
		return;
	}
	int slot = (hid->head + hid->count) % HISAR_QUEUE_SIZE;
	memset(hid->queue[slot], 0, HISAR_REPORT_SIZE);
	memcpy(hid->queue[slot], report, length > HISAR_REPORT_SIZE ? HISAR_REPORT_SIZE : (size_t)length);
	hid->count++;
	CFRunLoopStop(CFRunLoopGetCurrent());
}

static void hisar_hid_on_removal(void *context, IOReturn result, void *sender) {
	hisar_hid *hid = context;
	hid->isRemoved = 1;
	CFRunLoopStop(CFRunLoopGetCurrent());
}

static CFNumberRef hisar_number(int value) {
	return CFNumberCreate(kCFAllocatorDefault, kCFNumberIntType, &value);
}

// hisar_hid_open_all opens every FIDO HID interface; *out holds them, the return value is their number.
static int hisar_hid_open_all(hisar_hid ***out) {
	*out = NULL;
	IOHIDManagerRef manager = IOHIDManagerCreate(kCFAllocatorDefault, kIOHIDOptionsTypeNone);
	if (manager == NULL) {
		return 0;
	}
	CFMutableDictionaryRef matching = CFDictionaryCreateMutable(kCFAllocatorDefault, 2, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFNumberRef usagePage = hisar_number(0xf1d0);
	CFNumberRef usage = hisar_number(0x01);
	CFDictionarySetValue(matching, CFSTR(kIOHIDDeviceUsagePageKey), usagePage);
	CFDictionarySetValue(matching, CFSTR(kIOHIDDeviceUsageKey), usage);
	CFRelease(usagePage);
	CFRelease(usage);
	IOHIDManagerSetDeviceMatching(manager, matching);
	CFRelease(matching);
	CFSetRef devices = IOHIDManagerCopyDevices(manager);
	int opened = 0;
	if (devices != NULL) {
		CFIndex total = CFSetGetCount(devices);
		IOHIDDeviceRef *references = calloc(total, sizeof(IOHIDDeviceRef));
		*out = calloc(total, sizeof(hisar_hid *));
		CFSetGetValues(devices, (const void **)references);
		for (CFIndex index = 0; index < total; index++) {
			IOHIDDeviceRef device = references[index];
			if (IOHIDDeviceOpen(device, kIOHIDOptionsTypeNone) != kIOReturnSuccess) {
				continue;
			}
			hisar_hid *hid = calloc(1, sizeof(hisar_hid));
			CFRetain(device);
			hid->device = device;
			hid->mode = CFStringCreateWithFormat(kCFAllocatorDefault, NULL, CFSTR("com.tryhisar.hisar.securitykey.%p"), (void *)hid);
			IOHIDDeviceRegisterInputReportCallback(device, hid->buffer, HISAR_REPORT_SIZE, hisar_hid_on_report, hid);
			IOHIDDeviceRegisterRemovalCallback(device, hisar_hid_on_removal, hid);
			IOHIDDeviceScheduleWithRunLoop(device, CFRunLoopGetCurrent(), hid->mode);
			(*out)[opened++] = hid;
		}
		free(references);
		CFRelease(devices);
	}
	CFRelease(manager);
	return opened;
}

static hisar_hid *hisar_hid_at(hisar_hid **all, int index) {
	return all[index];
}

static int hisar_hid_write(hisar_hid *hid, const uint8_t *report) {
	if (hid->isRemoved) {
		return -1;
	}
	return IOHIDDeviceSetReport(hid->device, kIOHIDReportTypeOutput, 0, report, HISAR_REPORT_SIZE) == kIOReturnSuccess ? 0 : -1;
}

// hisar_hid_read returns 1 with a report in out, 0 after timeout seconds without one, and -1 when the key is gone.
static int hisar_hid_read(hisar_hid *hid, uint8_t *out, double timeout) {
	if (hid->count == 0 && !hid->isRemoved) {
		CFRunLoopRunInMode(hid->mode, timeout, true);
	}
	if (hid->count > 0) {
		memcpy(out, hid->queue[hid->head], HISAR_REPORT_SIZE);
		memset(hid->queue[hid->head], 0, HISAR_REPORT_SIZE);
		hid->head = (hid->head + 1) % HISAR_QUEUE_SIZE;
		hid->count--;
		return 1;
	}
	return hid->isRemoved ? -1 : 0;
}

static void hisar_hid_close(hisar_hid *hid) {
	IOHIDDeviceRegisterInputReportCallback(hid->device, hid->buffer, HISAR_REPORT_SIZE, NULL, NULL);
	IOHIDDeviceRegisterRemovalCallback(hid->device, NULL, NULL);
	IOHIDDeviceUnscheduleFromRunLoop(hid->device, CFRunLoopGetCurrent(), hid->mode);
	IOHIDDeviceClose(hid->device, kIOHIDOptionsTypeNone);
	CFRelease(hid->device);
	CFRelease(hid->mode);
	memset(hid, 0, sizeof(hisar_hid));
	free(hid);
}
*/
import "C"

import (
	"errors"
	"time"
	"unsafe"
)

// On the Mac, IOKit opens FIDO keys for any program outside the App Sandbox, without a permission prompt: their usage
// page is not a keyboard's, so Input Monitoring does not apply.
const isPlatformSupported = true

var errKeyRemoved = errors.New("securitykey: the security key was removed")

func openPlatformDevices() ([]device, error) {
	var all **C.hisar_hid
	count := int(C.hisar_hid_open_all(&all))
	if all == nil {
		return nil, nil
	}
	defer C.free(unsafe.Pointer(all))
	devices := make([]device, 0, count)
	for index := range count {
		devices = append(devices, &iokitDevice{hid: C.hisar_hid_at(all, C.int(index))})
	}
	return devices, nil
}

type iokitDevice struct {
	hid *C.hisar_hid
}

func (device *iokitDevice) WriteReport(report []byte) error {
	buffer := make([]byte, reportSize)
	copy(buffer, report)
	if C.hisar_hid_write(device.hid, (*C.uint8_t)(unsafe.Pointer(&buffer[0]))) != 0 {
		return errKeyRemoved
	}
	return nil
}

func (device *iokitDevice) ReadReport(timeout time.Duration) ([]byte, error) {
	report := make([]byte, reportSize)
	switch C.hisar_hid_read(device.hid, (*C.uint8_t)(unsafe.Pointer(&report[0])), C.double(timeout.Seconds())) {
	case 1:
		return report, nil
	case 0:
		return nil, errReadTimeout
	}
	return nil, errKeyRemoved
}

func (device *iokitDevice) Close() error {
	if device.hid != nil {
		C.hisar_hid_close(device.hid)
		device.hid = nil
	}
	return nil
}
