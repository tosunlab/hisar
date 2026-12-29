package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/tryhisar/hisar/core/breach"
	"github.com/tryhisar/hisar/core/cliprotocol"
	"github.com/tryhisar/hisar/core/watchtower"
)

var errBreachCheckOffInApp = errors.New("the Hisar app does not check for breached passwords; turn on Check for breached passwords in Hisar's Settings → Security, or run hisar --standalone audit --breaches")

// runAudit prints the password health of every vault: breached, reused and weak passwords, and expired or expiring
// cards and API credentials. It names items and never prints a password.
func runAudit(ctx context.Context, access backend, flags *flag.FlagSet, args []string) error {
	isJSON := flags.Bool("json", false, "print the report as JSON")
	isBreachCheck := flags.Bool("breaches", false, "also check passwords against known breaches: sends the first 5 characters of each password's SHA-1 hash to haveibeenpwned.com")
	positionals, err := parse(flags, args)
	if err != nil {
		return err
	}
	if len(positionals) != 0 {
		return errUsage
	}
	report, err := access.audit(ctx, *isBreachCheck)
	if err != nil {
		return err
	}
	if *isJSON {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(report)
	}
	return writeAuditReport(os.Stdout, report)
}

// writeAuditReport lists the items with findings, most urgent first, then the breach check's state.
func writeAuditReport(output io.Writer, report watchtower.Report) error {
	writer := newTableWriter(output)
	if len(report.Items) == 0 {
		fmt.Fprintf(writer, "No problems found in %d %s.\n", report.ItemCount, pluralize(report.ItemCount, "item", "items"))
	} else {
		fmt.Fprintln(writer, "ITEM\tVAULT\tPROBLEM\tDETAIL")
		for _, itemReport := range report.Items {
			for _, finding := range itemReport.Findings {
				fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", itemReport.Title, itemReport.VaultName, finding.Kind, describeFinding(finding))
			}
		}
	}
	if err := writer.Flush(); err != nil {
		return err
	}
	summary := report.Summary
	fmt.Fprintf(output, "\n%d breached, %d reused, %d weak, %d expired, %d expiring soon; %d %s checked.\n",
		summary.Breached, summary.Reused, summary.Weak, summary.Expired, summary.Expiring, report.ItemCount, pluralize(report.ItemCount, "item", "items"))
	switch report.BreachCheck {
	case watchtower.BreachCheckOff:
		fmt.Fprintln(output, "Breached passwords were not checked.")
	case watchtower.BreachCheckFailed:
		fmt.Fprintln(output, report.BreachCheckError)
	}
	if report.UnreadableItemCount > 0 {
		fmt.Fprintf(output, "%d unreadable %s could not be checked.\n", report.UnreadableItemCount, pluralize(report.UnreadableItemCount, "item", "items"))
	}
	return nil
}

// describeFinding is the detail column: the finding's sentence, with the other items of a reused password.
func describeFinding(finding watchtower.Finding) string {
	if finding.Kind != watchtower.KindReused {
		return finding.Message
	}
	titles := make([]string, 0, len(finding.SharedWith))
	for _, other := range finding.SharedWith {
		titles = append(titles, fmt.Sprintf("%s (%s)", other.Title, other.VaultName))
	}
	return "also used by " + strings.Join(titles, ", ")
}

func pluralize(count int, one, many string) string {
	if count == 1 {
		return one
	}
	return many
}

// audit asks the app, which checks breaches only when its own setting allows it.
func (access appBackend) audit(ctx context.Context, isBreachCheck bool) (watchtower.Report, error) {
	if !access.client.hello.HasFeature(cliprotocol.FeatureAudit) {
		return watchtower.Report{}, errors.New("this version of the Hisar app cannot check password health; update the Hisar app, or run hisar with --standalone")
	}
	var result cliprotocol.AuditResult
	if err := access.client.call(ctx, cliprotocol.Request{Type: cliprotocol.TypeAudit}, &result); err != nil {
		return watchtower.Report{}, err
	}
	if isBreachCheck && result.Report.BreachCheck == watchtower.BreachCheckOff {
		return watchtower.Report{}, errBreachCheckOffInApp
	}
	return result.Report, nil
}

// audit reads every vault on its own; --breaches is the opt-in to the breach check for this run.
func (access *standaloneBackend) audit(ctx context.Context, isBreachCheck bool) (watchtower.Report, error) {
	vaults, err := access.listVaults(ctx)
	if err != nil {
		return watchtower.Report{}, err
	}
	entries := []watchtower.Entry{}
	for _, vault := range vaults {
		items, err := access.listItems(ctx, vault.ID)
		if err != nil {
			return watchtower.Report{}, err
		}
		for index := range items {
			entries = append(entries, watchtower.Entry{VaultID: vault.ID, VaultName: vault.Name, Item: &items[index]})
		}
	}
	options := watchtower.Options{Now: time.Now()}
	if isBreachCheck {
		options.Breaches = breach.NewClient(nil)
	}
	return watchtower.Analyze(ctx, entries, options), nil
}
