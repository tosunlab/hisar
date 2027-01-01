package importer

import (
	"reflect"
	"testing"

	"github.com/tryhisar/hisar/core/item"
)

var dashlaneFiles = []string{"credentials.csv", "securenotes.csv", "payments.csv", "ids.csv", "personalInfo.csv"}

// buildDashlaneExport zips testdata/dashlane the way Dashlane saves its CSV export.
func buildDashlaneExport(t *testing.T) []byte {
	t.Helper()
	files := [][2]string{}
	for _, name := range dashlaneFiles {
		files = append(files, [2]string{name, string(readFixture(t, "dashlane/"+name, testKeySet{}))})
	}
	return buildZipFile(t, files...)
}

func TestParseDashlaneExport(t *testing.T) {
	content := buildDashlaneExport(t)
	if format, err := DetectFormat("Dashlane export.zip", content); err != nil || format != FormatDashlaneCSV {
		t.Fatalf("format = %q %v", format, err)
	}
	result := parseFixture(t, "Dashlane export.zip", content, FormatAutomatic)
	wantTitles := []string{
		"github.com", "example.com", "Door codes", "Visa", "Savings", "Passport · Alice Example", "Driver's license · Alice Example",
		"Tax number · Alice Example", "Alice Example",
	}
	if titles := getTitles(result.Items); !reflect.DeepEqual(titles, wantTitles) {
		t.Errorf("titles = %q", titles)
	}
	checkSkipped(t, result, map[string]string{"Wallet": "crypto_wallet payment items are not supported"})

	gitHub := findTestItem(t, result, "github.com")
	want := item.Item{
		Overview: item.Overview{Title: "github.com", Category: item.CategoryLogin, Username: "alice", URLs: []string{"https://github.com"}, Tags: []string{"Business"}},
		Details: item.Details{Password: "gh-password", Notes: "Work account", OneTimePassword: "otpauth://totp/GitHub:alice?issuer=GitHub&secret=JBSWY3DPEHPK3PXP",
			Fields: []item.Field{{Name: "Username 2", Value: "alice@example.com"}}},
	}
	if !reflect.DeepEqual(gitHub.Overview, want.Overview) || !reflect.DeepEqual(gitHub.Details, want.Details) {
		t.Errorf("credential = %+v\nwant %+v", gitHub, want)
	}
	if example := findTestItem(t, result, "example.com"); example.Details.Password != "pass,word" {
		t.Errorf("example.com password = %q", example.Details.Password)
	}
	if note := findTestItem(t, result, "Door codes"); note.Overview.Category != item.CategorySecureNote || note.Details.Notes != "Front: 1357\nBack: 2468" {
		t.Errorf("note = %+v", note)
	}
	visa := findTestItem(t, result, "Visa")
	if card, others := item.ReadCard(&visa); card.Cardholder != "Alice Example" || card.Expiry != "03/27" || card.SecurityCode != "123" ||
		card.BillingAddress.Country != "US" || len(others) != 0 || visa.Details.Notes != "Travel card" {
		t.Errorf("card = %+v %+v", card, others)
	}
	savings := findTestItem(t, result, "Savings")
	if savings.Overview.Category != item.CategorySecureNote || !reflect.DeepEqual(savings.Details.Fields, []item.Field{
		{Name: "Type", Value: "Bank account"}, {Name: "Account holder", Value: "Alice Example"}, {Name: "Account number", Value: "000123456789", Concealed: true},
		{Name: "Routing number", Value: "021000021", Concealed: true}, {Name: "Bank", Value: "US-ALLY"}, {Name: "Country", Value: "US"},
	}) {
		t.Errorf("bank = %+v", savings.Details.Fields)
	}
	passport := findTestItem(t, result, "Passport · Alice Example")
	if identity, others := item.ReadIdentity(&passport); identity.PassportNumber != "X1234567" || identity.FullName() != "Alice Example" ||
		!reflect.DeepEqual(others, []item.Field{{Name: "Issue date", Value: "2022-01-30"}, {Name: "Expiry date", Value: "2032-01-30"}, {Name: "Place of issue", Value: "Springfield"}}) {
		t.Errorf("passport = %+v %+v", identity, others)
	}
	tax := findTestItem(t, result, "Tax number · Alice Example")
	if _, others := item.ReadIdentity(&tax); !reflect.DeepEqual(others, []item.Field{{Name: "Tax number", Value: "987654321", Concealed: true}}) {
		t.Errorf("tax number = %+v", others)
	}
	alice := findTestItem(t, result, "Alice Example")
	identity, others := item.ReadIdentity(&alice)
	if identity.Email != "alice@example.com" || identity.Phone != "+15550100" || identity.BirthDate != "1990-04-01" || identity.Address.Street != "1 Main Street" ||
		identity.Address.PostalCode != "12345" {
		t.Errorf("personal info = %+v", identity)
	}
	wantOthers := []item.Field{
		{Name: "Title", Value: "MS"}, {Name: "Place of birth", Value: "Springfield"}, {Name: "Login", Value: "alice"},
		{Name: "Recipient", Value: "Alice"}, {Name: "Building", Value: "1"}, {Name: "Apartment", Value: "2B"}, {Name: "Floor", Value: "2"},
		{Name: "Door code", Value: "9999", Concealed: true}, {Name: "Blog", Value: "https://alice.example.com"},
	}
	if !reflect.DeepEqual(others, wantOthers) {
		t.Errorf("personal info fields = %+v", others)
	}
}

// A single CSV file from the export is read by its header; credentials.csv is also detected on its own.
func TestParseDashlaneSingleFile(t *testing.T) {
	credentials := readFixture(t, "dashlane/credentials.csv", testKeySet{})
	if format, err := DetectFormat("credentials.csv", credentials); err != nil || format != FormatDashlaneCSV {
		t.Fatalf("format = %q %v", format, err)
	}
	if result := parseFixture(t, "credentials.csv", credentials, FormatAutomatic); len(result.Items) != 2 {
		t.Errorf("items = %d", len(result.Items))
	}
	if result := parseFixture(t, "ids.csv", readFixture(t, "dashlane/ids.csv", testKeySet{}), FormatDashlaneCSV); len(result.Items) != 3 {
		t.Errorf("ids = %d", len(result.Items))
	}
	if _, err := Parse("other.csv", []byte("a,b\n1,2\n"), FormatDashlaneCSV); err == nil {
		t.Error("a CSV file that is not from Dashlane was accepted")
	}
	if _, err := Parse("other.zip", buildZipFile(t, [2]string{"readme.txt", "x"}), FormatDashlaneCSV); err == nil {
		t.Error("a ZIP file that is not from Dashlane was accepted")
	}
	broken := buildZipFile(t, [2]string{"credentials.csv", "username,username2,username3,title,password\n\"unterminated"})
	if _, err := Parse("broken.zip", broken, FormatDashlaneCSV); err == nil {
		t.Error("a broken CSV file was accepted")
	}
}
