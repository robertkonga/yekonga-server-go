package helper

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The singular and plural rules as they were before the "ses" and "ss" rules.
var legacySingularRules = []struct {
	pattern *regexp.Regexp
	replace string
}{
	{regexp.MustCompile("ies$"), "y"},
	{regexp.MustCompile("ves$"), "f"},
	{regexp.MustCompile("eases$"), "ease"},
	{regexp.MustCompile("(s|sh|ch|x|z)es$"), "${1}"},
	{regexp.MustCompile("s$"), ""},
}

func legacySingularize(word string) string {
	for _, rule := range legacySingularRules {
		if rule.pattern.MatchString(word) {
			return rule.pattern.ReplaceAllString(word, rule.replace)
		}
	}
	return word
}

func legacyPluralize(word string) string {
	word = legacySingularize(word)

	for _, rule := range pluralRules {
		if rule.pattern.MatchString(word) {
			return rule.pattern.ReplaceAllString(word, rule.replace)
		}
	}
	return word
}

func TestSingularizeNamesThatUsedToBreak(t *testing.T) {
	for plural, singular := range map[string]string{
		"Courses":           "Course",
		"DisciplinaryCases": "DisciplinaryCase",
		"Expenses":          "Expense",
		"Licenses":          "License",
		"Purposes":          "Purpose",
		"Responses":         "Response",
		"Purchases":         "Purchase",
		"Databases":         "Database",
		"Warehouses":        "Warehouse",
		"Clauses":           "Clause",
		"Promises":          "Promise",
		"Releases":          "Release",
		"CustomerAddresses": "CustomerAddress",
		"Classes":           "Class",
		"Businesses":        "Business",
		"Processes":         "Process",
	} {
		if got := Singularize(plural); got != singular {
			t.Errorf("Singularize(%q) = %q, want %q", plural, got, singular)
		}

		// A model's name is singularized again where its types are built.
		if got := Singularize(singular); got != singular {
			t.Errorf("Singularize(%q) = %q, want it left as it is", singular, got)
		}

		if got := Pluralize(singular); got != plural {
			t.Errorf("Pluralize(%q) = %q, want %q", singular, got, plural)
		}
		if got := Pluralize(plural); got != plural {
			t.Errorf("Pluralize(%q) = %q, want it left as it is", plural, got)
		}
	}
}

// A name worked under the old rules when singularizing its singular left it
// alone. Every such name must be spelled as it was: its GraphQL types, its
// collection and its routes are made from these spellings.
//
// YEKONGA_TEST_NAMES_FILE names a file of more names to check, such as the
// collections of the applications built on the framework: one a line, the
// name last on the line.
func TestSingularizeKeepsNamesThatWorked(t *testing.T) {
	names := strings.Fields(`
		Users Tenants Profiles Orders Outlets Products Categories Activities Currencies
		Entities Policies Histories Entries Identities Agencies Amenities Availabilities
		Menus Kpis Roles Permissions Groups Settings Tokens Sessions Attempts Devices
		Invoices Prices Services Offices Notices Choices Voices Sources Resources Messages
		Images Pages Stages Packages Languages Badges Charges Exchanges Ranges Changes
		Branches Batches Matches Watches Boxes Taxes Indexes Prefixes Wishes Dishes
		Employees Attendees Committees Fees Leaves Shelves Lives Wives Knives
		Sales Rules Files Titles Modules Schedules Roles Articles Vehicles Samples
		Accounts Payments Refunds Wallets Ledgers Journals Budgets Assets Loans Pledges
		Events Tickets Venues Speakers Sponsors Programs Sessions Certificates Templates
		Members Memberships Subscriptions Plans Cards Contacts Companies Countries Cities
		Leases Releases Diseases Increases Decreases
		News Series Analysis Status Bonus Bus Gas Data Media Staff Person People
		User Order Outlet Category Activity Menu Invoice Branch Box Leave Lease Release
	`)

	if file := os.Getenv("YEKONGA_TEST_NAMES_FILE"); file != "" {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}

		count := 0
		for _, line := range strings.Split(string(content), "\n") {
			if fields := strings.Fields(line); len(fields) > 0 {
				names = append(names, fields[len(fields)-1])
				count++
			}
		}
		t.Logf("checking %d more names from %s", count, file)
	}

	checked := 0
	for _, name := range names {
		// The name as it is written, in its singular and plural, and as a
		// variable (camelCase), which is how relations and routes spell it.
		for _, form := range []string{name, legacySingularize(name), legacyPluralize(name), ToVariable(name), ToVariable(legacySingularize(name))} {
			was := legacySingularize(form)
			if legacySingularize(was) != was {
				continue // it did not work before
			}
			checked++

			if got := Singularize(form); got != was {
				t.Errorf("Singularize(%q) = %q, was %q", form, got, was)
			}
			if got, was := Pluralize(form), legacyPluralize(form); got != was {
				t.Errorf("Pluralize(%q) = %q, was %q", form, got, was)
			}
		}
	}

	if checked == 0 {
		t.Fatal("no name was checked")
	}
}
