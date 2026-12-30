//go:build integration

package store_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

var enumConstraints = map[string]string{
	"agencies_status_check":                       "store.AgencyStatus",
	"meetings_status_check":                       "store.MeetingStatus",
	"meeting_events_type_check":                   "store.EventType",
	"webhook_test_deliveries_event_type_check":    "store.EventType",
	"recordings_download_failure_check":           "store.DownloadFailureKind",
	"users_role_check":                            "store.Role",
	"users_plan_check":                            "store.Plan",
	"webhook_subscriptions_payload_version_check": "store.PayloadVersion",
	"webhook_subscriptions_status_check":          "store.WebhookStatus",
	"webhook_subscriptions_paused_reason_check":   "store.WebhookPausedReason",
	"webhook_subscriptions_format_v2_check":       "store.WebhookFormat",
	"agency_screenings_status_check":              "store.ScreeningStatus",
	"agency_screenings_verdict_check":             "screen.Verdict",
	"webhook_directed_prompt_runs_outcome_check":  "store.DirectedOutcome",
	"meeting_board_members_role_check":            "store.BoardRole",
}

var (
	enumCheck  = regexp.MustCompile(`^CHECK \(\(\w+ = (ANY \(ARRAY\[.*\]\)|'[^']*'::text)\)\)( NOT VALID)?$`)
	enumMember = regexp.MustCompile(`'([^']*)'::text`)
)

func goEnums(t *testing.T, dirs ...string) map[string][]string {
	t.Helper()
	enums := map[string][]string{}
	for _, dir := range dirs {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, decl := range file.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok || gen.Tok != token.CONST {
					continue
				}
				for _, spec := range gen.Specs {
					vs := spec.(*ast.ValueSpec)
					typ, ok := vs.Type.(*ast.Ident)
					if !ok || len(vs.Values) != len(vs.Names) {
						continue
					}
					for _, v := range vs.Values {
						lit, ok := v.(*ast.BasicLit)
						if !ok || lit.Kind != token.STRING {
							continue
						}
						value, err := strconv.Unquote(lit.Value)
						if err != nil {
							t.Fatal(err)
						}
						name := file.Name.Name + "." + typ.Name
						enums[name] = append(enums[name], value)
					}
				}
			}
		}
	}
	return enums
}

func TestGoEnumsMatchDatabaseCheckConstraints(t *testing.T) {
	pool := testdb.Pool(t)
	rows, err := pool.Query(t.Context(), `
SELECT conname, pg_get_constraintdef(oid)
FROM pg_constraint
WHERE contype = 'c' AND connamespace = 'public'::regnamespace AND conrelid::regclass::text NOT LIKE 'river\_%'`)
	if err != nil {
		t.Fatal(err)
	}
	inDB := map[string][]string{}
	for rows.Next() {
		var name, def string
		if err := rows.Scan(&name, &def); err != nil {
			t.Fatal(err)
		}
		if !enumCheck.MatchString(def) {
			continue
		}
		for _, m := range enumMember.FindAllStringSubmatch(def, -1) {
			inDB[name] = append(inDB[name], m[1])
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	inGo := goEnums(t, ".", "../screen")
	schemaIsNewerThanCode := os.Getenv(testdb.TemplateEnv) != ""
	for _, name := range slices.Sorted(maps.Keys(inDB)) {
		goType, ok := enumConstraints[name]
		if !ok {
			t.Errorf("enum constraint %s has no Go type; map it in enumConstraints", name)
			continue
		}
		db, goValues := slices.Sorted(slices.Values(inDB[name])), slices.Sorted(slices.Values(inGo[goType]))
		if schemaIsNewerThanCode {
			for _, value := range goValues {
				if !slices.Contains(db, value) {
					t.Errorf("%s no longer allows %q, which %s still uses", name, value, goType)
				}
			}
			continue
		}
		if !slices.Equal(db, goValues) {
			t.Errorf("%s allows %v, but %s has %v", name, db, goType, goValues)
		}
	}
	for name := range enumConstraints {
		if _, ok := inDB[name]; !ok {
			t.Errorf("enum constraint %s is mapped but not in the database", name)
		}
	}
}
