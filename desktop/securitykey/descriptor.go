package securitykey

// fidoUsagePage is the HID usage page of FIDO authenticators (CTAP 2.1 §11.2.8.1).
const fidoUsagePage = 0xf1d0

// isFIDODescriptor reads a HID report descriptor's first usage page: a FIDO key's is 0xF1D0.
func isFIDODescriptor(descriptor []byte) bool {
	for index := 0; index < len(descriptor); {
		prefix := descriptor[index]
		if prefix == 0xfe { // a long item: size, tag, data
			if index+1 >= len(descriptor) {
				return false
			}
			index += 3 + int(descriptor[index+1])
			continue
		}
		size := int(prefix & 0x03)
		if size == 3 {
			size = 4
		}
		if index+1+size > len(descriptor) {
			return false
		}
		if prefix&0xfc == 0x04 { // Usage Page, a global item
			value := 0
			for offset := size - 1; offset >= 0; offset-- {
				value = value<<8 | int(descriptor[index+1+offset])
			}
			return value == fidoUsagePage
		}
		index += 1 + size
	}
	return false
}
