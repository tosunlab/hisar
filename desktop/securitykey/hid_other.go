//go:build !linux && (!darwin || !cgo)

package securitykey

const isPlatformSupported = false

func openPlatformDevices() ([]device, error) { return nil, nil }
