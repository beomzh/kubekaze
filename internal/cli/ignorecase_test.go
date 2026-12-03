package cli

import (
	"strings"
	"testing"
)

func TestFoldComplete(t *testing.T) {
	vals := []string{"BackOff", "FailedScheduling", "Warning"}
	for in, want := range map[string]string{
		"":               "BackOff,FailedScheduling,Warning",
		"Back":           "BackOff",
		"back":           "backoff",
		"warn":           "warning",
		"WARN":           "WARNing",
		"BackOff,fail":   "BackOff,failedscheduling",
		"backoff,Failed": "backoff,FailedScheduling",
		"zzz":            "",
	} {
		if got := strings.Join(foldComplete(vals, in), ","); got != want {
			t.Errorf("foldComplete(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFlagValuesIgnoreCase(t *testing.T) {
	for _, args := range [][]string{{"events", "--sort", "TIME"}, {"top", "--sort", "CPU"}, {"version", "-o", "JSON"}} {
		_, _, errs := run(args...)
		if strings.Contains(errs, "invalid --") {
			t.Errorf("%v: %s", args, errs)
		}
	}
	if code, _, errs := run("events", "--sort", "nope"); code == 0 || !strings.Contains(errs, "invalid --sort") {
		t.Errorf("a wrong value is still refused: %d %s", code, errs)
	}
}
