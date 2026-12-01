package cli

import (
	"bytes"
	jsonv1 "encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/modelspec-org/cli/pkg/modelspec"
)

// jsonCompatWriter records the full call as well as the bytes a writer accepted.
type jsonCompatWriter struct {
	short    bool
	err      error
	calls    []string
	accepted bytes.Buffer
}

func (w *jsonCompatWriter) Write(p []byte) (int, error) {
	w.calls = append(w.calls, string(p))
	n := len(p)
	if w.short {
		n /= 2
	}
	w.accepted.Write(p[:n])
	return n, w.err
}

func TestLintJSONLegacyCompatibility(t *testing.T) {
	special := "<script>&\u2028\u2029\xff"
	reports := []struct {
		name   string
		input  lintReport
		legacy lintReport
	}{
		{name: "empty", legacy: lintReport{Notes: []string{}, Findings: []modelspec.Finding{}}},
		{
			name: "findings",
			input: lintReport{
				Files: 2, Notes: []string{special}, Errors: 1, Warnings: 1,
				Findings: []modelspec.Finding{
					{File: special, Rule: "unknown-position", Severity: modelspec.SeverityError, Message: special},
					{File: "model", Line: 3, Rule: "rule", Severity: modelspec.SeverityWarning, Message: "warning"},
				},
			},
		},
	}
	reports[1].legacy = reports[1].input
	failure := errors.New("writer failed")
	for _, report := range reports {
		for _, mode := range []struct {
			name  string
			short bool
			err   error
		}{
			{name: "success"}, {name: "error", err: failure},
			{name: "partial error", short: true, err: failure}, {name: "short write", short: true},
		} {
			t.Run(report.name+"/"+mode.name, func(t *testing.T) {
				want := &jsonCompatWriter{short: mode.short, err: mode.err}
				enc := jsonv1.NewEncoder(want)
				enc.SetIndent("", "  ")
				wantErr := enc.Encode(report.legacy)
				got := &jsonCompatWriter{short: mode.short, err: mode.err}
				gotErr := writeReport(&Env{Stdout: got}, "json", report.input)
				if gotErr != wantErr {
					t.Fatalf("writer error changed: got %v, want %v", gotErr, wantErr)
				}
				assertJSONWrites(t, got, want)
			})
		}
	}
}

func TestUsageJSONLegacyCompatibility(t *testing.T) {
	failure := errors.New("writer failed")
	for _, mode := range []struct {
		name  string
		short bool
		err   error
	}{
		{name: "success"}, {name: "error", err: failure},
		{name: "partial error", short: true, err: failure}, {name: "short write", short: true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			h := newHarness(nil)
			got := &jsonCompatWriter{short: mode.short, err: mode.err}
			h.env.Stdout = got
			if code := h.run("lint", "--format", "json", "--module", "<script>&\u2028\u2029\xff"); code != ExitUsage {
				t.Fatalf("exit code changed: got %d", code)
			}
			message := strings.TrimSuffix(strings.TrimPrefix(h.errb.String(), "modelspec: "), "\n")
			if message == "" {
				t.Fatal("expected usage error on stderr")
			}
			want := &jsonCompatWriter{short: mode.short, err: mode.err}
			_ = jsonv1.NewEncoder(want).Encode(struct {
				Error string `json:"error"`
				Exit  int    `json:"exit"`
			}{message, ExitUsage})
			assertJSONWrites(t, got, want)
		})
	}
}

func assertJSONWrites(t *testing.T, got, want *jsonCompatWriter) {
	t.Helper()
	if !reflect.DeepEqual(got.calls, want.calls) || got.accepted.String() != want.accepted.String() {
		t.Fatalf("writer calls changed\ngot:  %q (accepted %q)\nwant: %q (accepted %q)", got.calls, got.accepted.String(), want.calls, want.accepted.String())
	}
}
