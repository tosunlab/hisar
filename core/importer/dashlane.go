package importer

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/tryhisar/hisar/core/item"
)

// Dashlane's CSV export is a ZIP of one CSV file per kind of item, each with a header row. A single file from it, such as
// credentials.csv, is read alone; its header says which kind it is.
const (
	dashlaneCredentials = "credentials"
	dashlaneNotes       = "securenotes"
	dashlanePayments    = "payments"
	dashlaneIDs         = "ids"
	dashlanePersonal    = "personalinfo"
)

// dashlaneFileKinds names the files of the export by their lower-case names.
var dashlaneFileKinds = map[string]string{
	"credentials.csv": dashlaneCredentials, "securenotes.csv": dashlaneNotes, "payments.csv": dashlanePayments,
	"ids.csv": dashlaneIDs, "personalinfo.csv": dashlanePersonal,
}

// dashlaneFileOrder is the order the kinds are imported in, so the preview is the same however the ZIP is ordered.
var dashlaneFileOrder = []string{dashlaneCredentials, dashlaneNotes, dashlanePayments, dashlaneIDs, dashlanePersonal}

var errDamagedDashlaneExport = errors.New("this Dashlane export is damaged; export it from Dashlane again")

// dashlaneIDTypes names Dashlane's ID documents.
var dashlaneIDTypes = map[string]string{
	"card": "ID card", "passport": "Passport", "license": "Driver's license", "social_security": "Social security number", "tax_number": "Tax number",
}

// dashlaneRow is one row of a CSV file, by its column names.
type dashlaneRow map[string]string

func (row dashlaneRow) get(name string) string { return row[name] }

func parseDashlane(content []byte) (*Result, error) {
	files := map[string][]byte{}
	defer func() {
		for _, data := range files {
			clear(data)
		}
	}()
	if bytes.HasPrefix(content, []byte("PK\x03\x04")) {
		archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
		if err != nil {
			return nil, errDamagedDashlaneExport
		}
		for _, file := range archive.File {
			kind := dashlaneFileKinds[strings.ToLower(path.Base(file.Name))]
			if kind == "" || files[kind] != nil {
				continue
			}
			data, err := readZipEntry(file, errDamagedDashlaneExport)
			if err != nil {
				return nil, err
			}
			files[kind] = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
		}
		if len(files) == 0 {
			return nil, errors.New("this ZIP file is not a Dashlane export; it has no credentials.csv or the other files Dashlane exports")
		}
	} else {
		kind, err := detectDashlaneKind(content)
		if err != nil {
			return nil, err
		}
		files[kind] = bytes.Clone(content)
	}
	result := &Result{Items: []item.Item{}, Skipped: []SkippedEntry{}}
	for _, kind := range dashlaneFileOrder {
		data := files[kind]
		if data == nil {
			continue
		}
		rows, err := readDashlaneRows(data, kind)
		if err != nil {
			return nil, err
		}
		convertDashlaneRows(result, kind, rows)
	}
	return result, nil
}

// detectDashlaneKind reads the header of one Dashlane CSV file, as Bitwarden's importer does.
func detectDashlaneKind(content []byte) (string, error) {
	reader, err := createCSVReader(content)
	if err != nil {
		return "", err
	}
	header, err := reader.Read()
	if errors.Is(err, io.EOF) {
		return "", ErrEmptyFile
	}
	if err != nil {
		return "", convertCSVError(err)
	}
	columns := normalizeDashlaneHeader(header)
	switch {
	case slices.Contains(columns, "username") && slices.Contains(columns, "username2") && slices.Contains(columns, "password"):
		return dashlaneCredentials, nil
	case len(columns) > 1 && columns[0] == "type" && columns[1] == "account_name":
		return dashlanePayments, nil
	case len(columns) > 1 && columns[0] == "type" && columns[1] == "number":
		return dashlaneIDs, nil
	case len(columns) > 1 && columns[0] == "type" && columns[1] == "title":
		return dashlanePersonal, nil
	case len(columns) > 1 && columns[0] == "title" && columns[1] == "note":
		return dashlaneNotes, nil
	}
	return "", errors.New("this CSV file is not one Hisar reads from a Dashlane export; choose the ZIP file Dashlane saved")
}

func normalizeDashlaneHeader(header []string) []string {
	columns := make([]string, len(header))
	for index, name := range header {
		columns[index] = strings.ToLower(strings.TrimSpace(strings.Trim(name, "\ufeff")))
	}
	return columns
}

func readDashlaneRows(content []byte, kind string) ([]dashlaneRow, error) {
	reader, err := createCSVReader(content)
	if err != nil {
		return nil, err
	}
	header, err := reader.Read()
	if errors.Is(err, io.EOF) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s.csv: %w", kind, convertCSVError(err))
	}
	columns := normalizeDashlaneHeader(header)
	rows := []dashlaneRow{}
	for {
		values, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return rows, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%s.csv: %w", kind, convertCSVError(err))
		}
		row := dashlaneRow{}
		for index, value := range values {
			if index < len(columns) && columns[index] != "" {
				row[columns[index]] = value
			}
		}
		rows = append(rows, row)
	}
}

func convertDashlaneRows(result *Result, kind string, rows []dashlaneRow) {
	add := func(vaultItem item.Item) {
		if finishItem(&vaultItem) {
			result.Items = append(result.Items, vaultItem)
		}
	}
	switch kind {
	case dashlaneCredentials:
		for _, row := range rows {
			add(convertDashlaneCredential(row))
		}
	case dashlaneNotes:
		for _, row := range rows {
			vaultItem := item.Item{Overview: item.Overview{Title: row.get("title"), Category: item.CategorySecureNote}, Details: item.Details{Notes: row.get("note")}}
			if category := strings.TrimSpace(row.get("category")); category != "" {
				vaultItem.Overview.Tags = []string{category}
			}
			add(vaultItem)
		}
	case dashlanePayments:
		for _, row := range rows {
			vaultItem, reason := convertDashlanePayment(row)
			if reason != "" {
				result.Skipped = append(result.Skipped, SkippedEntry{Title: describeEntry(getFirstNonEmpty(row.get("name"), row.get("account_name"))), Reason: reason})
				continue
			}
			add(vaultItem)
		}
	case dashlaneIDs:
		for _, row := range rows {
			add(convertDashlaneID(row))
		}
	case dashlanePersonal:
		for _, vaultItem := range convertDashlanePersonalInfo(rows) {
			add(vaultItem)
		}
	}
}

func convertDashlaneCredential(row dashlaneRow) item.Item {
	vaultItem := item.Item{
		Overview: item.Overview{Title: row.get("title"), Username: row.get("username"), URLs: []string{row.get("url")}},
		Details:  item.Details{Password: row.get("password"), Notes: row.get("note")},
	}
	for index, column := range []string{"username2", "username3"} {
		vaultItem.Details.Fields = append(vaultItem.Details.Fields, item.Field{Name: fmt.Sprintf("Username %d", index+2), Value: row.get(column)})
	}
	if category := strings.TrimSpace(row.get("category")); category != "" {
		vaultItem.Overview.Tags = []string{category}
	}
	// Newer exports name the column otpUrl and write an otpauth:// link, older ones otpSecret with the bare secret.
	addOneTimePassword(&vaultItem, "One-time password", getFirstNonEmpty(row.get("otpurl"), row.get("otpsecret")))
	return vaultItem
}

func convertDashlanePayment(row dashlaneRow) (item.Item, string) {
	title := row.get("name")
	switch strings.ToLower(strings.TrimSpace(row.get("type"))) {
	case "credit_card", "payment_card":
		vaultItem := item.Item{Overview: item.Overview{Title: getFirstNonEmpty(title, row.get("account_name")), Category: item.CategoryCreditCard}, Details: item.Details{Notes: row.get("note")}}
		card := item.Card{Cardholder: row.get("account_name"), Number: row.get("cc_number"), SecurityCode: row.get("code"), BillingAddress: item.Address{Country: row.get("country")}}
		if month, year := strings.TrimSpace(row.get("expiration_month")), strings.TrimSpace(row.get("expiration_year")); month != "" && year != "" {
			if len(month) == 1 {
				month = "0" + month
			}
			card.Expiry = month + "/" + year
		}
		item.WriteCard(&vaultItem, card, []item.Field{{Name: "Issuing bank", Value: row.get("issuing_bank")}})
		return vaultItem, ""
	case "bank":
		vaultItem := item.Item{Overview: item.Overview{Title: getFirstNonEmpty(title, row.get("account_name")), Category: item.CategorySecureNote}, Details: item.Details{Notes: row.get("note")}}
		vaultItem.Details.Fields = []item.Field{
			{Name: "Type", Value: "Bank account"}, {Name: "Account holder", Value: row.get("account_holder")},
			{Name: "Account number", Value: row.get("account_number"), Concealed: true}, {Name: "Routing number", Value: row.get("routing_number"), Concealed: true},
			{Name: "Bank", Value: row.get("issuing_bank")}, {Name: "Country", Value: row.get("country")},
		}
		return vaultItem, ""
	}
	return item.Item{}, fmt.Sprintf("Dashlane %s payment items are not supported in Hisar yet", describeEntry(row.get("type")))
}

func convertDashlaneID(row dashlaneRow) item.Item {
	idType := strings.ToLower(strings.TrimSpace(row.get("type")))
	typeName := getFirstNonEmpty(dashlaneIDTypes[idType], row.get("type"))
	vaultItem := item.Item{Overview: item.Overview{Title: joinNonEmpty(" · ", typeName, row.get("name")), Category: item.CategoryIdentity}}
	identity := item.Identity{}
	identity.FirstName, identity.LastName = splitFullName(row.get("name"))
	others := []item.Field{}
	switch idType {
	case "passport":
		identity.PassportNumber = row.get("number")
	case "license":
		identity.DriversLicenseNumber = row.get("number")
	case "card", "social_security":
		identity.NationalIDNumber = row.get("number")
	default:
		others = append(others, item.Field{Name: getFirstNonEmpty(dashlaneIDTypes[idType], "Number"), Value: row.get("number"), Concealed: true})
	}
	others = append(others,
		item.Field{Name: "Issue date", Value: normalizeDashlaneDate(row.get("issue_date"))},
		item.Field{Name: "Expiry date", Value: normalizeDashlaneDate(row.get("expiration_date"))},
		item.Field{Name: "Place of issue", Value: row.get("place_of_issue")},
		item.Field{Name: "Issuing state", Value: row.get("state")})
	item.WriteIdentity(&vaultItem, identity, others)
	return vaultItem
}

// normalizeDashlaneDate pads Dashlane's "2022-1-30" to "2022-01-30".
func normalizeDashlaneDate(text string) string {
	parts := strings.Split(strings.TrimSpace(text), "-")
	if len(parts) != 3 || len(parts[0]) != 4 {
		return text
	}
	for index := 1; index < 3; index++ {
		if len(parts[index]) == 1 {
			parts[index] = "0" + parts[index]
		}
	}
	return strings.Join(parts, "-")
}

// convertDashlanePersonalInfo: personal info is one row per value (a name, an email, a phone number, an address, a
// website…). With one name, as most exports have, the values make one identity, the first email, phone and address in
// its own fields and the rest as custom fields. Otherwise each name is an identity, each address an address item and
// every other value a secure note.
func convertDashlanePersonalInfo(rows []dashlaneRow) []item.Item {
	nameCount := 0
	for _, row := range rows {
		if strings.EqualFold(strings.TrimSpace(row.get("type")), "name") {
			nameCount++
		}
	}
	if nameCount == 1 {
		return []item.Item{buildDashlaneIdentity(rows)}
	}
	items := []item.Item{}
	for _, row := range rows {
		switch strings.ToLower(strings.TrimSpace(row.get("type"))) {
		case "name":
			items = append(items, buildDashlaneIdentity([]dashlaneRow{row}))
		case "address":
			vaultItem := item.Item{Overview: item.Overview{Title: getFirstNonEmpty(row.get("item_name"), "Address"), Category: item.CategoryAddress}}
			item.WriteAddress(&vaultItem, readDashlaneAddress(row), readDashlaneAddressExtras(row))
			items = append(items, vaultItem)
		default:
			vaultItem := item.Item{Overview: item.Overview{Title: getFirstNonEmpty(row.get("item_name"), row.get("type")), Category: item.CategorySecureNote}}
			vaultItem.Details.Fields = readDashlaneValueFields(row)
			items = append(items, vaultItem)
		}
	}
	return items
}

func buildDashlaneIdentity(rows []dashlaneRow) item.Item {
	vaultItem := item.Item{Overview: item.Overview{Category: item.CategoryIdentity}}
	identity := item.Identity{}
	others := []item.Field{}
	isAddressSet := false
	for _, row := range rows {
		switch strings.ToLower(strings.TrimSpace(row.get("type"))) {
		case "name":
			identity.FirstName, identity.MiddleName, identity.LastName = row.get("first_name"), row.get("middle_name"), row.get("last_name")
			identity.BirthDate = row.get("date_of_birth")
			others = append(others, item.Field{Name: "Title", Value: row.get("title")}, item.Field{Name: "Place of birth", Value: row.get("place_of_birth")},
				item.Field{Name: "Login", Value: row.get("login")}, item.Field{Name: "Job title", Value: row.get("job_title")})
		case "email":
			if identity.Email == "" {
				identity.Email = row.get("email")
				continue
			}
			others = append(others, item.Field{Name: getFirstNonEmpty(row.get("item_name"), "Email"), Value: row.get("email")})
		case "number":
			if identity.Phone == "" {
				identity.Phone = row.get("phone_number")
				continue
			}
			others = append(others, item.Field{Name: getFirstNonEmpty(row.get("item_name"), "Phone"), Value: row.get("phone_number")})
		case "address":
			if !isAddressSet {
				isAddressSet = true
				identity.Address = readDashlaneAddress(row)
				others = append(others, readDashlaneAddressExtras(row)...)
				continue
			}
			others = append(others, item.Field{Name: getFirstNonEmpty(row.get("item_name"), "Address"), Value: joinNonEmpty(", ",
				row.get("address"), row.get("zip"), row.get("city"), row.get("state"), row.get("country"))})
		default:
			others = append(others, readDashlaneValueFields(row)...)
		}
	}
	vaultItem.Overview.Title = getFirstNonEmpty(identity.FullName(), "Personal info")
	item.WriteIdentity(&vaultItem, identity, others)
	return vaultItem
}

func readDashlaneAddress(row dashlaneRow) item.Address {
	return item.Address{Street: row.get("address"), City: row.get("city"), Region: row.get("state"), PostalCode: row.get("zip"), Country: row.get("country")}
}

func readDashlaneAddressExtras(row dashlaneRow) []item.Field {
	return []item.Field{
		{Name: "Recipient", Value: row.get("address_recipient")}, {Name: "Building", Value: row.get("address_building")},
		{Name: "Apartment", Value: row.get("address_apartment")}, {Name: "Floor", Value: row.get("address_floor")},
		{Name: "Door code", Value: row.get("address_door_code"), Concealed: true},
	}
}

// readDashlaneValueFields keeps a personal info row of another type, such as a website or a company, as fields.
func readDashlaneValueFields(row dashlaneRow) []item.Field {
	label := getFirstNonEmpty(row.get("item_name"), row.get("type"))
	fields := []item.Field{}
	for _, column := range []string{"url", "email", "phone_number", "job_title", "login"} {
		if value := row.get(column); value != "" {
			fields = append(fields, item.Field{Name: label, Value: value})
		}
	}
	return fields
}
