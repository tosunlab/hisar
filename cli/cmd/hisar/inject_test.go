package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/tryhisar/hisar/core/cliprotocol"
	"github.com/tryhisar/hisar/core/crypt"
	"github.com/tryhisar/hisar/core/localstate"
)

const (
	githubPassword = "hisar://Personal/GitHub/password"
	githubToken    = "hisar://Personal/GitHub/API%20token"
)

func TestParseTemplateFindsReferences(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		text       string
		rendered   string
		references []string
	}{
		{"spaces", "password: {{ hisar://Personal/GitHub/password }}\n", "password: PW\n", []string{githubPassword}},
		{"no spaces", "password: {{hisar://Personal/GitHub/password}}", "password: PW", []string{githubPassword}},
		{"tabs and extra spaces", "{{\t  hisar://Personal/GitHub/password \t}}", "PW", []string{githubPassword}},
		{"repeated once in the request", "a={{ hisar://Personal/GitHub/password }} b={{hisar://Personal/GitHub/password}}", "a=PW b=PW", []string{githubPassword}},
		{"two references in order", "{{ hisar://Personal/GitHub/API%20token }}:{{ hisar://Personal/GitHub/password }}", "TOKEN:PW", []string{githubToken, githubPassword}},
		{"other templates stay", "name: {{ .Values.name }}\nhelm: {{ include \"x\" . }}\n{{ hisar://Personal/GitHub/password }}", "name: {{ .Values.name }}\nhelm: {{ include \"x\" . }}\nPW", []string{githubPassword}},
		{"a lone {{ stays", "{{ not closed\n}} {{", "{{ not closed\n}} {{", nil},
		{"an extra brace stays", "{{{ hisar://Personal/GitHub/password }}}", "{PW}", []string{githubPassword}},
		{"no references", "plain: text\n", "plain: text\n", nil},
		{"empty", "", "", nil},
		{"CRLF lines", "a: {{ hisar://Personal/GitHub/password }}\r\nb: c\r\n", "a: PW\r\nb: c\r\n", []string{githubPassword}},
	} {
		parsed, err := parseTemplate(testCase.text)
		if err != nil {
			t.Errorf("%s: %v", testCase.name, err)
			continue
		}
		if !slices.Equal(parsed.references, testCase.references) {
			t.Errorf("%s: references %q", testCase.name, parsed.references)
		}
		rendered := string(parsed.render(map[string]string{githubPassword: "PW", githubToken: "TOKEN"}))
		if rendered != testCase.rendered {
			t.Errorf("%s: rendered %q", testCase.name, rendered)
		}
	}
}

// TestParseTemplateNeverRescansValues: a value that itself holds {{ hisar://… }} is written as it is.
func TestParseTemplateNeverRescansValues(t *testing.T) {
	parsed, err := parseTemplate("{{ hisar://Personal/GitHub/password }}")
	if err != nil {
		t.Fatal(err)
	}
	if rendered := string(parsed.render(map[string]string{githubPassword: "{{ hisar://Personal/GitHub/API%20token }}"})); rendered != "{{ hisar://Personal/GitHub/API%20token }}" {
		t.Errorf("rendered %q", rendered)
	}
}

func TestParseTemplateNamesTheLinesOfBadReferences(t *testing.T) {
	text := "first: ok\nsecond: {{ hisar://Personal/GitHub }}\nthird: {{ hisar://Personal/GitHub/password }}\nfourth: {{ hisar://Personal/Unclosed/password\n{{ hisar://Bad/Encoding/%zz }}"
	_, err := parseTemplate(text)
	if err == nil {
		t.Fatal("a bad template parsed")
	}
	for _, expected := range []string{
		"line 2: hisar://Personal/GitHub: a secret reference has three parts",
		"line 4: the secret reference is not closed with }}",
		`line 5: hisar://Bad/Encoding/%zz: "%zz" is not a valid percent-encoding`,
	} {
		if !strings.Contains(err.Error(), expected) {
			t.Errorf("missing %q in:\n%v", expected, err)
		}
	}
	if strings.Contains(err.Error(), "line 3") {
		t.Errorf("a good reference was reported:\n%v", err)
	}
}

func TestAnnotateLinesNamesTheTemplateLines(t *testing.T) {
	parsed, err := parseTemplate("a: {{ hisar://Personal/Missing/password }}\nb: {{ hisar://Personal/GitHub/password }}\nc: {{ hisar://Personal/Missing/password }}\n")
	if err != nil {
		t.Fatal(err)
	}
	cause := cliprotocol.NewError(cliprotocol.ErrorNotFound, `hisar://Personal/Missing/password: no item in vault "Personal" is titled "Missing"`)
	annotated := parsed.annotateLines(cause)
	if annotated.Error() != `lines 1, 3: hisar://Personal/Missing/password: no item in vault "Personal" is titled "Missing"` {
		t.Errorf("annotated %q", annotated)
	}
	var responseError *cliprotocol.ResponseError
	if !errors.As(annotated, &responseError) || responseError.Code != cliprotocol.ErrorNotFound {
		t.Errorf("lost the cause: %v", annotated)
	}
	other := errors.New("the Hisar app is locked")
	if parsed.annotateLines(other) != other {
		t.Error("annotated an error that names no reference")
	}
}

func writeTemplate(t *testing.T, text string) (directory, templatePath string) {
	t.Helper()
	directory = t.TempDir()
	templatePath = filepath.Join(directory, "config.tmpl")
	if err := os.WriteFile(templatePath, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return directory, templatePath
}

// listFiles names the files in directory, so a test sees a temporary file left behind.
func listFiles(t *testing.T, directory string) []string {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestInjectThroughTheAppAsksOnceAndWritesAPrivateFile(t *testing.T) {
	app := startFakeApp(t)
	app.answer = answerSecretRequest
	directory, templatePath := writeTemplate(t, "user: alice\npassword: {{ hisar://Personal/GitHub/password }}\ntoken: {{hisar://Personal/GitHub/API%20token}}\nagain: {{ hisar://Personal/GitHub/password }}\nhelm: {{ .Values.x }}\n")
	outputPath := filepath.Join(directory, "config.yml")
	stdout, _, err := runCapturingOutput(t, false, "", "inject", "-i", templatePath, "-o", outputPath)
	if err != nil || stdout != "" {
		t.Fatalf("inject: %q, %v", stdout, err)
	}
	content, err := os.ReadFile(outputPath)
	if err != nil || string(content) != "user: alice\npassword: github-password\ntoken: token-value\nagain: github-password\nhelm: {{ .Values.x }}\n" {
		t.Errorf("output %q, %v", content, err)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(outputPath); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("mode %v, %v", info.Mode(), err)
		}
	}
	requests := app.findRequest(cliprotocol.TypeResolveSecret)
	if len(requests) != 1 || !slices.Equal(requests[0].References, []string{githubPassword, githubToken}) || len(requests[0].CommandLine) != 0 {
		t.Errorf("requests %+v", requests)
	}
	if files := listFiles(t, directory); !slices.Equal(files, []string{"config.tmpl", "config.yml"}) {
		t.Errorf("files %v", files)
	}
}

func TestInjectReadsTheTemplateFromStdin(t *testing.T) {
	app := startFakeApp(t)
	app.answer = answerSecretRequest
	outputPath := filepath.Join(t.TempDir(), ".env")
	if _, _, err := runCapturingOutput(t, false, "TOKEN={{ hisar://Personal/GitHub/API%20token }}\n", "inject", "-o", outputPath); err != nil {
		t.Fatal(err)
	}
	if content, _ := os.ReadFile(outputPath); string(content) != "TOKEN=token-value\n" {
		t.Errorf("output %q", content)
	}
}

func TestInjectRefusesToOverwriteWithoutForce(t *testing.T) {
	app := startFakeApp(t)
	app.answer = answerSecretRequest
	directory, templatePath := writeTemplate(t, "{{ hisar://Personal/GitHub/password }}")
	outputPath := filepath.Join(directory, "config.yml")
	os.WriteFile(outputPath, []byte("old"), 0o644)
	if _, _, err := runCapturingOutput(t, false, "", "inject", "-i", templatePath, "-o", outputPath); err == nil || !strings.Contains(err.Error(), "already exists; pass --force") {
		t.Errorf("overwrite: %v", err)
	}
	if content, _ := os.ReadFile(outputPath); string(content) != "old" {
		t.Errorf("the file changed: %q", content)
	}
	if len(app.listRequestTypes()) != 0 {
		t.Errorf("asked the app before refusing: %v", app.listRequestTypes())
	}

	if _, _, err := runCapturingOutput(t, false, "", "inject", "-i", templatePath, "-o", outputPath, "--force"); err != nil {
		t.Fatalf("--force: %v", err)
	}
	if content, _ := os.ReadFile(outputPath); string(content) != "github-password" {
		t.Errorf("--force wrote %q", content)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(outputPath); info.Mode().Perm() != 0o600 {
			t.Errorf("--force kept mode %v", info.Mode())
		}
	}
	if files := listFiles(t, directory); !slices.Equal(files, []string{"config.tmpl", "config.yml"}) {
		t.Errorf("files %v", files)
	}
}

func TestInjectChecksEverythingBeforeAsking(t *testing.T) {
	app := startFakeApp(t)
	app.answer = answerSecretRequest
	directory, templatePath := writeTemplate(t, "a: {{ hisar://Personal/GitHub/password }}\nb: {{ hisar://Personal/GitHub }}\n")
	_, goodTemplatePath := writeTemplate(t, "{{ hisar://Personal/GitHub/password }}")
	outputPath := filepath.Join(directory, "config.yml")
	for _, testCase := range []struct {
		name     string
		args     []string
		expected string
	}{
		{"a bad reference", []string{"-i", templatePath, "-o", outputPath}, "line 2: hisar://Personal/GitHub: a secret reference has three parts"},
		{"no output", []string{"-i", goodTemplatePath}, "name the file to write with -o"},
		{"both outputs", []string{"-i", goodTemplatePath, "-o", outputPath, "--stdout"}, "-o and --stdout"},
		{"force without a file", []string{"-i", goodTemplatePath, "--stdout", "--force"}, "--force replaces the -o file"},
		{"the template itself", []string{"-i", goodTemplatePath, "-o", goodTemplatePath, "--force"}, "-o names the template itself"},
		{"no directory", []string{"-i", goodTemplatePath, "-o", filepath.Join(directory, "missing", "config.yml")}, "could not write"},
		{"a directory", []string{"-i", goodTemplatePath, "-o", directory, "--force"}, "is a directory"},
		{"a missing template", []string{"-i", filepath.Join(directory, "missing.tmpl"), "-o", outputPath}, "could not read the template"},
		{"a positional", []string{"-o", outputPath, "config.tmpl"}, "usage"},
	} {
		if _, _, err := runCapturingOutput(t, false, "", append([]string{"inject"}, testCase.args...)...); err == nil || !strings.Contains(err.Error(), testCase.expected) {
			t.Errorf("%s: %v", testCase.name, err)
		}
	}
	if len(app.listRequestTypes()) != 0 {
		t.Errorf("asked the app: %v", app.listRequestTypes())
	}
	if _, err := os.Stat(outputPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("wrote the output: %v", err)
	}
	if content, _ := os.ReadFile(goodTemplatePath); string(content) != "{{ hisar://Personal/GitHub/password }}" {
		t.Errorf("the template changed: %q", content)
	}
}

func TestInjectWritesNothingWhenAReferenceIsNotFound(t *testing.T) {
	app := startFakeApp(t)
	app.answer = answerSecretRequest
	directory, templatePath := writeTemplate(t, "a: {{ hisar://Personal/GitHub/password }}\nb: {{ hisar://Personal/Missing/password }}\n")
	outputPath := filepath.Join(directory, "config.yml")
	_, _, err := runCapturingOutput(t, false, "", "inject", "-i", templatePath, "-o", outputPath)
	var responseError *cliprotocol.ResponseError
	if !errors.As(err, &responseError) || responseError.Code != cliprotocol.ErrorNotFound || !strings.HasPrefix(err.Error(), "line 2: hisar://Personal/Missing/password: no item") {
		t.Errorf("missing: %v", err)
	}
	if files := listFiles(t, directory); !slices.Equal(files, []string{"config.tmpl"}) {
		t.Errorf("files %v", files)
	}
}

func TestInjectPrintsOnlyWithStdout(t *testing.T) {
	app := startFakeApp(t)
	app.answer = answerSecretRequest
	_, templatePath := writeTemplate(t, "password={{ hisar://Personal/GitHub/password }}\n")
	stdout, _, err := runCapturingOutput(t, false, "", "inject", "-i", templatePath, "--stdout")
	if err != nil || stdout != "password=github-password\n" {
		t.Errorf("--stdout: %q, %v", stdout, err)
	}
}

func TestInjectWithoutReferencesAsksNothing(t *testing.T) {
	app := startFakeApp(t)
	app.answer = answerSecretRequest
	directory, templatePath := writeTemplate(t, "plain: {{ .Values.x }}\n")
	outputPath := filepath.Join(directory, "config.yml")
	_, stderr, err := runCapturingOutput(t, false, "", "inject", "-i", templatePath, "-o", outputPath)
	if err != nil || !strings.Contains(stderr, "no secret references") {
		t.Errorf("inject: %q, %v", stderr, err)
	}
	if content, _ := os.ReadFile(outputPath); string(content) != "plain: {{ .Values.x }}\n" {
		t.Errorf("output %q", content)
	}
	if len(app.listRequestTypes()) != 0 {
		t.Errorf("asked the app: %v", app.listRequestTypes())
	}
}

// TestInjectInsideAnAgentRevealsOneReference: an agent's hisar inject is a reveal, one reference per request as for
// hisar read; a template with more is refused before the app is asked.
func TestInjectInsideAnAgentRevealsOneReference(t *testing.T) {
	app := startFakeApp(t)
	app.answer = answerSecretRequest
	runInsideOmp(t)
	directory, templatePath := writeTemplate(t, "{{ hisar://Personal/GitHub/password }} {{ hisar://Personal/GitHub/API%20token }}")
	outputPath := filepath.Join(directory, "config.yml")
	if _, _, err := runCapturingOutput(t, false, "", "inject", "-i", templatePath, "-o", outputPath); err == nil || !strings.Contains(err.Error(), "inside omp, hisar inject reveals one secret reference at a time") {
		t.Errorf("two references: %v", err)
	}
	if len(app.listRequestTypes()) != 0 {
		t.Errorf("asked the app: %v", app.listRequestTypes())
	}
	_, singlePath := writeTemplate(t, "{{ hisar://Personal/GitHub/password }} {{ hisar://Personal/GitHub/password }}")
	if _, _, err := runCapturingOutput(t, false, "", "inject", "-i", singlePath, "-o", outputPath); err != nil {
		t.Fatalf("one reference: %v", err)
	}
	if content, _ := os.ReadFile(outputPath); string(content) != "github-password github-password" {
		t.Errorf("output %q", content)
	}
}

func TestWriteFileAtomicallyNeverReplacesWithoutForce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	os.WriteFile(path, []byte("raced"), 0o644)
	if err := writeFileAtomically(path, []byte("secret"), false); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("replaced a file that appeared after the check: %v", err)
	}
	if content, _ := os.ReadFile(path); string(content) != "raced" {
		t.Errorf("content %q", content)
	}
	if files := listFiles(t, filepath.Dir(path)); !slices.Equal(files, []string{"config.yml"}) {
		t.Errorf("files %v", files)
	}
}

// TestInjectSecretsLeavesTheOutputAloneWhenResolvingFails: the file is written only after every value is in.
func TestInjectSecretsLeavesTheOutputAloneWhenResolvingFails(t *testing.T) {
	directory, templatePath := writeTemplate(t, "{{ hisar://Personal/GitHub/password }}")
	outputPath := filepath.Join(directory, "config.yml")
	os.WriteFile(outputPath, []byte("old"), 0o600)
	denied := cliprotocol.NewError(cliprotocol.ErrorDenied, "Hisar denied the request")
	resolve := func(context.Context, []string, []string) ([]string, error) { return nil, denied }
	err := injectSecrets(context.Background(), injectOption{inputPath: templatePath, outputPath: outputPath, isForced: true}, resolve, os.Stdout)
	if !errors.Is(err, denied) {
		t.Errorf("err %v", err)
	}
	if content, _ := os.ReadFile(outputPath); string(content) != "old" {
		t.Errorf("content %q", content)
	}
	if files := listFiles(t, directory); !slices.Equal(files, []string{"config.tmpl", "config.yml"}) {
		t.Errorf("files %v", files)
	}
}

// useStandaloneAccount signs hisar in standalone to a server that is not there, so a command gets as far as the master
// password and the sign-in.
func useStandaloneAccount(t *testing.T) {
	t.Helper()
	statePath := filepath.Join(t.TempDir(), "state.json")
	t.Setenv("HISAR_STATE", statePath)
	state, err := localstate.Load(statePath)
	if err != nil {
		t.Fatal(err)
	}
	state.Server, state.Email, state.AccountID, state.Token = "http://127.0.0.1:1", "a@example.com", "ABC123", "token"
	if err := state.Save(); err != nil {
		t.Fatal(err)
	}
	secretKey, _ := crypt.GenerateSecretKey("ABC123")
	t.Setenv("HISAR_SECRET_KEY", secretKey.Encode())
}

// TestStandaloneInjectNeedsTheTemplateInAFile: standalone, stdin carries the master password, so a template there leaves
// none; hisar says so instead of failing on EOF, and writes nothing.
func TestStandaloneInjectNeedsTheTemplateInAFile(t *testing.T) {
	useStandaloneAccount(t)
	outputPath := filepath.Join(t.TempDir(), ".env")
	_, _, err := runCapturingOutput(t, true, "TOKEN={{ hisar://Personal/GitHub/API%20token }}\n", "inject", "-o", outputPath)
	if err == nil || !strings.Contains(err.Error(), "give the template with -i") {
		t.Errorf("stdin template standalone: %v", err)
	}
	if _, err := os.Stat(outputPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("wrote the output: %v", err)
	}
}

// TestStandaloneInjectReadsThePasswordFromStdin: with -i, stdin's first line is the master password, as for hisar read;
// the sign-in fails here, and nothing is written.
func TestStandaloneInjectReadsThePasswordFromStdin(t *testing.T) {
	useStandaloneAccount(t)
	directory, templatePath := writeTemplate(t, "{{ hisar://Personal/GitHub/password }}")
	outputPath := filepath.Join(directory, "config.yml")
	_, stderr, err := runCapturingOutput(t, true, "master password\n", "inject", "-i", templatePath, "-o", outputPath)
	if err == nil || errors.Is(err, io.EOF) || !strings.Contains(stderr, "Master password") {
		t.Errorf("standalone: %v, %q", err, stderr)
	}
	if files := listFiles(t, directory); !slices.Equal(files, []string{"config.tmpl"}) {
		t.Errorf("files %v", files)
	}
}
