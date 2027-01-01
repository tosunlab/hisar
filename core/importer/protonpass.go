package importer

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/totp"
)

// Proton Pass exports a ZIP with "Proton Pass/data.json" (or, encrypted with a PGP passphrase, data.pgp): one JSON
// document with every vault and its items. Hisar reads the unencrypted export.
const protonPassTrashed = 2

var (
	ErrProtonPassEncrypted     = errors.New("this Proton Pass export is encrypted with PGP, which Hisar does not read; export again from Proton Pass without encryption")
	errDamagedProtonPassExport = errors.New("this Proton Pass export is damaged; export it from Proton Pass again")
)

type protonPassExport struct {
	Version   string                     `json:"version"`
	Encrypted bool                       `json:"encrypted"`
	Vaults    map[string]protonPassVault `json:"vaults"`
}

type protonPassVault struct {
	Name  string           `json:"name"`
	Items []protonPassItem `json:"items"`
}

type protonPassItem struct {
	ItemID string `json:"itemId"`
	Data   struct {
		Metadata struct {
			Name string `json:"name"`
			Note string `json:"note"`
		} `json:"metadata"`
		ExtraFields []protonPassField `json:"extraFields"`
		Type        string            `json:"type"`
		Content     json.RawMessage   `json:"content"`
	} `json:"data"`
	State      int               `json:"state"`
	AliasEmail string            `json:"aliasEmail"`
	Pinned     bool              `json:"pinned"`
	Files      []json.RawMessage `json:"files"`
}

type protonPassField struct {
	FieldName string `json:"fieldName"`
	Type      string `json:"type"`
	Data      struct {
		Content   string `json:"content"`
		TOTPURI   string `json:"totpUri"`
		Timestamp any    `json:"timestamp"`
	} `json:"data"`
}

type protonPassSection struct {
	SectionName   string            `json:"sectionName"`
	SectionFields []protonPassField `json:"sectionFields"`
}

type protonPassContent struct {
	// login
	ItemEmail    string            `json:"itemEmail"`
	ItemUsername string            `json:"itemUsername"`
	Username     string            `json:"username"`
	Password     string            `json:"password"`
	URLs         []string          `json:"urls"`
	TOTPURI      string            `json:"totpUri"`
	Passkeys     []json.RawMessage `json:"passkeys"`
	// creditCard
	CardholderName     string `json:"cardholderName"`
	Number             string `json:"number"`
	VerificationNumber string `json:"verificationNumber"`
	ExpirationDate     string `json:"expirationDate"`
	PIN                string `json:"pin"`
	// sshKey
	PrivateKey string `json:"privateKey"`
	// wifi
	SSID     string `json:"ssid"`
	Security *int   `json:"security"`
	// custom, sshKey, wifi
	Sections []protonPassSection `json:"sections"`
	// identity
	FullName             string              `json:"fullName"`
	Email                string              `json:"email"`
	PhoneNumber          string              `json:"phoneNumber"`
	FirstName            string              `json:"firstName"`
	MiddleName           string              `json:"middleName"`
	LastName             string              `json:"lastName"`
	Birthdate            string              `json:"birthdate"`
	Gender               string              `json:"gender"`
	ExtraPersonalDetails []protonPassField   `json:"extraPersonalDetails"`
	Organization         string              `json:"organization"`
	StreetAddress        string              `json:"streetAddress"`
	ZipOrPostalCode      string              `json:"zipOrPostalCode"`
	City                 string              `json:"city"`
	StateOrProvince      string              `json:"stateOrProvince"`
	CountryOrRegion      string              `json:"countryOrRegion"`
	Floor                string              `json:"floor"`
	County               string              `json:"county"`
	ExtraAddressDetails  []protonPassField   `json:"extraAddressDetails"`
	SocialSecurityNumber string              `json:"socialSecurityNumber"`
	PassportNumber       string              `json:"passportNumber"`
	LicenseNumber        string              `json:"licenseNumber"`
	Website              string              `json:"website"`
	XHandle              string              `json:"xHandle"`
	SecondPhoneNumber    string              `json:"secondPhoneNumber"`
	LinkedIn             string              `json:"linkedin"`
	Reddit               string              `json:"reddit"`
	Facebook             string              `json:"facebook"`
	Yahoo                string              `json:"yahoo"`
	Instagram            string              `json:"instagram"`
	ExtraContactDetails  []protonPassField   `json:"extraContactDetails"`
	Company              string              `json:"company"`
	JobTitle             string              `json:"jobTitle"`
	PersonalWebsite      string              `json:"personalWebsite"`
	WorkPhoneNumber      string              `json:"workPhoneNumber"`
	WorkEmail            string              `json:"workEmail"`
	ExtraWorkDetails     []protonPassField   `json:"extraWorkDetails"`
	ExtraSections        []protonPassSection `json:"extraSections"`
}

var protonPassWifiSecurity = map[int]string{1: "WPA", 2: "WPA2", 3: "WPA3", 4: "WEP"}

// readProtonPassData returns data.json from the export ZIP, or the content itself when the user picked the JSON file.
func readProtonPassData(content []byte) ([]byte, error) {
	if !bytes.HasPrefix(content, []byte("PK\x03\x04")) {
		if bytes.HasPrefix(bytes.TrimSpace(content), []byte("-----BEGIN PGP MESSAGE-----")) {
			return nil, ErrProtonPassEncrypted
		}
		return bytes.Clone(content), nil
	}
	archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, errDamagedProtonPassExport
	}
	var dataFile *zip.File
	for _, file := range archive.File {
		switch path.Base(file.Name) {
		case "data.pgp":
			return nil, ErrProtonPassEncrypted
		case "data.json":
			if dataFile == nil {
				dataFile = file
			}
		}
	}
	if dataFile == nil {
		return nil, errors.New("this ZIP file is not a Proton Pass export; it has no data.json")
	}
	return readZipEntry(dataFile, errDamagedProtonPassExport)
}

func parseProtonPass(content []byte) (*Result, error) {
	data, err := readProtonPassData(content)
	if err != nil {
		return nil, err
	}
	defer clear(data)
	var export protonPassExport
	if err := json.Unmarshal(data, &export); err != nil {
		var syntaxError *json.SyntaxError
		if errors.As(err, &syntaxError) {
			return nil, fmt.Errorf("the Proton Pass export is not valid JSON near byte %d", syntaxError.Offset)
		}
		return nil, errDamagedProtonPassExport
	}
	if export.Encrypted {
		return nil, ErrProtonPassEncrypted
	}
	if export.Vaults == nil {
		return nil, errors.New("this file is not a Proton Pass export; it has no vaults")
	}
	result := &Result{Items: []item.Item{}, Skipped: []SkippedEntry{}}
	shareIDs := make([]string, 0, len(export.Vaults))
	for shareID := range export.Vaults {
		shareIDs = append(shareIDs, shareID)
	}
	// JSON objects have no order; vaults are listed by name so the preview is the same every time.
	slices.SortFunc(shareIDs, func(first, second string) int {
		if byName := strings.Compare(export.Vaults[first].Name, export.Vaults[second].Name); byName != 0 {
			return byName
		}
		return strings.Compare(first, second)
	})
	for _, shareID := range shareIDs {
		vault := export.Vaults[shareID]
		group := SourceGroup{ID: "proton-pass/" + shareID, Name: "Proton Pass " + describeEntry(vault.Name), IsPrivate: true}
		for _, entry := range vault.Items {
			title := entry.Data.Metadata.Name
			if entry.State == protonPassTrashed {
				result.Skipped = append(result.Skipped, SkippedEntry{Title: describeEntry(title), Reason: "in Proton Pass's trash"})
				continue
			}
			vaultItem, omissions, reason := convertProtonPassItem(entry, &result.Skipped)
			if reason != "" {
				result.Skipped = append(result.Skipped, SkippedEntry{Title: describeEntry(title), Reason: reason})
				continue
			}
			vaultItem.IsFavorite = entry.Pinned
			if finishItem(&vaultItem) {
				result.Items = append(result.Items, vaultItem)
				group.Items = append(group.Items, vaultItem)
				for _, omission := range omissions {
					result.Skipped = append(result.Skipped, SkippedEntry{Title: vaultItem.Overview.Title, Reason: omission})
				}
			}
		}
		result.Groups = append(result.Groups, group)
	}
	return result, nil
}

func convertProtonPassItem(entry protonPassItem, skipped *[]SkippedEntry) (item.Item, []string, string) {
	var content protonPassContent
	if len(entry.Data.Content) > 0 && string(entry.Data.Content) != "null" {
		if err := json.Unmarshal(entry.Data.Content, &content); err != nil {
			return item.Item{}, nil, "Proton Pass wrote this item in a way Hisar does not read"
		}
	}
	title, notes := entry.Data.Metadata.Name, entry.Data.Metadata.Note
	vaultItem := item.Item{Overview: item.Overview{Title: title}, Details: item.Details{Notes: notes}}
	omissions := []string{}
	if count := len(entry.Files); count > 0 {
		omissions = append(omissions, countProtonPass(count, "its attached file was not imported; attach it", "its %d attached files were not imported; attach them")+" to the item in Hisar")
	}
	switch entry.Data.Type {
	case "login":
		vaultItem.Overview.Username = getFirstNonEmpty(content.ItemUsername, content.Username, content.ItemEmail)
		if content.ItemEmail != "" && vaultItem.Overview.Username != content.ItemEmail {
			vaultItem.Details.Fields = append(vaultItem.Details.Fields, item.Field{Name: "Email", Value: content.ItemEmail})
		}
		vaultItem.Details.Password = content.Password
		vaultItem.Overview.URLs = content.URLs
		addOneTimePassword(&vaultItem, "One-time password", content.TOTPURI)
		if count := len(content.Passkeys); count > 0 {
			omissions = append(omissions, countProtonPass(count, "its passkey was", "its %d passkeys were")+" not imported; keep using passkeys in Proton Pass")
		}
	case "alias":
		// An alias is an email address Proton forwards; Hisar keeps it as a login with that address.
		vaultItem.Overview.Username = entry.AliasEmail
		vaultItem.Details.Fields = append(vaultItem.Details.Fields, item.Field{Name: "Type", Value: "Proton Pass alias"})
		omissions = append(omissions, "it is a Proton Pass alias; Hisar keeps its address, and Proton keeps forwarding its email")
	case "note":
		vaultItem.Overview.Category = item.CategorySecureNote
	case "creditCard":
		vaultItem.Overview.Category = item.CategoryCreditCard
		card := item.Card{Cardholder: content.CardholderName, Number: content.Number, SecurityCode: content.VerificationNumber, PIN: content.PIN, Expiry: convertProtonPassExpiry(content.ExpirationDate)}
		item.WriteCard(&vaultItem, card, convertProtonPassFields(entry.Data.ExtraFields, "", &vaultItem))
		return vaultItem, omissions, ""
	case "identity":
		convertProtonPassIdentity(&vaultItem, content, entry.Data.ExtraFields)
		return vaultItem, omissions, ""
	case "sshKey":
		keyItem, reason := buildSSHKeyItem(title, content.PrivateKey, notes, skipped)
		if reason != "" {
			return item.Item{}, nil, reason
		}
		keyItem.Details.Fields = append(keyItem.Details.Fields, convertProtonPassSections(content.Sections, &keyItem)...)
		keyItem.Details.Fields = append(keyItem.Details.Fields, convertProtonPassFields(entry.Data.ExtraFields, "", &keyItem)...)
		return keyItem, omissions, ""
	case "wifi":
		vaultItem.Overview.Category = item.CategorySecureNote
		vaultItem.Details.Fields = append(vaultItem.Details.Fields,
			item.Field{Name: "Type", Value: "Wi-Fi"}, item.Field{Name: "Network name", Value: content.SSID},
			item.Field{Name: "Wi-Fi password", Value: content.Password, Concealed: true})
		if content.Security != nil {
			vaultItem.Details.Fields = append(vaultItem.Details.Fields, item.Field{Name: "Security", Value: protonPassWifiSecurity[*content.Security]})
		}
		vaultItem.Details.Fields = append(vaultItem.Details.Fields, convertProtonPassSections(content.Sections, &vaultItem)...)
	case "custom":
		vaultItem.Overview.Category = item.CategorySecureNote
		vaultItem.Details.Fields = append(vaultItem.Details.Fields, convertProtonPassSections(content.Sections, &vaultItem)...)
	default:
		return item.Item{}, nil, fmt.Sprintf("Proton Pass %s items are not supported in Hisar yet", describeEntry(entry.Data.Type))
	}
	vaultItem.Details.Fields = append(vaultItem.Details.Fields, convertProtonPassFields(entry.Data.ExtraFields, "", &vaultItem)...)
	return vaultItem, omissions, ""
}

// convertProtonPassExpiry turns Proton's "YYYY-MM" into "MM/YYYY"; anything else is kept for NormalizeCard.
func convertProtonPassExpiry(text string) string {
	year, month, isFound := strings.Cut(strings.TrimSpace(text), "-")
	if !isFound || len(year) != 4 || len(month) < 1 || len(month) > 2 {
		return text
	}
	if len(month) == 1 {
		month = "0" + month
	}
	return month + "/" + year
}

// convertProtonPassFields returns custom fields, hidden ones concealed; the first one-time password field becomes the
// item's one-time password.
func convertProtonPassFields(fields []protonPassField, prefix string, vaultItem *item.Item) []item.Field {
	converted := []item.Field{}
	for _, field := range fields {
		name := field.FieldName
		if prefix != "" {
			name = prefix + ": " + name
		}
		switch field.Type {
		case "totp":
			uri := getFirstNonEmpty(field.Data.TOTPURI, field.Data.Content)
			if vaultItem.Details.OneTimePassword == "" {
				if normalized, err := totp.Normalize(uri); err == nil {
					vaultItem.Details.OneTimePassword = normalized
					continue
				}
			}
			converted = append(converted, item.Field{Name: name, Value: uri, Concealed: true})
		case "timestamp":
			converted = append(converted, item.Field{Name: name, Value: strings.Trim(fmt.Sprint(field.Data.Timestamp), " ")})
		default:
			converted = append(converted, item.Field{Name: name, Value: field.Data.Content, Concealed: field.Type == "hidden"})
		}
	}
	return converted
}

func convertProtonPassSections(sections []protonPassSection, vaultItem *item.Item) []item.Field {
	fields := []item.Field{}
	for _, section := range sections {
		fields = append(fields, convertProtonPassFields(section.SectionFields, section.SectionName, vaultItem)...)
	}
	return fields
}

func convertProtonPassIdentity(vaultItem *item.Item, content protonPassContent, extraFields []protonPassField) {
	vaultItem.Overview.Category = item.CategoryIdentity
	identity := item.Identity{
		FirstName: content.FirstName, MiddleName: content.MiddleName, LastName: content.LastName, BirthDate: content.Birthdate,
		Email: content.Email, Phone: content.PhoneNumber,
		Address: item.Address{
			Street: content.StreetAddress, City: content.City, Region: content.StateOrProvince, PostalCode: content.ZipOrPostalCode,
			Country: content.CountryOrRegion,
		},
		PassportNumber: content.PassportNumber, DriversLicenseNumber: content.LicenseNumber, NationalIDNumber: content.SocialSecurityNumber,
	}
	if identity.FirstName == "" && identity.LastName == "" && content.FullName != "" {
		identity.FirstName, identity.LastName = splitFullName(content.FullName)
	}
	others := []item.Field{}
	if content.FullName != "" && content.FullName != identity.FullName() {
		others = append(others, item.Field{Name: "Full name", Value: content.FullName})
	}
	for _, named := range [][2]string{
		{"Gender", content.Gender}, {"Floor", content.Floor}, {"County", content.County}, {"Second phone", content.SecondPhoneNumber},
		{"Website", content.Website}, {"X", content.XHandle}, {"LinkedIn", content.LinkedIn}, {"Reddit", content.Reddit},
		{"Facebook", content.Facebook}, {"Yahoo", content.Yahoo}, {"Instagram", content.Instagram},
		{"Company", getFirstNonEmpty(content.Company, content.Organization)}, {"Job title", content.JobTitle},
		{"Personal website", content.PersonalWebsite}, {"Work phone", content.WorkPhoneNumber}, {"Work email", content.WorkEmail},
	} {
		others = append(others, item.Field{Name: named[0], Value: named[1]})
	}
	if content.Organization != "" && content.Company != "" && content.Organization != content.Company {
		others = append(others, item.Field{Name: "Organization", Value: content.Organization})
	}
	for _, extra := range [][]protonPassField{content.ExtraPersonalDetails, content.ExtraAddressDetails, content.ExtraContactDetails, content.ExtraWorkDetails} {
		others = append(others, convertProtonPassFields(extra, "", vaultItem)...)
	}
	others = append(others, convertProtonPassSections(content.ExtraSections, vaultItem)...)
	others = append(others, convertProtonPassFields(extraFields, "", vaultItem)...)
	item.WriteIdentity(vaultItem, identity, others)
}

// countProtonPass names one thing with one, and several with many, which has a %d for their count.
func countProtonPass(count int, one, many string) string {
	if count == 1 {
		return one
	}
	return fmt.Sprintf(many, count)
}
