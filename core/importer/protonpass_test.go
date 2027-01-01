package importer

import (
	"archive/zip"
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/tryhisar/hisar/core/item"
)

// buildZipFile writes files (name, content pairs) into a ZIP, as the password managers save their exports.
func buildZipFile(t *testing.T, files ...[2]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, file := range files {
		fileWriter, err := writer.Create(file[0])
		if err != nil {
			t.Fatal(err)
		}
		fileWriter.Write([]byte(file[1]))
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestParseProtonPassExport(t *testing.T) {
	data := string(readFixture(t, "protonpass.json", testKeySet{}))
	for name, content := range map[string][]byte{
		"Proton Pass_export_2026-12-29.zip": buildZipFile(t, [2]string{"Proton Pass/data.json", data}),
		"data.json":                         []byte(data),
	} {
		t.Run(name, func(t *testing.T) {
			if format, err := DetectFormat(name, content); err != nil || format != FormatProtonPass {
				t.Fatalf("format = %q %v", format, err)
			}
			result := parseFixture(t, name, content, FormatAutomatic)
			checkProtonPassResult(t, result)
		})
	}
}

func checkProtonPassResult(t *testing.T, result *Result) {
	t.Helper()
	if titles := getTitles(result.Items); !reflect.DeepEqual(titles, []string{"GitHub", "Newsletter alias", "Visa", "Alice", "Door codes", "Office Wi-Fi"}) {
		t.Errorf("titles = %q", titles)
	}
	if len(result.Groups) != 2 || result.Groups[0].Name != "Proton Pass Personal" || len(result.Groups[0].Items) != 4 || result.Groups[1].Name != "Proton Pass Work" {
		t.Errorf("groups = %+v", result.Groups)
	}
	gitHub := findTestItem(t, result, "GitHub")
	want := item.Item{
		Overview: item.Overview{Title: "GitHub", Category: item.CategoryLogin, Username: "alice", URLs: []string{"https://github.com/", "https://gist.github.com/"}},
		Details: item.Details{
			Password: "gh-password", Notes: "Work account", OneTimePassword: "otpauth://totp/GitHub:alice?issuer=GitHub&secret=JBSWY3DPEHPK3PXP",
			Fields: []item.Field{
				{Name: "Email", Value: "alice@example.com"},
				{Name: "Recovery codes", Value: "1111-2222", Concealed: true},
				{Name: "Team", Value: "Platform"},
				{Name: "Backup code", Value: "otpauth://totp/GitHub:alice-backup?secret=GEZDGNBVGY3TQOJQ", Concealed: true},
			},
		},
	}
	if !reflect.DeepEqual(gitHub.Overview, want.Overview) || !reflect.DeepEqual(gitHub.Details, want.Details) || !gitHub.IsFavorite {
		t.Errorf("GitHub = %+v\nwant %+v", gitHub, want)
	}
	if alias := findTestItem(t, result, "Newsletter alias"); alias.Overview.Username != "news.quiet123@passmail.net" || alias.Overview.Category != item.CategoryLogin {
		t.Errorf("alias = %+v", alias.Overview)
	}
	visa := findTestItem(t, result, "Visa")
	if card, _ := item.ReadCard(&visa); card.Number != "4111 1111 1111 1111" || card.Expiry != "03/27" || card.SecurityCode != "123" || card.PIN != "4321" || card.Cardholder != "Alice Example" {
		t.Errorf("card = %+v", card)
	}
	alice := findTestItem(t, result, "Alice")
	identity, others := item.ReadIdentity(&alice)
	if identity.FullName() != "Alice Example" || identity.PassportNumber != "X1234567" || identity.NationalIDNumber != "123-45-6789" ||
		identity.Address.City != "Springfield" || identity.BirthDate != "1990-04-01" {
		t.Errorf("identity = %+v", identity)
	}
	if !reflect.DeepEqual(others, []item.Field{{Name: "Company", Value: "Example Corp"}, {Name: "Job title", Value: "Engineer"}, {Name: "Membership: Number", Value: "M-42"}}) {
		t.Errorf("identity fields = %+v", others)
	}
	if note := findTestItem(t, result, "Door codes"); note.Overview.Category != item.CategorySecureNote || note.Details.Notes != "Back door: 2468" {
		t.Errorf("note = %+v", note)
	}
	wifi := findTestItem(t, result, "Office Wi-Fi")
	if wifi.Overview.Category != item.CategorySecureNote || !reflect.DeepEqual(wifi.Details.Fields, []item.Field{
		{Name: "Type", Value: "Wi-Fi"}, {Name: "Network name", Value: "Example-Office"}, {Name: "Wi-Fi password", Value: "wifi-password", Concealed: true}, {Name: "Security", Value: "WPA2"},
	}) {
		t.Errorf("wifi = %+v", wifi.Details)
	}
	if len(result.Skipped) != 4 || result.Skipped[2].Reason != "it is a Proton Pass alias; Hisar keeps its address, and Proton keeps forwarding its email" || result.Skipped[3].Reason != "in Proton Pass's trash" {
		t.Errorf("skipped = %+v", result.Skipped)
	}
	reasons := []string{}
	for _, skipped := range result.Skipped {
		if skipped.Title == "GitHub" {
			reasons = append(reasons, skipped.Reason)
		}
	}
	if len(reasons) != 2 || !strings.Contains(reasons[0], "attached file") || !strings.Contains(reasons[1], "passkey") {
		t.Errorf("GitHub omissions = %q", reasons)
	}
}

func TestParseProtonPassRejectsEncryptedAndDamagedExports(t *testing.T) {
	pgp := "-----BEGIN PGP MESSAGE-----\n\nwy4ECQMI\n-----END PGP MESSAGE-----\n"
	for name, content := range map[string][]byte{
		"zip with data.pgp": buildZipFile(t, [2]string{"Proton Pass/data.pgp", pgp}),
		"armored file":      []byte(pgp),
	} {
		if _, err := Parse("export.pgp", content, FormatAutomatic); !errors.Is(err, ErrProtonPassEncrypted) {
			t.Errorf("%s: %v", name, err)
		}
	}
	data := string(readFixture(t, "protonpass.json", testKeySet{}))
	for name, content := range map[string][]byte{
		"truncated JSON":        buildZipFile(t, [2]string{"Proton Pass/data.json", data[:len(data)/2]}),
		"encrypted flag":        []byte(strings.Replace(data, `"encrypted": false`, `"encrypted": true`, 1)),
		"no data.json":          buildZipFile(t, [2]string{"Proton Pass/other.json", data}),
		"truncated ZIP":         buildZipFile(t, [2]string{"Proton Pass/data.json", data})[:200],
		"content of wrong type": []byte(strings.Replace(data, `"content": {}`, `"content": []`, 1)),
	} {
		result, err := Parse("export.zip", content, FormatProtonPass)
		if name == "content of wrong type" {
			if err != nil || len(result.Skipped) == 0 {
				t.Errorf("%s: %v %+v", name, err, result)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
