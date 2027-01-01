package importer

import (
	"bytes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/totp"
)

// keePassNode is an element of the database's XML. Protected values are decrypted while the document is read, since
// the key stream runs through them in document order.
type keePassNode struct {
	name        string
	attributes  map[string]string
	text        string
	isProtected bool
	children    []*keePassNode
}

func (node *keePassNode) child(name string) *keePassNode {
	if node == nil {
		return nil
	}
	for _, child := range node.children {
		if child.name == name {
			return child
		}
	}
	return nil
}

func (node *keePassNode) childText(name string) string {
	if child := node.child(name); child != nil {
		return child.text
	}
	return ""
}

func (node *keePassNode) all(name string) []*keePassNode {
	found := []*keePassNode{}
	if node == nil {
		return found
	}
	for _, child := range node.children {
		if child.name == name {
			found = append(found, child)
		}
	}
	return found
}

const keePassMaxDepth = 512

func readKeePassXML(document []byte, stream cipher.Stream) (*keePassNode, error) {
	decoder := xml.NewDecoder(bytes.NewReader(document))
	root := &keePassNode{}
	stack := []*keePassNode{root}
	var text strings.Builder
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errDamagedKeePass
		}
		switch token := token.(type) {
		case xml.StartElement:
			if len(stack) > keePassMaxDepth {
				return nil, errDamagedKeePass
			}
			node := &keePassNode{name: token.Name.Local, attributes: map[string]string{}}
			for _, attribute := range token.Attr {
				node.attributes[attribute.Name.Local] = attribute.Value
			}
			parent := stack[len(stack)-1]
			parent.children = append(parent.children, node)
			stack = append(stack, node)
			text.Reset()
		case xml.CharData:
			text.Write(token)
		case xml.EndElement:
			node := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if len(node.children) == 0 {
				node.text = text.String()
				if strings.EqualFold(node.attributes["Protected"], "True") {
					value, err := base64.StdEncoding.DecodeString(strings.TrimSpace(node.text))
					if err != nil {
						return nil, errDamagedKeePass
					}
					if stream != nil {
						stream.XORKeyStream(value, value)
					}
					node.text, node.isProtected = string(value), true
					clear(value)
				}
			}
			text.Reset()
		}
	}
	if len(stack) != 1 {
		return nil, errDamagedKeePass
	}
	return root, nil
}

func parseKeePass(content []byte, secrets Secrets) (*Result, error) {
	document, err := openKeePass(content, secrets)
	if err != nil {
		return nil, err
	}
	defer clear(document.xml)
	root, err := readKeePassXML(document.xml, document.stream)
	if err != nil {
		return nil, err
	}
	file := root.child("KeePassFile")
	topGroup := file.child("Root").child("Group")
	if topGroup == nil {
		return nil, errDamagedKeePass
	}
	recycleBinID := ""
	if meta := file.child("Meta"); meta != nil && !strings.EqualFold(meta.childText("RecycleBinEnabled"), "False") {
		recycleBinID = strings.TrimSpace(meta.childText("RecycleBinUUID"))
	}
	result := &Result{Items: []item.Item{}, Skipped: []SkippedEntry{}}
	convertKeePassGroup(result, topGroup, nil, recycleBinID, false)
	return result, nil
}

// convertKeePassGroup imports a group's entries with the path of groups below the top one as a tag, as other
// importers keep folders, and then its subgroups.
func convertKeePassGroup(result *Result, group *keePassNode, path []string, recycleBinID string, isInRecycleBin bool) {
	if recycleBinID != "" && strings.TrimSpace(group.childText("UUID")) == recycleBinID {
		isInRecycleBin = true
	}
	for _, child := range group.children {
		switch child.name {
		case "Entry":
			if isInRecycleBin {
				result.Skipped = append(result.Skipped, SkippedEntry{Title: describeEntry(readKeePassStrings(child)["Title"].text), Reason: "in the KeePass recycle bin"})
				continue
			}
			convertKeePassEntry(result, child, path)
		case "Group":
			convertKeePassGroup(result, child, append(append([]string{}, path...), strings.TrimSpace(child.childText("Name"))), recycleBinID, isInRecycleBin)
		}
	}
}

type keePassValue struct {
	text        string
	isProtected bool
}

// readKeePassStrings returns an entry's String values by key, and their keys in the order of the file.
func readKeePassStrings(entry *keePassNode) map[string]keePassValue {
	values := map[string]keePassValue{}
	for _, field := range entry.all("String") {
		value := field.child("Value")
		if value == nil {
			continue
		}
		key := field.childText("Key")
		if _, isSeen := values[key]; !isSeen {
			values[key] = keePassValue{text: value.text, isProtected: value.isProtected}
		}
	}
	return values
}

var keePassStandardKeys = map[string]bool{"Title": true, "UserName": true, "Password": true, "URL": true, "Notes": true}

// keePassTOTPKeys are the fields that hold a one-time password's settings in KeePass 2.47+ (TimeOtp-*) and in older
// KeePassXC (TOTP Seed and TOTP Settings); KeePassXC now writes one otpauth:// link in "otp".
var keePassTOTPKeys = map[string]bool{
	"otp": true, "TimeOtp-Secret-Base32": true, "TimeOtp-Secret": true, "TimeOtp-Secret-Hex": true, "TimeOtp-Secret-Base64": true,
	"TimeOtp-Length": true, "TimeOtp-Period": true, "TimeOtp-Algorithm": true, "TOTP Seed": true, "TOTP Settings": true,
}

const keePassPasskeyPrefix = "KPEX_PASSKEY_"

func convertKeePassEntry(result *Result, entry *keePassNode, path []string) {
	values := readKeePassStrings(entry)
	vaultItem := item.Item{
		Overview: item.Overview{Title: values["Title"].text, Username: values["UserName"].text, URLs: []string{values["URL"].text}},
		Details:  item.Details{Password: values["Password"].text, Notes: values["Notes"].text},
	}
	if groupPath := strings.Trim(strings.Join(path, "/"), "/"); groupPath != "" {
		vaultItem.Overview.Tags = append(vaultItem.Overview.Tags, groupPath)
	}
	for _, tag := range strings.FieldsFunc(entry.childText("Tags"), func(character rune) bool { return character == ';' || character == ',' }) {
		vaultItem.Overview.Tags = append(vaultItem.Overview.Tags, strings.TrimSpace(tag))
	}
	omissions := []string{}
	oneTimePassword, isTOTPRead := buildKeePassOneTimePassword(values)
	if oneTimePassword != "" {
		addOneTimePassword(&vaultItem, "One-time password", oneTimePassword)
	}
	hasPasskey := false
	for _, field := range entry.all("String") {
		key := field.childText("Key")
		value, isFound := values[key]
		if !isFound || keePassStandardKeys[key] || (isTOTPRead && keePassTOTPKeys[key]) {
			continue
		}
		delete(values, key)
		switch {
		case strings.HasPrefix(key, keePassPasskeyPrefix):
			hasPasskey = true
		case strings.HasPrefix(key, "KP2A_URL"):
			vaultItem.Overview.URLs = append(vaultItem.Overview.URLs, value.text)
		default:
			vaultItem.Details.Fields = append(vaultItem.Details.Fields, item.Field{Name: key, Value: value.text, Concealed: value.isProtected || keePassTOTPKeys[key] || isSecretFieldName(key)})
		}
	}
	if hasPasskey {
		omissions = append(omissions, "its KeePassXC passkey was not imported; keep using it in KeePassXC")
	}
	if times := entry.child("Times"); times != nil && strings.EqualFold(times.childText("Expires"), "True") {
		if expiry := readKeePassTime(times.childText("ExpiryTime")); !expiry.IsZero() {
			vaultItem.Details.Fields = append(vaultItem.Details.Fields, item.Field{Name: "Expires", Value: expiry.UTC().Format("2006-01-02")})
		}
	}
	for _, previous := range entry.child("History").all("Entry") {
		replacedAt := readKeePassTime(previous.child("Times").childText("LastModificationTime"))
		addPreviousPassword(&vaultItem, readKeePassStrings(previous)["Password"].text, replacedAt)
	}
	for _, attachment := range entry.all("Binary") {
		omissions = append(omissions, describeAttachment(attachment.childText("Key")))
	}
	if !finishItem(&vaultItem) {
		return
	}
	removeRepeatedFields(&vaultItem)
	result.Items = append(result.Items, vaultItem)
	for _, omission := range omissions {
		result.Skipped = append(result.Skipped, SkippedEntry{Title: vaultItem.Overview.Title, Reason: omission})
	}
}

// removeRepeatedFields drops a previous password listed twice, as KeePass keeps a history entry for every change.
func removeRepeatedFields(vaultItem *item.Item) {
	seen := map[string]bool{}
	fields := vaultItem.Details.Fields[:0]
	for _, field := range vaultItem.Details.Fields {
		if strings.HasPrefix(field.Name, "Previous password") {
			if seen[field.Value] {
				continue
			}
			seen[field.Value] = true
		}
		fields = append(fields, field)
	}
	if len(fields) == 0 {
		fields = nil
	}
	vaultItem.Details.Fields = fields
}

// buildKeePassOneTimePassword returns the entry's one-time password as an otpauth:// link or secret, and whether the
// fields it came from were read; when they were not, they stay custom fields.
func buildKeePassOneTimePassword(values map[string]keePassValue) (string, bool) {
	if otp := strings.TrimSpace(values["otp"].text); otp != "" {
		if _, err := totp.Normalize(otp); err == nil {
			return otp, true
		}
		return "", false
	}
	if secret := strings.TrimSpace(values["TimeOtp-Secret-Base32"].text); secret != "" {
		link := buildOTPAuthLink(secret, values["TimeOtp-Length"].text, values["TimeOtp-Period"].text, values["TimeOtp-Algorithm"].text)
		if _, err := totp.Normalize(link); err == nil {
			return link, true
		}
		return "", false
	}
	if seed := strings.TrimSpace(values["TOTP Seed"].text); seed != "" {
		// "TOTP Settings" is "<period>;<digits>", or "<period>;S" for Steam codes, which Hisar cannot generate.
		period, digits, _ := strings.Cut(values["TOTP Settings"].text, ";")
		link := buildOTPAuthLink(seed, digits, period, "")
		if _, err := totp.Normalize(link); err == nil {
			return link, true
		}
	}
	return "", false
}

// buildOTPAuthLink writes an otpauth:// link from KeePass's separate settings; KeePass names the algorithm
// "HMAC-SHA-256".
func buildOTPAuthLink(secret, digits, period, algorithm string) string {
	query := url.Values{"secret": {strings.ReplaceAll(secret, " ", "")}}
	if digits = strings.TrimSpace(digits); digits != "" {
		query.Set("digits", digits)
	}
	if period = strings.TrimSpace(period); period != "" {
		query.Set("period", period)
	}
	if algorithm = strings.ToUpper(strings.NewReplacer("HMAC-", "", "-", "").Replace(strings.TrimSpace(algorithm))); algorithm != "" {
		query.Set("algorithm", algorithm)
	}
	return "otpauth://totp/?" + query.Encode()
}

// readKeePassTime reads KDBX 4's base64 seconds since 0001-01-01 and KDBX 3.1's ISO 8601 times.
func readKeePassTime(text string) time.Time {
	text = strings.TrimSpace(text)
	if text == "" {
		return time.Time{}
	}
	if parsed, err := time.Parse(time.RFC3339, text); err == nil {
		return parsed
	}
	if decoded, err := base64.StdEncoding.DecodeString(text); err == nil && len(decoded) == 8 {
		seconds := int64(binary.LittleEndian.Uint64(decoded))
		const unixFromYearOne = 62135596800
		return time.Unix(seconds-unixFromYearOne, 0).UTC()
	}
	return time.Time{}
}

// keePassGroupPath turns KeePassXC CSV's "Root/Work/Servers" into "Work/Servers": the first part is the database's
// top group.
func keePassGroupPath(text string) string {
	_, rest, isFound := strings.Cut(strings.TrimSpace(text), "/")
	if !isFound {
		return ""
	}
	return rest
}
