package securitykey

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// On Linux a FIDO key is a hidraw device whose report descriptor has the FIDO usage page. Distributions let the
// logged-in user open it (systemd's uaccess for security tokens, or the u2f udev rules); a Flatpak needs
// --device=all, which Hisar's does not ask for, so there security keys are not found.
const isPlatformSupported = true

const hidrawClass = "/sys/class/hidraw"

func openPlatformDevices() ([]device, error) {
	entries, err := os.ReadDir(hidrawClass)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var devices []device
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "hidraw") {
			continue
		}
		descriptor, err := os.ReadFile(filepath.Join(hidrawClass, name, "device", "report_descriptor"))
		if err != nil || !isFIDODescriptor(descriptor) {
			continue
		}
		file, err := os.OpenFile(filepath.Join("/dev", name), os.O_RDWR, 0)
		if err != nil {
			continue
		}
		devices = append(devices, &hidrawDevice{file: file})
	}
	return devices, nil
}

// hidrawDevice is an open /dev/hidrawN: reports are written with the report ID 0 in front, and read without one.
type hidrawDevice struct {
	file *os.File
}

func (device *hidrawDevice) WriteReport(report []byte) error {
	_, err := device.file.Write(append([]byte{0}, report...))
	return err
}

func (device *hidrawDevice) ReadReport(timeout time.Duration) ([]byte, error) {
	if err := device.file.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return nil, err
	}
	report := make([]byte, reportSize)
	count, err := device.file.Read(report)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return nil, errReadTimeout
	}
	if err != nil {
		return nil, err
	}
	return report[:count], nil
}

func (device *hidrawDevice) Close() error { return device.file.Close() }
