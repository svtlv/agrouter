package readiness

import (
	"bufio"
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/svtlv/agrouter/pkg/config"
)

// controlHelper answers control requests from the fixture at $READINESS_HELPER_FIXTURE, whose lines
// are {"on": subtype, "reply": response}. Before each reply it writes an unrelated event and a
// response to another request id; it appends every stdin line to $READINESS_HELPER_RECORD, and exits
// when stdin closes or a request has no reply in the fixture.
func controlHelper() int {
	data, err := os.ReadFile(os.Getenv(helperFixture))
	if err != nil {
		return 97
	}
	replies := map[string]map[string]any{}
	for line := range strings.Lines(string(data)) {
		var f struct {
			On    string         `json:"on"`
			Reply map[string]any `json:"reply"`
		}
		if json.Unmarshal([]byte(line), &f) != nil {
			return 96
		}
		replies[f.On] = f.Reply
	}
	record, err := os.OpenFile(os.Getenv(helperRecord), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return 95
	}
	defer record.Close()

	out := json.NewEncoder(os.Stdout)
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		_, _ = record.Write(append(in.Bytes(), '\n'))
		var req struct {
			RequestID string `json:"request_id"`
			Request   struct {
				Subtype string `json:"subtype"`
			} `json:"request"`
		}
		_ = json.Unmarshal(in.Bytes(), &req)
		reply, ok := replies[req.Request.Subtype]
		if !ok {
			return 0
		}
		_ = out.Encode(map[string]any{"type": "system", "subtype": "status"})
		_ = out.Encode(map[string]any{"type": "control_response",
			"response": map[string]any{"subtype": "success", "request_id": "unrelated", "response": map[string]any{}}})
		r := map[string]any{"request_id": req.RequestID}
		maps.Copy(r, reply)
		_ = out.Encode(map[string]any{"type": "control_response", "response": r})
	}
	return 0
}

// controlRun checks a synthetic CLI with one control check against fixture and returns the report
// and the requests the fake received.
func controlRun(t *testing.T, fixture, minVersion string, mutate func(*Checker, *config.CLI)) (Report, []map[string]any) {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("testdata", "control", fixture+".jsonl"))
	require.NoError(t, err)
	return controlRunPath(t, path, minVersion, mutate)
}

// controlRunPath is controlRun for a fixture at an absolute path.
func controlRunPath(t *testing.T, path, minVersion string, mutate func(*Checker, *config.CLI)) (Report, []map[string]any) {
	t.Helper()
	record := filepath.Join(t.TempDir(), "requests.jsonl")
	c := checker("control", helperFixture+"="+path, helperRecord+"="+record)
	cli := helperCLI(config.Check{Name: "usage", Transport: config.TransportSDKControlUsage, MinVersion: minVersion})
	if mutate != nil {
		mutate(&c, &cli)
	}
	r := c.Check(context.Background(), cli)

	var requests []map[string]any
	if data, err := os.ReadFile(record); err == nil { //nolint:gosec // test file
		for line := range strings.Lines(string(data)) {
			var m map[string]any
			require.NoError(t, json.Unmarshal([]byte(line), &m), "every request is one JSON line")
			requests = append(requests, m)
		}
	}
	return r, requests
}

func TestControl_Evidence(t *testing.T) {
	reset1 := time.Date(2026, 10, 13, 15, 0, 0, 123456000, time.UTC)
	reset2 := time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)
	q := func(status Status, reason, window string, reset time.Time, models ...string) Evidence {
		return Evidence{Dimension: DimensionQuota, Status: status, Reason: reason, Check: "usage",
			Scope: Scope{Models: models}, Window: window, ObservedAt: observed, ResetAt: reset}
	}
	authOK := Evidence{Dimension: DimensionAuth, Status: StatusAvailable, Check: "usage", ObservedAt: observed}
	tests := []struct {
		fixture    string
		evidence   []Evidence
		unverified bool // defaults stay unknown
	}{
		{fixture: "available", evidence: []Evidence{authOK,
			q(StatusAvailable, "", WindowFiveHour, reset1), q(StatusAvailable, "", WindowWeekly, reset2)}},
		{fixture: "weekly_exhausted", evidence: []Evidence{authOK,
			q(StatusAvailable, "", WindowFiveHour, reset1), q(StatusUnavailable, ReasonQuotaExhausted, WindowWeekly, reset2)}},
		{fixture: "both_exhausted", evidence: []Evidence{authOK,
			q(StatusUnavailable, ReasonQuotaExhausted, WindowFiveHour, reset1),
			q(StatusUnavailable, ReasonQuotaExhausted, WindowWeekly, reset2)}},
		{fixture: "missing_windows", evidence: []Evidence{authOK,
			q(StatusUnknown, ReasonNotReported, WindowFiveHour, time.Time{}),
			q(StatusUnknown, ReasonNotReported, WindowWeekly, time.Time{})}},
		{fixture: "model_scoped", evidence: []Evidence{authOK,
			q(StatusAvailable, "", WindowFiveHour, reset1), q(StatusAvailable, "", WindowWeekly, reset2),
			q(StatusUnavailable, ReasonQuotaExhausted, WindowWeekly, reset2, "M-1"),
			q(StatusAvailable, "", WindowWeekly, time.Time{}, "M-3")}},
		{fixture: "extra_usage", evidence: []Evidence{authOK,
			q(StatusAvailable, "", WindowFiveHour, reset1), q(StatusUnknown, ReasonExtraUsageEnabled, WindowWeekly, reset2)}},
		{fixture: "extra_usage_spent", evidence: []Evidence{authOK,
			q(StatusAvailable, "", WindowFiveHour, reset1), q(StatusUnavailable, ReasonQuotaExhausted, WindowWeekly, reset2)}},
		{fixture: "locked", evidence: []Evidence{authOK,
			q(StatusUnavailable, ReasonQuotaDenied, WindowFiveHour, reset1), q(StatusAvailable, "", WindowWeekly, reset2)}},
		{fixture: "api_key", evidence: []Evidence{q(StatusNotApplicable, ReasonNotSubscription, "", time.Time{})},
			unverified: true},
		{fixture: "fetch_failed", evidence: []Evidence{q(StatusUnknown, ReasonNotReported, "", time.Time{})}},
		// a CLI that exits before the settings read keeps the quota it already reported
		{fixture: "no_settings_reply", evidence: []Evidence{authOK,
			q(StatusAvailable, "", WindowFiveHour, reset1), q(StatusUnavailable, ReasonQuotaExhausted, WindowWeekly, reset2)},
			unverified: true},
		{fixture: "settings_error", evidence: []Evidence{authOK,
			q(StatusAvailable, "", WindowFiveHour, reset1), q(StatusAvailable, "", WindowWeekly, reset2)},
			unverified: true},
		{fixture: "unsafe_defaults", evidence: []Evidence{authOK,
			q(StatusAvailable, "", WindowFiveHour, reset1), q(StatusAvailable, "", WindowWeekly, reset2)},
			unverified: true},
	}
	verified := Defaults{Model: new("m-2"), Effort: new("e-1")}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			r, _ := controlRun(t, tt.fixture, "2.1.0", nil)
			want := append([]Evidence{{Dimension: DimensionExecutable, Status: StatusAvailable, ObservedAt: observed}},
				tt.evidence...)
			assert.Equal(t, want, r.Evidence)
			if tt.unverified {
				assert.Equal(t, Defaults{}, r.Defaults)
			} else {
				assert.Equal(t, verified, r.Defaults)
			}
		})
	}
}

func TestControl_Unknown(t *testing.T) {
	tests := []struct {
		name       string
		fixture    string
		minVersion string
		mutate     func(*Checker, *config.CLI)
		reason     string
	}{
		{name: "unsupported version", fixture: "old_version", minVersion: "2.1.0", reason: ReasonVersionUnsupported},
		{name: "version not reported", fixture: "no_version", minVersion: "2.1.0", reason: ReasonVersionUnsupported},
		{name: "unknown shape", fixture: "unknown_shape", reason: ReasonProbeMalformed},
		{name: "no availability marker", fixture: "no_windows_marker_missing", reason: ReasonProbeMalformed},
		{name: "invalid window", fixture: "bad_window", reason: ReasonProbeMalformed},
		{name: "throttled", fixture: "throttled", reason: ReasonProbeThrottled},
		{name: "usage read error", fixture: "usage_error", reason: ReasonProbeFailed},
		{name: "initialize error", fixture: "init_error", reason: ReasonProbeFailed},
		{name: "exits before replying", fixture: "no_usage_reply", reason: ReasonProbeFailed},
		{name: "response too large", fixture: "available", reason: ReasonProbeResponseTooLarge,
			mutate: func(c *Checker, _ *config.CLI) { c.MaxResponse = 64 }},
		{name: "missing probe", fixture: "available", reason: ReasonProbeMissing,
			mutate: func(_ *Checker, cli *config.CLI) {
				cli.Availability.Checks[0].Command = filepath.Join(os.TempDir(), "no-such-probe-x")
			}},
		{name: "timeout", fixture: "available", reason: ReasonProbeTimeout,
			mutate: func(c *Checker, cli *config.CLI) {
				c.Env = append(c.Env, helperMode+"=sleep")
				cli.Availability.Timeout = 200 * time.Millisecond
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := controlRun(t, tt.fixture, tt.minVersion, tt.mutate)
			quota := evidenceOf(r, DimensionQuota)
			require.Len(t, quota, 1)
			assert.Equal(t, StatusUnknown, quota[0].Status, "an unverified check is never ready")
			assert.Equal(t, tt.reason, quota[0].Reason)
			assert.Equal(t, "usage", quota[0].Check)
			assert.Empty(t, evidenceOf(r, DimensionAuth))
			assert.Equal(t, Defaults{}, r.Defaults)
		})
	}
}

// the fake must only ever see read-only control requests: no user event, no prompt, no inference
func TestControl_RequestsAreReads(t *testing.T) {
	tests := []struct {
		fixture    string
		minVersion string
		subtypes   []string
	}{
		{fixture: "available", subtypes: []string{"initialize", "get_usage", "get_settings"}},
		{fixture: "available", minVersion: "2.1.0",
			subtypes: []string{"initialize", "get_binary_version", "get_usage", "get_settings"}},
		{fixture: "old_version", minVersion: "2.1.0", subtypes: []string{"initialize", "get_binary_version"}},
	}
	for _, tt := range tests {
		t.Run(tt.fixture+"/"+tt.minVersion, func(t *testing.T) {
			_, requests := controlRun(t, tt.fixture, tt.minVersion, nil)
			var subtypes []string
			for _, m := range requests {
				assert.Equal(t, "control_request", m["type"], "never a user event")
				assert.NotEmpty(t, m["request_id"])
				req, ok := m["request"].(map[string]any)
				require.True(t, ok)
				subtype, _ := req["subtype"].(string)
				subtypes = append(subtypes, subtype)
				assert.Contains(t, controlReads, subtype)
				if subtype == controlUsage {
					assert.Equal(t, map[string]any{"subtype": controlUsage, "skip_behaviors": true}, req,
						"usage skips the transcript scan and carries nothing else")
				} else {
					assert.Equal(t, map[string]any{"subtype": subtype}, req)
				}
			}
			assert.Equal(t, tt.subtypes, subtypes)
		})
	}
}

func TestControlSession_RejectsWrites(t *testing.T) {
	_, err := (&controlSession{}).call(read{subtype: "set_model"})
	require.Error(t, err)
}

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		cmp  int
		ok   bool
	}{
		{"2.1.296", "2.1.0", 1, true},
		{"2.1", "2.1.0", 0, true},
		{"2.0.9", "2.1.0", -1, true},
		{"v3.0.0-beta.1", "3", 0, true},
		{"2.1.296 (build)", "2.1.296", 0, true},
		{"10.0", "9.9", 1, true},
		{"", "1", 0, false},
		{"dev", "1", 0, false},
	}
	for _, tt := range tests {
		cmp, ok := compareVersions(tt.a, tt.b)
		assert.Equal(t, tt.ok, ok, tt.a)
		assert.Equal(t, tt.cmp, cmp, "%s vs %s", tt.a, tt.b)
	}
}

// usageFixture writes a control fixture whose get_usage reply holds rate_limits, into a new folder.
func usageFixture(t *testing.T, rateLimits string) string {
	t.Helper()
	lines := []string{
		`{"on":"initialize","reply":{"subtype":"success","response":{"models":[],"pid":1}}}`,
		`{"on":"get_usage","reply":{"subtype":"success","response":{"subscription_type":"plan-a",` +
			`"rate_limits_available":true,"rate_limits":` + rateLimits + `}}}`,
		`{"on":"get_settings","reply":{"subtype":"success","response":{"applied":{"model":"m-2","effort":"e-1"}}}}`,
	}
	path := filepath.Join(t.TempDir(), "usage.jsonl")
	require.NoError(t, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600))
	return path
}

// a reply with no readable window stays not_reported whatever the limits array holds
func TestControl_NoReadableWindow(t *testing.T) {
	const windows = `"five_hour":null,"seven_day":{"utilization":null,"resets_at":null}`
	tests := []struct{ name, limits string }{
		{"limits empty", `"limits":[],`},
		{"limits absent", ``},
		{"limits null", `"limits":null,`},
		{"unmapped kind only", `"limits":[{"kind":"other","group":"x","percent":50}],`},
		{"scoped entry with no label", `"limits":[{"kind":"weekly_scoped","percent":50,"scope":{"model":{"display_name":"  "}}}],`},
		{"scoped entry with a null scope", `"limits":[{"kind":"weekly_scoped","percent":50,"scope":null}],`},
		{"label outside the scope object", `"limits":[{"kind":"weekly_scoped","percent":50,"display_name":"M-1"}],`},
		{"value under another name", `"limits":[{"kind":"weekly_all","utilization":50}],`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := controlRunPath(t, usageFixture(t, `{`+tt.limits+windows+`}`), "", nil)
			quota := evidenceOf(r, DimensionQuota)
			require.Len(t, quota, 2)
			for _, e := range quota {
				assert.Equal(t, StatusUnknown, e.Status)
				assert.Equal(t, ReasonNotReported, e.Reason)
			}
		})
	}
}

// limits cross-checks a present fixed source by status and fills a scope the fixed source lacks
func TestControl_LimitsMerge(t *testing.T) {
	const fixed = `"five_hour":{"utilization":10},"seven_day":{"utilization":20}`
	scoped := func(name string, u int) string {
		return `{"display_name":"` + name + `","utilization":` + strconv.Itoa(u) + `}`
	}
	weekly := func(u int) string { return `{"kind":"weekly_all","percent":` + strconv.Itoa(u) + `}` }
	wantScoped := func(status Status, reason string, names ...string) Evidence {
		return Evidence{Dimension: DimensionQuota, Status: status, Reason: reason, Check: "usage",
			Scope: Scope{Models: names}, Window: WindowWeekly, ObservedAt: observed}
	}
	tests := []struct {
		name  string
		reply string
		want  []Evidence // the quota evidence after the two fixed windows
	}{
		{"case-different label agrees: one entry",
			`{` + fixed + `,"model_scoped":[` + scoped("M-1", 30) + `],"limits":[{"kind":"weekly_scoped","percent":40,"scope":{"model":{"display_name":" m-1 "}}}]}`,
			[]Evidence{wantScoped(StatusAvailable, "", "M-1")}},
		{"case-different label conflicts",
			`{` + fixed + `,"model_scoped":[` + scoped("M-1", 30) + `],"limits":[{"kind":"weekly_scoped","percent":100,"scope":{"model":{"display_name":"m-1"}}}]}`,
			[]Evidence{wantScoped(StatusUnknown, ReasonEvidenceInvalid, "M-1")}},
		{"other label fills beside a non-empty model_scoped",
			`{` + fixed + `,"model_scoped":[` + scoped("M-1", 30) + `],"limits":[{"kind":"weekly_scoped","percent":100,"scope":{"model":{"display_name":"M-2"}}}]}`,
			[]Evidence{wantScoped(StatusAvailable, "", "M-1"), wantScoped(StatusUnavailable, ReasonQuotaExhausted, "M-2")}},
		{"entry with no percent fills unknown",
			`{` + fixed + `,"limits":[{"kind":"weekly_scoped","scope":{"model":{"display_name":"M-2"}}}]}`,
			[]Evidence{wantScoped(StatusUnknown, ReasonNotReported, "M-2")}},
		{"entry with no percent does not cross-check",
			`{` + fixed + `,"model_scoped":[` + scoped("M-1", 30) + `],"limits":[{"kind":"weekly_scoped","scope":{"model":{"display_name":"M-1"}}}]}`,
			[]Evidence{wantScoped(StatusAvailable, "", "M-1")}},
		{"two entries for one scope conflict",
			`{` + fixed + `,"limits":[{"kind":"weekly_scoped","percent":10,"scope":{"model":{"display_name":"M-2"}}},` +
				`{"kind":"weekly_scoped","percent":100,"scope":{"model":{"display_name":"m-2"}}}]}`,
			[]Evidence{wantScoped(StatusUnknown, ReasonEvidenceInvalid, "M-2")}},
		{"scoped entry with no label is ignored",
			`{` + fixed + `,"limits":[{"kind":"weekly_scoped","percent":100,"scope":{"model":{"display_name":" "}}}]}`, nil},
		{"two weekly entries agree", `{` + fixed + `,"limits":[` + weekly(20) + `,` + weekly(30) + `]}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := controlRunPath(t, usageFixture(t, tt.reply), "", nil)
			quota := evidenceOf(r, DimensionQuota)
			require.Len(t, quota, 2+len(tt.want))
			assert.Equal(t, tt.want, append([]Evidence(nil), quota[2:]...))
			assert.Equal(t, StatusAvailable, quota[1].Status, "the fixed weekly stays one available entry")
		})
	}

	t.Run("two weekly entries conflict", func(t *testing.T) {
		r, _ := controlRunPath(t, usageFixture(t, `{`+fixed+`,"limits":[`+weekly(20)+`,`+weekly(100)+`]}`), "", nil)
		quota := evidenceOf(r, DimensionQuota)
		require.Len(t, quota, 2)
		assert.Equal(t, StatusUnknown, quota[1].Status)
		assert.Equal(t, ReasonEvidenceInvalid, quota[1].Reason)
	})

	t.Run("weekly from limits beside a null weekly with a set five_hour", func(t *testing.T) {
		r, _ := controlRunPath(t, usageFixture(t, `{"five_hour":{"utilization":10},"seven_day":null,"limits":[`+weekly(100)+`]}`), "", nil)
		quota := evidenceOf(r, DimensionQuota)
		require.Len(t, quota, 2)
		assert.Equal(t, StatusUnavailable, quota[1].Status, "the limits entry fills the null weekly window")
	})

	t.Run("null weekly beside a set five_hour is not applicable", func(t *testing.T) {
		r, _ := controlRunPath(t, usageFixture(t, `{"five_hour":{"utilization":10},"seven_day":null}`), "", nil)
		quota := evidenceOf(r, DimensionQuota)
		require.Len(t, quota, 2)
		assert.Equal(t, StatusNotApplicable, quota[1].Status)
		assert.Equal(t, WindowWeekly, quota[1].Window)
		assert.Empty(t, quota[1].Reason)
	})

	// limits is an assumed shape: an entry that does not fit is dropped, it never fails a reply
	t.Run("a limits entry that does not fit is ignored", func(t *testing.T) {
		for name, limits := range map[string]string{
			"negative percent":              `[` + weekly(-1) + `]`,
			"percent of the wrong type":     `[{"kind":"weekly_all","percent":"high"}]`,
			"unmapped kind with odd fields": `[{"kind":"future_kind","percent":"odd"}]`,
			"non-object element":            `[1,"x"]`,
			"limits is not an array":        `{"kind":"weekly_all","percent":100}`,
		} {
			t.Run(name, func(t *testing.T) {
				r, _ := controlRunPath(t, usageFixture(t, `{`+fixed+`,"limits":`+limits+`}`), "", nil)
				quota := evidenceOf(r, DimensionQuota)
				require.Len(t, quota, 2)
				assert.Equal(t, StatusAvailable, quota[0].Status)
				assert.Equal(t, StatusAvailable, quota[1].Status)
			})
		}
	})

	t.Run("a fixed weekly window and a different limits status are unknown and clear the reset", func(t *testing.T) {
		reply := `{"five_hour":{"utilization":10},"seven_day":{"utilization":20,"resets_at":"2026-10-18T09:00:00Z"},` +
			`"limits":[` + weekly(100) + `]}`
		r, _ := controlRunPath(t, usageFixture(t, reply), "", nil)
		quota := evidenceOf(r, DimensionQuota)
		require.Len(t, quota, 2)
		assert.Equal(t, StatusUnknown, quota[1].Status)
		assert.Equal(t, ReasonEvidenceInvalid, quota[1].Reason)
		assert.True(t, quota[1].ResetAt.IsZero())
	})

	t.Run("a limits entry without a value does not fill or conflict with the weekly window", func(t *testing.T) {
		// null seven_day beside a measured five_hour: the valueless limits entry fills the gap as unknown
		r, _ := controlRunPath(t, usageFixture(t, `{"five_hour":{"utilization":10},"seven_day":null,`+
			`"limits":[{"kind":"weekly_all"}]}`), "", nil)
		quota := evidenceOf(r, DimensionQuota)
		require.Len(t, quota, 2)
		assert.Equal(t, StatusUnknown, quota[1].Status)
		assert.Equal(t, ReasonNotReported, quota[1].Reason)

		// the same reply without the limits entry says the window does not apply
		r, _ = controlRunPath(t, usageFixture(t, `{"five_hour":{"utilization":10},"seven_day":null}`), "", nil)
		quota = evidenceOf(r, DimensionQuota)
		require.Len(t, quota, 2)
		assert.Equal(t, StatusNotApplicable, quota[1].Status)

		// a measured seven_day is not cross-checked against a valueless limits entry
		r, _ = controlRunPath(t, usageFixture(t, `{"five_hour":{"utilization":10},"seven_day":{"utilization":20},`+
			`"limits":[{"kind":"weekly_all"}]}`), "", nil)
		quota = evidenceOf(r, DimensionQuota)
		require.Len(t, quota, 2)
		assert.Equal(t, StatusAvailable, quota[1].Status)
	})

	t.Run("two entries for one window keep the one with a value", func(t *testing.T) {
		for name, limits := range map[string]string{
			"value first":  weekly(100) + `,{"kind":"weekly_all"}`,
			"value second": `{"kind":"weekly_all"},` + weekly(100),
		} {
			t.Run(name, func(t *testing.T) {
				r, _ := controlRunPath(t, usageFixture(t, `{"five_hour":null,"seven_day":null,"limits":[`+limits+`]}`), "", nil)
				quota := evidenceOf(r, DimensionQuota)
				require.Len(t, quota, 2)
				assert.Equal(t, StatusUnavailable, quota[1].Status)
			})
		}
		for name, limits := range map[string]string{
			"value first":  `{"kind":"weekly_scoped","scope":{"model":{"display_name":"M-2"}},"percent":100},{"kind":"weekly_scoped","scope":{"model":{"display_name":"m-2"}}}`,
			"value second": `{"kind":"weekly_scoped","scope":{"model":{"display_name":"M-2"}}},{"kind":"weekly_scoped","scope":{"model":{"display_name":"m-2"}},"percent":100}`,
		} {
			t.Run("scoped "+name, func(t *testing.T) {
				r, _ := controlRunPath(t, usageFixture(t, `{`+fixed+`,"limits":[`+limits+`]}`), "", nil)
				quota := evidenceOf(r, DimensionQuota)
				require.Len(t, quota, 3)
				assert.Equal(t, StatusUnavailable, quota[2].Status)
			})
		}
	})
}

// the measured shapes keep their exact evidence, not only the absence of a warning
func TestControl_MeasuredShapes(t *testing.T) {
	notApplicable := Evidence{Dimension: DimensionQuota, Status: StatusNotApplicable, Check: "usage",
		Window: WindowFiveHour, ObservedAt: observed}
	t.Run("max_shape", func(t *testing.T) {
		// the fixed windows and limits agree, so each window counts once
		r, _ := controlRun(t, "max_shape", "", nil)
		quota := evidenceOf(r, DimensionQuota)
		require.Len(t, quota, 3)
		assert.Equal(t, notApplicable, quota[0])
		assert.Equal(t, StatusAvailable, quota[1].Status)
		assert.Equal(t, WindowWeekly, quota[1].Window)
		assert.Empty(t, quota[1].Scope.Models)
		assert.Equal(t, StatusAvailable, quota[2].Status)
		assert.Equal(t, WindowWeekly, quota[2].Window)
		assert.Equal(t, []string{"M-9"}, quota[2].Scope.Models)
	})

	t.Run("limits_unmapped_kind", func(t *testing.T) {
		r, _ := controlRun(t, "limits_unmapped_kind", "", nil)
		quota := evidenceOf(r, DimensionQuota)
		require.Len(t, quota, 2, "an unmapped kind adds no evidence")
		assert.Equal(t, StatusAvailable, quota[0].Status)
		assert.Equal(t, StatusAvailable, quota[1].Status)
	})

	// a lock on the fixed weekly window stays a denial: limits cannot report a lock, so it never conflicts
	t.Run("locked_weekly_limits", func(t *testing.T) {
		r, _ := controlRun(t, "locked_weekly_limits", "", nil)
		quota := evidenceOf(r, DimensionQuota)
		require.Len(t, quota, 2)
		assert.Equal(t, StatusAvailable, quota[0].Status)
		assert.Equal(t, StatusUnavailable, quota[1].Status)
		assert.Equal(t, ReasonQuotaDenied, quota[1].Reason)
	})

	t.Run("limits_weekly_only", func(t *testing.T) {
		r, _ := controlRun(t, "limits_weekly_only", "", nil)
		quota := evidenceOf(r, DimensionQuota)
		require.Len(t, quota, 2)
		assert.Equal(t, StatusUnknown, quota[0].Status)
		assert.Equal(t, ReasonNotReported, quota[0].Reason)
		assert.Equal(t, WindowFiveHour, quota[0].Window)
		assert.Equal(t, StatusAvailable, quota[1].Status)
	})

	t.Run("scoped_limits", func(t *testing.T) {
		r, _ := controlRun(t, "scoped_limits", "", nil)
		quota := evidenceOf(r, DimensionQuota)
		require.Len(t, quota, 3)
		assert.Equal(t, WindowWeekly, quota[2].Window)
		assert.Len(t, quota[2].Scope.Models, 1)
	})
}
