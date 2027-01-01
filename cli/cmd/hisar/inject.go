package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tryhisar/hisar/core/secretreference"
)

const (
	templateOpening = "{{"
	templateClosing = "}}"
)

// templatePart is literal text, or a secret reference to put in its place when reference is set.
type templatePart struct {
	text        string
	isReference bool
}

// injectTemplate is a parsed template: its parts in order, the different references in the order they first appear,
// and the lines each reference is on.
type injectTemplate struct {
	parts            []templatePart
	references       []string
	linesByReference map[string][]int
}

// parseTemplate finds every {{ hisar://vault/item/field }} in text; the whitespace inside the braces is optional. A {{
// whose content is not a reference stays as it is. A reference that does not parse, or a {{ hisar:// that is not closed
// with }} on its line, is an error naming its line.
func parseTemplate(text string) (injectTemplate, error) {
	parsed := injectTemplate{linesByReference: map[string][]int{}}
	var failures []error
	literalStart := 0
	line := 1
	lineCounted := 0
	countLine := func(position int) int {
		line += strings.Count(text[lineCounted:position], "\n")
		lineCounted = position
		return line
	}
	for searchFrom := 0; ; {
		offset := strings.Index(text[searchFrom:], templateOpening)
		if offset < 0 {
			break
		}
		opening := searchFrom + offset
		contentStart := opening + len(templateOpening)
		lineEnd := strings.IndexByte(text[contentStart:], '\n')
		if lineEnd < 0 {
			lineEnd = len(text)
		} else {
			lineEnd += contentStart
		}
		closingOffset := strings.Index(text[contentStart:lineEnd], templateClosing)
		if closingOffset < 0 {
			if secretreference.IsReference(strings.TrimSpace(text[contentStart:lineEnd])) {
				failures = append(failures, fmt.Errorf("line %d: the secret reference is not closed with }}", countLine(opening)))
			}
			searchFrom = opening + 1
			continue
		}
		closing := contentStart + closingOffset
		reference := strings.TrimSpace(text[contentStart:closing])
		if !secretreference.IsReference(reference) {
			searchFrom = opening + 1
			continue
		}
		referenceLine := countLine(opening)
		if _, err := secretreference.Parse(reference); err != nil {
			failures = append(failures, fmt.Errorf("line %d: %s: %w", referenceLine, reference, err))
		}
		if literalStart < opening {
			parsed.parts = append(parsed.parts, templatePart{text: text[literalStart:opening]})
		}
		parsed.parts = append(parsed.parts, templatePart{text: reference, isReference: true})
		if _, isListed := parsed.linesByReference[reference]; !isListed {
			parsed.references = append(parsed.references, reference)
		}
		parsed.linesByReference[reference] = append(parsed.linesByReference[reference], referenceLine)
		literalStart = closing + len(templateClosing)
		searchFrom = literalStart
	}
	if literalStart < len(text) {
		parsed.parts = append(parsed.parts, templatePart{text: text[literalStart:]})
	}
	if len(failures) > 0 {
		return injectTemplate{}, errors.Join(failures...)
	}
	return parsed, nil
}

// render puts each reference's value in its place; valueByReference must hold every reference of the template.
func (parsed injectTemplate) render(valueByReference map[string]string) []byte {
	var builder strings.Builder
	for _, part := range parsed.parts {
		if part.isReference {
			builder.WriteString(valueByReference[part.text])
		} else {
			builder.WriteString(part.text)
		}
	}
	return []byte(builder.String())
}

// lineAnnotatedError adds the template lines to the references a resolve error names, and keeps the error for errors.Is.
type lineAnnotatedError struct {
	message string
	err     error
}

func (annotated *lineAnnotatedError) Error() string { return annotated.message }
func (annotated *lineAnnotatedError) Unwrap() error { return annotated.err }

// annotateLines prefixes each line of err that starts with a template reference, as the app's and standalone resolve
// errors do ("hisar://…: reason"), with the template lines the reference is on.
func (parsed injectTemplate) annotateLines(err error) error {
	messageLines := strings.Split(err.Error(), "\n")
	isAnnotated := false
	for index, messageLine := range messageLines {
		for reference, lines := range parsed.linesByReference {
			if !strings.HasPrefix(messageLine, reference+": ") {
				continue
			}
			lineNumbers := make([]string, 0, len(lines))
			for _, line := range lines {
				lineNumbers = append(lineNumbers, strconv.Itoa(line))
			}
			label := "line "
			if len(lines) > 1 {
				label = "lines "
			}
			messageLines[index] = label + strings.Join(lineNumbers, ", ") + ": " + messageLine
			isAnnotated = true
			break
		}
	}
	if !isAnnotated {
		return err
	}
	return &lineAnnotatedError{message: strings.Join(messageLines, "\n"), err: err}
}

type injectOption struct {
	inputPath  string
	outputPath string
	isForced   bool
	isStdout   bool
}

func parseInjectOption(flags *flag.FlagSet, args []string) (injectOption, error) {
	var option injectOption
	flags.StringVar(&option.inputPath, "i", "", "read the template from this file instead of stdin")
	flags.StringVar(&option.outputPath, "o", "", "write the result to this file, readable only by you (0600)")
	flags.BoolVar(&option.isForced, "force", false, "replace the -o file if it exists")
	flags.BoolVar(&option.isStdout, "stdout", false, "print the result, secrets and all, on stdout instead of writing a file")
	positionals, err := parse(flags, args)
	if err != nil {
		return option, err
	}
	switch {
	case len(positionals) > 0:
		return option, errUsage
	case option.isStdout && option.outputPath != "":
		return option, errors.New("-o and --stdout both name where the result goes; give one")
	case option.isStdout && option.isForced:
		return option, errors.New("--force replaces the -o file; it does nothing with --stdout")
	case !option.isStdout && option.outputPath == "":
		return option, errors.New("name the file to write with -o; the result holds secrets, so hisar inject prints it only with --stdout")
	}
	return option, nil
}

func runInject(ctx context.Context, flags *flag.FlagSet, args []string) error {
	option, err := parseInjectOption(flags, args)
	if err != nil {
		return err
	}
	return injectSecrets(ctx, option, resolveReferences, os.Stdout)
}

// injectSecrets renders the template into the -o file, or stdout with --stdout. It checks the template and where the
// result goes before it asks for any secret, so a typo or a file in the way never opens an approval. The references are
// resolved in one request without a command line: the app treats it as revealing the secrets, as for hisar read, because
// whoever can read the result sees them.
func injectSecrets(ctx context.Context, option injectOption, resolve referenceResolver, stdout io.Writer) error {
	var template []byte
	var err error
	if option.inputPath == "" {
		template, err = io.ReadAll(stdinReader)
	} else {
		template, err = os.ReadFile(option.inputPath)
	}
	if err != nil {
		return fmt.Errorf("could not read the template: %w", err)
	}
	parsed, err := parseTemplate(string(template))
	if err != nil {
		return err
	}
	if !option.isStdout {
		if err := checkInjectOutput(option); err != nil {
			return err
		}
	}

	valueByReference := map[string]string{}
	if len(parsed.references) == 0 {
		fmt.Fprintln(standardError(), "hisar: the template has no secret references")
	} else {
		if len(parsed.references) > 1 {
			if session, isInside, err := findOwnHarness(); err == nil && isInside {
				return fmt.Errorf("inside %s, hisar inject reveals one secret reference at a time, as hisar read does; this template has %d. Give secrets to a command with hisar run instead", session.Harness.Name, len(parsed.references))
			}
		}
		values, err := resolve(ctx, parsed.references, nil)
		if option.inputPath == "" && errors.Is(err, io.EOF) {
			// Standalone, the master password is read from stdin when it is not a terminal, and the template took all of it.
			return errors.New("the template on stdin leaves no master password to read; without the Hisar app, give the template with -i and the password on stdin")
		}
		if err != nil {
			return parsed.annotateLines(err)
		}
		for index, reference := range parsed.references {
			valueByReference[reference] = values[index]
		}
	}
	output := parsed.render(valueByReference)
	if option.isStdout {
		_, err = stdout.Write(output)
		return err
	}
	return writeFileAtomically(option.outputPath, output, option.isForced)
}

// checkInjectOutput refuses, before any secret is asked for, an -o file that exists without --force, the template file
// itself, and a directory that is not there.
func checkInjectOutput(option injectOption) error {
	existing, err := os.Lstat(option.outputPath)
	switch {
	case err == nil && !option.isForced:
		return fmt.Errorf("%s already exists; pass --force to replace it", option.outputPath)
	case err == nil && existing.IsDir():
		return fmt.Errorf("%s is a directory", option.outputPath)
	case err == nil && option.inputPath != "":
		if template, err := os.Stat(option.inputPath); err == nil && os.SameFile(existing, template) {
			return errors.New("-o names the template itself; write the result to another file")
		}
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return err
	}
	directory := filepath.Dir(option.outputPath)
	if info, err := os.Stat(directory); err != nil {
		return fmt.Errorf("could not write %s: %w", option.outputPath, err)
	} else if !info.IsDir() {
		return fmt.Errorf("could not write %s: %s is not a directory", option.outputPath, directory)
	}
	return nil
}

func refuseExistingInjectOutput(path string) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("%s already exists; pass --force to replace it", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// writeFileAtomically writes content to a temporary file readable only by the user in path's directory, then moves it to
// path, so path never holds a partial result. Without isReplaced it never replaces a file that exists: a hard link
// creates path only if it is free, and a file system without hard links gets a check right before the rename instead.
func writeFileAtomically(path string, content []byte, isReplaced bool) error {
	directory, name := filepath.Split(path)
	if directory == "" {
		directory = "."
	}
	file, err := os.CreateTemp(directory, "."+name+".hisar-*")
	if err != nil {
		return fmt.Errorf("could not create a file beside %s: %w", path, err)
	}
	temporaryPath := file.Name()
	defer os.Remove(temporaryPath)
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return fmt.Errorf("could not write %s: %w", path, err)
	}
	_, err = file.Write(content)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("could not write %s: %w", path, err)
	}
	if isReplaced {
		if err := os.Rename(temporaryPath, path); err != nil {
			return fmt.Errorf("could not write %s: %w", path, err)
		}
		return nil
	}
	err = os.Link(temporaryPath, path)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, os.ErrExist):
		return fmt.Errorf("%s already exists; pass --force to replace it", path)
	}
	if err := refuseExistingInjectOutput(path); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("could not write %s: %w", path, err)
	}
	return nil
}
