package main

import (
	"bufio"
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/svtlv/agrouter/cmd/agrouter/mocks"
	"github.com/svtlv/agrouter/pkg/config"
	"github.com/svtlv/agrouter/pkg/readiness"
	"github.com/svtlv/agrouter/pkg/runner"
)

// testNow is the app clock in tests; resets are relative to it.
var testNow = time.Date(2026, 10, 13, 12, 0, 0, 0, time.UTC)

// reportChecker is a checker returning report(cli) for the CLI it is asked about.
func reportChecker(report func(cli config.CLI) readiness.Report) *mocks.ReadinessCheckerMock {
	return &mocks.ReadinessCheckerMock{CheckFunc: func(_ context.Context, cli config.CLI) readiness.Report {
		return report(cli)
	}}
}

// readyReport is a CLI found, logged in and with both subscription windows free.
func readyReport(cli config.CLI) readiness.Report {
	return withQuota(cli,
		readiness.Evidence{Dimension: readiness.DimensionQuota, Status: readiness.StatusAvailable, Window: readiness.WindowFiveHour},
		readiness.Evidence{Dimension: readiness.DimensionQuota, Status: readiness.StatusAvailable, Window: readiness.WindowWeekly})
}

// withQuota is a report of cli with its executable found, auth available, and the given evidence.
func withQuota(cli config.CLI, evidence ...readiness.Evidence) readiness.Report {
	r := readiness.Report{CLI: cli.Name, Evidence: []readiness.Evidence{
		{Dimension: readiness.DimensionExecutable, Status: readiness.StatusAvailable, ObservedAt: testNow},
		{Dimension: readiness.DimensionAuth, Status: readiness.StatusAvailable, ObservedAt: testNow},
	}}
	for _, e := range evidence {
		e.ObservedAt = testNow
		r.Evidence = append(r.Evidence, e)
	}
	return r
}

// exhausted is a quota block found by the usage check.
func exhausted(window string, reset time.Duration, models ...string) readiness.Evidence {
	e := readiness.Evidence{Dimension: readiness.DimensionQuota, Status: readiness.StatusUnavailable,
		Reason: readiness.ReasonQuotaExhausted, Check: "usage", Window: window, Scope: readiness.Scope{Models: models}}
	if reset != 0 {
		e.ResetAt = testNow.Add(reset)
	}
	return e
}

func free(window string) readiness.Evidence {
	return readiness.Evidence{Dimension: readiness.DimensionQuota, Status: readiness.StatusAvailable, Window: window}
}

func unknownQuota(reason string) readiness.Evidence {
	return readiness.Evidence{Dimension: readiness.DimensionQuota, Status: readiness.StatusUnknown, Reason: reason}
}

// availability is an [cli.alpha.availability] section with the given extra lines.
func availability(lines ...string) string {
	return "\n[cli.alpha.availability]\n" + strings.Join(lines, "\n") + "\n"
}

// usageCheck is the usage check listed with its json-helper section and the given extra lines.
func usageCheck(lines ...string) string {
	return availability("checks = usage") + "\n[cli.alpha.availability.usage]\ntransport = json-helper\n" +
		strings.Join(lines, "\n") + "\n"
}

// noChild is a runner that fails the test if a child starts.
func noChild(t *testing.T) *mocks.CommandRunnerMock {
	return &mocks.CommandRunnerMock{RunFunc: func(context.Context, runner.Command) (int, error) {
		t.Error("no child may start")
		return 0, nil
	}}
}

// routingSkipped is the line a block of the synthetic alpha CLI found before routing prints ahead of its own line.
func routingSkipped(reason string) string {
	return "agrouter: routing skipped: alpha " + reason + "; routing provider was not called; child CLI was not started\n"
}

// runSkipped is the line a block of the synthetic alpha CLI found after routing prints ahead of its own line.
func runSkipped(reason string) string {
	return "agrouter: run skipped: alpha " + reason + "; child CLI was not started\n"
}

func TestApp_ExecPreflightBlocks(t *testing.T) {
	both := []readiness.Evidence{exhausted(readiness.WindowFiveHour, time.Hour), exhausted(readiness.WindowWeekly, 72*time.Hour)}
	tests := []struct {
		name     string
		config   string
		evidence []readiness.Evidence
		auth     readiness.Status // replaces auth available when set
		missing  bool             // the executable is missing
		code     int
		skip     string // the reason in the routing-skipped line
		line     string
	}{
		{name: "quota, default prefix, latest reset", config: usageCheck("error_message = Limit reached"),
			evidence: both, code: runner.ExitStartFailure, skip: "subscription quota exhausted",
			line: "agrouter: Limit reached; five-hour and weekly subscription quota exhausted; resets at 2026-10-16T12:00:00Z"},
		{name: "quota, severity prefix", config: usageCheck(`error_prefix = "ERROR: agrouter: "`, "error_message = Limit reached"),
			evidence: []readiness.Evidence{free(readiness.WindowFiveHour), exhausted(readiness.WindowWeekly, 2*time.Hour)},
			code:     runner.ExitStartFailure, skip: "subscription quota exhausted",
			line: "ERROR: agrouter: Limit reached; weekly subscription quota exhausted; resets at 2026-10-13T14:00:00Z"},
		{name: "quota, unverified reset left out", config: availability(),
			evidence: []readiness.Evidence{exhausted(readiness.WindowFiveHour, time.Hour), exhausted(readiness.WindowWeekly, 0)},
			code:     runner.ExitStartFailure, skip: "subscription quota exhausted",
			line: "agrouter: five-hour and weekly subscription quota exhausted"},
		{name: "weekly survives a five-hour reset", config: availability(),
			evidence: []readiness.Evidence{free(readiness.WindowFiveHour), exhausted(readiness.WindowWeekly, 24*time.Hour)},
			code:     runner.ExitStartFailure, skip: "subscription quota exhausted",
			line: "agrouter: weekly subscription quota exhausted; resets at 2026-10-14T12:00:00Z"},
		{name: "auth failure", auth: readiness.StatusUnavailable, evidence: both[:1], code: runner.ExitStartFailure,
			skip: "authentication failed", line: "agrouter: alpha unavailable: auth_failed"},
		{name: "missing executable", missing: true, code: runner.ExitStartFailure,
			skip: "executable missing", line: "agrouter: alpha unavailable: executable_missing"},
		{name: "unsupported model", evidence: []readiness.Evidence{{Dimension: readiness.DimensionCapability,
			Status: readiness.StatusUnavailable, Reason: readiness.ReasonUnsupportedModel, Check: "models"}},
			code: runner.ExitStartFailure, skip: "model not supported", line: "agrouter: alpha unavailable: unsupported_model"},
		{name: "strict unknown", config: availability("unknown = block"),
			evidence: []readiness.Evidence{unknownQuota(readiness.ReasonProbeThrottled)}, code: exitUsage,
			skip: "availability unverified", line: "agrouter: alpha availability unverified: probe_throttled"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.globalConfig(syntheticCLIs(t) + tc.config)
			doc := filepath.Join(e.workDir, "doc.md")
			require.NoError(t, os.WriteFile(doc, []byte("# project\n"), 0o600))
			e.checker = reportChecker(func(cli config.CLI) readiness.Report {
				if tc.missing {
					return readiness.Report{CLI: cli.Name, Evidence: []readiness.Evidence{{Dimension: readiness.DimensionExecutable,
						Status: readiness.StatusUnavailable, Reason: readiness.ReasonExecutableMissing}}}
				}
				r := withQuota(cli, tc.evidence...)
				if tc.auth != "" {
					r.Evidence[1].Status, r.Evidence[1].Reason = tc.auth, readiness.ReasonAuthFailed
				}
				return r
			})
			r := e.runWithRunner([]string{"exec", "alpha", "--doc", doc}, strings.NewReader("fix the bug\n"), noChild(t))

			assert.Equal(t, tc.code, r.code)
			assert.Empty(t, r.stdout)
			assert.Equal(t, routingSkipped(tc.skip)+tc.line+"\n", r.stderr,
				"the explanation, then the block line; no selection line")
			assert.Empty(t, e.jev.requests(), "no complexity or selection request")
		})
	}
}

func TestApp_ExecPreflightUnknownAllowed(t *testing.T) {
	tests := []struct {
		name     string
		evidence []readiness.Evidence
		reason   string
	}{
		{name: "throttled probe", evidence: []readiness.Evidence{unknownQuota(readiness.ReasonProbeThrottled)}, reason: "probe_throttled"},
		{name: "one window not reported", evidence: []readiness.Evidence{free(readiness.WindowFiveHour)}, reason: "window_not_reported"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newSyntheticEnv(t)
			e.checker = reportChecker(func(cli config.CLI) readiness.Report { return withQuota(cli, tc.evidence...) })
			const input = "prompt on stdin\x00\r\n"
			r := e.run([]string{"exec", "alpha", "--", "--model", "fast-1", "--effort", "low"}, strings.NewReader(input))

			require.Equal(t, 0, r.code, r.stderr)
			warning, rest, ok := strings.Cut(r.stderr, "\n")
			require.True(t, ok)
			assert.Equal(t, "agrouter: warning: alpha availability unknown: "+tc.reason, warning)
			assert.Equal(t, "fast-1", selectionLog(t, rest)["model"])
			assert.NotContains(t, r.stderr, "quota")
			_, stdin, _ := e.child()
			assert.Equal(t, input, string(stdin), "stdin is replayed unchanged")
		})
	}
}

func TestApp_ExecPreflightFiltersOptions(t *testing.T) {
	deepBlocked := func(cli config.CLI) readiness.Report {
		return withQuota(cli, free(readiness.WindowFiveHour), free(readiness.WindowWeekly),
			exhausted(readiness.WindowWeekly, time.Hour, "strong"))
	}

	t.Run("a scoped block leaves the other model", func(t *testing.T) {
		e := newSyntheticEnv(t)
		e.checker = reportChecker(deepBlocked)
		e.jev.pick = "fast@high"
		r := e.run([]string{"exec", "alpha", "fix it"}, nil)

		require.Equal(t, 0, r.code, r.stderr)
		assert.Equal(t, map[string]any{"cli": "alpha", "model": "fast-1", "effort": "high",
			"confidence": map[string]any{"effort": 0.9},
			"effective":  bothFields(sourceRouter, "fast-1", "high"),
			"readiness":  map[string]any{"excluded": map[string]any{"quota_exhausted": float64(2)}}}, selectionLog(t, r.stderr))
		assert.Equal(t, []string{"effort"}, e.jev.asked(), "one model left: only the effort stage asks Jev")
	})

	t.Run("a fixed model is never broadened", func(t *testing.T) {
		e := newSyntheticEnv(t)
		e.checker = reportChecker(deepBlocked)
		r := e.runWithRunner([]string{"exec", "alpha", "fix it", "--", "--model", "strong"}, nil, noChild(t))

		assert.Equal(t, runner.ExitStartFailure, r.code)
		assert.Equal(t, routingSkipped("subscription quota exhausted")+
			"agrouter: weekly subscription quota exhausted; resets at 2026-10-13T13:00:00Z\n", r.stderr)
		assert.Empty(t, e.jev.requests())
	})

	t.Run("no switch to another CLI", func(t *testing.T) {
		e := newSyntheticEnv(t)
		checker := reportChecker(func(cli config.CLI) readiness.Report {
			return withQuota(cli, exhausted(readiness.WindowFiveHour, time.Hour), free(readiness.WindowWeekly))
		})
		e.checker = checker
		r := e.runWithRunner([]string{"exec", "alpha", "fix it"}, nil, noChild(t))

		assert.Equal(t, runner.ExitStartFailure, r.code)
		require.Len(t, checker.CheckCalls(), 1)
		assert.Equal(t, "alpha", checker.CheckCalls()[0].Cli.Name, "only the exec CLI is checked")
		assert.Empty(t, e.jev.requests())
	})

	t.Run("a single candidate is still checked", func(t *testing.T) {
		e := newSyntheticEnv(t)
		checker := reportChecker(readyReport)
		e.checker = checker
		r := e.run([]string{"exec", "alpha", "fix it", "--", "--model", "fast-1", "--effort", "low"}, nil)

		require.Equal(t, 0, r.code, r.stderr)
		assert.Len(t, checker.CheckCalls(), 1)
		assert.Empty(t, e.jev.requests())
		assert.Equal(t, map[string]any{"cli": "alpha", "model": "fast-1", "effort": "low",
			"effective": bothFields(sourceNative, "fast-1", "low")}, selectionLog(t, r.stderr),
			"no warning when everything is verified")
	})
}

// readyBut is a checker reporting ready for every CLI except those in reports.
func readyBut(reports map[string]func(config.CLI) readiness.Report) *mocks.ReadinessCheckerMock {
	return reportChecker(func(cli config.CLI) readiness.Report {
		if report, ok := reports[cli.Name]; ok {
			return report(cli)
		}
		return readyReport(cli)
	})
}

func bothWindowsExhausted(cli config.CLI) readiness.Report {
	return withQuota(cli, exhausted(readiness.WindowFiveHour, 0), exhausted(readiness.WindowWeekly, 0))
}

func TestApp_ExecPreflightWithoutProvider(t *testing.T) {
	t.Run("a quota-blocked CLI drops out and the other runs without the cli stage", func(t *testing.T) {
		e := newSyntheticEnv(t)
		checker := readyBut(map[string]func(config.CLI) readiness.Report{"alpha": bothWindowsExhausted})
		e.checker = checker
		e.jev.pick = "other@high"
		r := e.run([]string{"exec", "fix it"}, nil)

		require.Equal(t, 0, r.code, r.stderr)
		assert.Len(t, checker.CheckCalls(), 2, "every candidate CLI is probed")
		assert.Equal(t, []string{"effort"}, e.jev.asked(), "one CLI and one model left: only the effort stage asks")
		assert.Equal(t, map[string]any{"cli": "beta", "model": "other-1", "effort": "high",
			"confidence": map[string]any{"effort": 0.9},
			"effective":  bothFields(sourceRouter, "other-1", "high")}, selectionLog(t, r.stderr))
		child, _, _ := e.child()
		assert.Equal(t, []string{"-p", "--model", "other-1", "--effort", "high", "--", "fix it"}, child)
	})

	t.Run("a strict unknown CLI drops out silently", func(t *testing.T) {
		e := newEnv(t)
		e.globalConfig(syntheticCLIs(t) + availability("unknown = block"))
		e.checker = readyBut(map[string]func(config.CLI) readiness.Report{
			"alpha": func(cli config.CLI) readiness.Report {
				return withQuota(cli, unknownQuota(readiness.ReasonProbeThrottled))
			}})
		e.jev.pick = "other@low"
		r := e.run([]string{"exec", "fix it"}, nil)

		require.Equal(t, 0, r.code, r.stderr)
		assert.NotContains(t, r.stderr, "alpha")
		assert.Equal(t, "beta", selectionLog(t, r.stderr)["cli"])
	})

	t.Run("each unverified CLI gets its own warning", func(t *testing.T) {
		e := newSyntheticEnv(t)
		e.checker = reportChecker(func(cli config.CLI) readiness.Report {
			return withQuota(cli, unknownQuota(readiness.ReasonProbeThrottled))
		})
		e.jev.pick = "other@low"
		r := e.run([]string{"exec", "fix it"}, nil)

		require.Equal(t, 0, r.code, r.stderr)
		assert.True(t, strings.HasPrefix(r.stderr, "agrouter: warning: alpha availability unknown: probe_throttled\n"+
			"agrouter: warning: beta availability unknown: probe_throttled\n"), r.stderr)
	})

	t.Run("every candidate blocked prints each line and exits with the first code", func(t *testing.T) {
		e := newEnv(t)
		e.globalConfig(syntheticCLIs(t) + availability("unknown = block"))
		e.checker = readyBut(map[string]func(config.CLI) readiness.Report{
			"alpha": func(cli config.CLI) readiness.Report {
				return withQuota(cli, unknownQuota(readiness.ReasonProbeThrottled))
			},
			"beta": bothWindowsExhausted,
		})
		r := e.runWithRunner([]string{"exec", "fix it"}, nil, noChild(t))

		assert.Equal(t, exitUsage, r.code, "alpha is first and its strict unknown is a usage exit")
		assert.Empty(t, r.stdout)
		assert.Equal(t, "agrouter: routing skipped: alpha availability unverified, beta subscription quota exhausted; "+
			"routing provider was not called; child CLI was not started\n"+
			"agrouter: alpha availability unverified: probe_throttled\n"+
			"agrouter: five-hour and weekly subscription quota exhausted\n", r.stderr)
		assert.Empty(t, e.jev.requests())
	})

	t.Run("the selection summary comes from the chosen CLI's report", func(t *testing.T) {
		e := newSyntheticEnv(t)
		e.checker = readyBut(map[string]func(config.CLI) readiness.Report{"alpha": func(cli config.CLI) readiness.Report {
			return withQuota(cli, free(readiness.WindowFiveHour), free(readiness.WindowWeekly),
				exhausted(readiness.WindowWeekly, time.Hour, "strong"))
		}})
		e.jev.pick = "fast@high"
		r := e.run([]string{"exec", "fix it"}, nil)

		require.Equal(t, 0, r.code, r.stderr)
		sel := selectionLog(t, r.stderr)
		assert.Equal(t, "alpha", sel["cli"])
		assert.Equal(t, map[string]any{"excluded": map[string]any{"quota_exhausted": float64(2)}}, sel["readiness"])
	})

	t.Run("the native filter narrows the probed CLIs", func(t *testing.T) {
		e := newEnv(t)
		e.globalConfig(syntheticCLIs(t) + "\n[cli.beta]\nmodel_args = [\"-c\", \"model=\\\"{model}\\\"\"]\n")
		checker := reportChecker(readyReport)
		e.checker = checker
		e.jev.pick = "fast@low"
		r := e.run([]string{"exec", "fix it", "--", "--model", "fast-1"}, nil)

		require.Equal(t, 0, r.code, r.stderr)
		require.Len(t, checker.CheckCalls(), 1)
		assert.Equal(t, "alpha", checker.CheckCalls()[0].Cli.Name, "only the CLI the native model implies is probed")
	})

	t.Run("the separator of the decided CLI is checked before the child starts", func(t *testing.T) {
		e := newSyntheticEnv(t)
		e.jev.pick = "fast@low"
		r := e.runWithRunner([]string{"exec", "fix it", "--", "--json", "--", "x"}, nil, noChild(t))

		assert.Equal(t, exitUsage, r.code)
		assert.Contains(t, r.stderr, `the native arguments after "--" hold another "--"`)
		assert.NotContains(t, r.stderr, "selection")
	})
}

func TestApp_ExecPreflightEarlyFailureStopsEveryProbe(t *testing.T) {
	e := newSyntheticEnv(t)
	var canceled atomic.Int32
	e.checker = &mocks.ReadinessCheckerMock{CheckFunc: func(ctx context.Context, cli config.CLI) readiness.Report {
		<-ctx.Done()
		canceled.Add(1)
		return withQuota(cli)
	}}
	r := e.runWithRunner([]string{"exec", "--doc", filepath.Join(e.workDir, "missing.md"), "fix it"}, nil, noChild(t))

	assert.Equal(t, exitUsage, r.code)
	assert.EqualValues(t, 2, canceled.Load(), "both probes are stopped before agrouter exits")
}

func TestApp_ExecPreflightIgnoresNativeContext(t *testing.T) {
	tests := []struct {
		name   string
		native []string
	}{
		{name: "context flag", native: []string{"--profile", "work"}},
		{name: "context config key", native: []string{"-c", "provider=local"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.globalConfig(syntheticCLIs(t) + availability())
			checker := reportChecker(func(cli config.CLI) readiness.Report {
				assert.NotNil(t, cli.Availability, "native arguments never change the configured probe")
				return withQuota(cli, readiness.Evidence{Dimension: readiness.DimensionQuota, Status: readiness.StatusNotApplicable})
			})
			e.checker = checker
			argv := append([]string{"exec", "alpha", "fix it", "--", "--model", "fast-1", "--effort", "low"}, tc.native...)
			r := e.run(argv, nil)

			require.Equal(t, 0, r.code, r.stderr)
			assert.NotContains(t, r.stderr, "availability unknown")
			child, _, _ := e.child()
			assert.Equal(t, slices.Concat([]string{"-p", "--model", "fast-1", "--effort", "low"}, tc.native, []string{"--", "fix it"}), child)
			assert.Len(t, checker.CheckCalls(), 1)
		})
	}
}

func TestApp_ExecPreflightDeadline(t *testing.T) {
	e := newEnv(t)
	e.globalConfig(syntheticCLIs(t) + "\n[agrouter]\ntimeout = 200ms\n")
	e.checker = &mocks.ReadinessCheckerMock{CheckFunc: func(ctx context.Context, cli config.CLI) readiness.Report {
		<-ctx.Done() // a probe that never answers is cut off by the routing deadline
		return withQuota(cli, unknownQuota(readiness.ReasonProbeTimeout))
	}}
	start := time.Now()
	r := e.run([]string{"exec", "alpha", "--", "--model", "fast-1", "--effort", "low"}, strings.NewReader("fix it\n"))

	require.Equal(t, 0, r.code, r.stderr)
	assert.Less(t, time.Since(start), 5*time.Second)
	assert.True(t, strings.HasPrefix(r.stderr, "agrouter: warning: alpha availability unknown: probe_timeout\n"), r.stderr)
	_, stdin, _ := e.child()
	assert.Equal(t, "fix it\n", string(stdin))
}

func TestApp_ExecPreflightEarlyFailureStopsProbe(t *testing.T) {
	e := newSyntheticEnv(t)
	canceled := make(chan struct{})
	e.checker = &mocks.ReadinessCheckerMock{CheckFunc: func(ctx context.Context, cli config.CLI) readiness.Report {
		<-ctx.Done()
		close(canceled)
		return withQuota(cli)
	}}
	r := e.runWithRunner([]string{"exec", "alpha", "--doc", filepath.Join(e.workDir, "missing.md"), "fix it"}, nil, noChild(t))

	assert.Equal(t, exitUsage, r.code)
	assert.Contains(t, r.stderr, "--doc")
	select {
	case <-canceled:
	default:
		t.Error("the probe must be stopped before agrouter exits")
	}
}

func TestApp_DecisionNeverChecksReadiness(t *testing.T) {
	e := newEnv(t)
	e.globalConfig(strings.ReplaceAll(syntheticCLIs(t), helperCommand(t), filepath.Join(t.TempDir(), "no-such-cli")) +
		availability("unknown = block"))
	doc := filepath.Join(e.workDir, "doc.md")
	require.NoError(t, os.WriteFile(doc, []byte("# project\n"), 0o600))
	e.checker = &mocks.ReadinessCheckerMock{CheckFunc: func(context.Context, config.CLI) readiness.Report {
		t.Error("decision mode must not check readiness")
		return readiness.Report{}
	}}
	e.jev.pick = "fast@low"
	r := e.run([]string{"--doc", doc, "fix it"}, nil)

	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "alpha", decision(t, r.stdout)["cli"])
}

func TestApp_ExecBlockedAcrossInvocations(t *testing.T) {
	e := newEnv(t)
	e.globalConfig(syntheticCLIs(t) + usageCheck("error_message = Limit reached"))
	blocked := true
	checker := reportChecker(func(cli config.CLI) readiness.Report {
		if blocked {
			return withQuota(cli, free(readiness.WindowFiveHour), exhausted(readiness.WindowWeekly, 24*time.Hour))
		}
		return readyReport(cli)
	})
	e.checker = checker
	e.jev.pick = "fast@high"

	const line = "agrouter: routing skipped: alpha subscription quota exhausted; routing provider was not called; child CLI was not started\n" +
		"agrouter: Limit reached; weekly subscription quota exhausted; resets at 2026-10-14T12:00:00Z\n"
	for i := range 3 {
		r := e.runWithRunner([]string{"exec", "alpha", "fix it"}, nil, noChild(t))
		assert.Equal(t, runner.ExitStartFailure, r.code, "retry %d", i)
		assert.Equal(t, line, r.stderr, "retry %d", i)
		assert.Len(t, checker.CheckCalls(), i+1, "every invocation probes afresh")
	}
	assert.Empty(t, e.jev.requests(), "no Jev request while the block persists")

	blocked = false
	r := e.run([]string{"exec", "alpha", "fix it"}, nil)
	require.Equal(t, 0, r.code, r.stderr)
	assert.Len(t, checker.CheckCalls(), 4)
	assert.NotEmpty(t, e.jev.requests(), "routing resumes once the probe reports headroom")
	assert.Equal(t, "fast-1", selectionLog(t, r.stderr)["model"])
}

func TestApp_DecisionIndependentOfAvailability(t *testing.T) {
	blocking := availability("unknown = block") +
		usageCheck("error_message = Limit reached", "args = [\""+helperProbeArg+"\"]")
	t.Setenv(helperProbe, `{"schema":"agrouter.readiness/v1","auth":{"status":"unavailable","reason":"auth_failed"}}`)

	run := func(t *testing.T, extra string, argv ...string) (result, []string) {
		e := newEnv(t)
		e.globalConfig(syntheticCLIs(t) + extra)
		e.checker = readiness.Checker{Dir: e.workDir}
		e.jev.pick = "fast@high"
		return e.runWithRunner(append(argv, "fix it"), nil, noChild(t)), e.jev.requests()
	}
	plain, plainRequests := run(t, "")
	gated, gatedRequests := run(t, blocking)
	execGated, execRequests := run(t, blocking, "exec", "alpha")

	assert.Equal(t, routingSkipped("authentication failed")+"agrouter: alpha unavailable: auth_failed\n",
		execGated.stderr, "the same config blocks exec")
	assert.Empty(t, execRequests)

	require.Equal(t, 0, plain.code, plain.stderr)
	assert.Equal(t, plain, gated, "availability config never changes a decision")
	assert.Equal(t, plainRequests, gatedRequests)
	assert.Equal(t, "alpha", decision(t, gated.stdout)["cli"])
}

func TestApp_ExecPreflightWithJSONHelper(t *testing.T) {
	probe := func(weekly string) string {
		return `{"schema":"agrouter.readiness/v1","auth":{"status":"available"},"quota":[` +
			`{"window":"five_hour","status":"available"},` + weekly + `]}`
	}
	tests := []struct {
		name   string
		output string
		code   int
		stderr string
	}{
		{name: "ready", output: probe(`{"window":"weekly","status":"available"}`)},
		{name: "weekly exhausted", code: runner.ExitStartFailure,
			output: probe(`{"window":"weekly","status":"unavailable","reason":"quota_exhausted","reset_at":"2026-10-14T00:00:00Z"}`),
			stderr: routingSkipped("subscription quota exhausted") +
				"agrouter: Limit reached; weekly subscription quota exhausted; resets at 2026-10-14T00:00:00Z\n"},
		{name: "malformed output", output: "not json", stderr: "agrouter: warning: alpha availability unknown: probe_malformed\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.globalConfig(syntheticCLIs(t) + usageCheck("error_message = Limit reached", "args = [\""+helperProbeArg+"\"]"))
			e.checker = readiness.Checker{Dir: e.workDir}
			t.Setenv(helperProbe, tc.output)
			r := e.run([]string{"exec", "alpha", "fix it", "--", "--model", "fast-1", "--effort", "low"}, nil)

			assert.Equal(t, tc.code, r.code, r.stderr)
			if tc.code != 0 {
				assert.Equal(t, tc.stderr, r.stderr)
				return
			}
			assert.True(t, strings.HasPrefix(r.stderr, tc.stderr+selectionPrefix), r.stderr)
			argv, _, _ := e.child()
			assert.NotContains(t, argv, helperProbeArg, "the child is the real run, not the probe")
		})
	}
}

// controlPeer is the fake Claude control peer: for each control request on stdin it answers with the
// reply the fixture at $AGROUTER_HELPER_CONTROL holds for the request's subtype. The fixture lines are
// {"on": subtype, "reply": response} and are shared with the pkg/readiness tests.
func controlPeer() int {
	data, err := os.ReadFile(os.Getenv(helperControl))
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
	out := json.NewEncoder(os.Stdout)
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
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
		response := map[string]any{"request_id": req.RequestID}
		maps.Copy(response, reply)
		_ = out.Encode(map[string]any{"type": "control_response", "response": response})
	}
	return 0
}

// controlFixture is the path of a synthetic control fixture of pkg/readiness.
func controlFixture(t *testing.T, name string) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "pkg", "readiness", "testdata", "control", name+".jsonl"))
	require.NoError(t, err)
	return path
}

// the control probe's replies decide the exec preflight through the real checker: a reply that proves
// the quota runs silently, an unproven one warns under allow and stops with exit 2 under block
func TestApp_ExecPreflightWithControlProbe(t *testing.T) {
	const (
		notReported = "agrouter: warning: alpha availability unknown: not_reported\n"
		unverified  = "agrouter: alpha availability unverified: not_reported"
	)
	tests := []struct {
		name    string
		fixture string
		warning string // the warning under allow; empty for none
		blocked string // the block line under block; empty when the run proceeds
	}{
		{name: "max shape", fixture: "max_shape"},
		{name: "unmapped kind changes nothing", fixture: "limits_unmapped_kind"},
		{name: "rate_limits null with rate_limits_available", fixture: "rate_limits_null_available",
			warning: notReported, blocked: unverified},
		{name: "weekly from limits only", fixture: "limits_weekly_only", warning: notReported, blocked: unverified},
		{name: "no readable window", fixture: "missing_windows", warning: notReported, blocked: unverified},
		{name: "rate_limits_available key missing", fixture: "no_windows_marker_missing",
			warning: "agrouter: warning: alpha availability unknown: probe_malformed\n",
			blocked: "agrouter: alpha availability unverified: probe_malformed"},
		{name: "source conflict", fixture: "limits_conflict",
			warning: "agrouter: warning: alpha availability unknown: evidence_invalid\n",
			blocked: "agrouter: alpha availability unverified: evidence_invalid"},
	}
	for _, tc := range tests {
		for _, unknown := range []string{"allow", "block"} {
			t.Run(tc.name+"/"+unknown, func(t *testing.T) {
				e := newEnv(t)
				e.globalConfig(syntheticCLIs(t) + availability("checks = usage", "unknown = "+unknown) +
					"\n[cli.alpha.availability.usage]\ntransport = sdk-control-usage-v1\nargs = [\"" + helperControlArg + "\"]\n")
				e.checker = readiness.Checker{Dir: e.workDir}
				t.Setenv(helperControl, controlFixture(t, tc.fixture))
				r := e.run([]string{"exec", "alpha", "fix it", "--", "--model", "fast-1", "--effort", "low"}, nil)

				switch {
				case unknown == "block" && tc.blocked != "":
					assert.Equal(t, exitUsage, r.code, r.stderr)
					assert.Empty(t, r.stdout)
					assert.Equal(t, routingSkipped("availability unverified")+tc.blocked+"\n", r.stderr)
					assert.Empty(t, e.jev.requests(), "no classifier request")
				case tc.warning != "":
					require.Equal(t, 0, r.code, r.stderr)
					assert.True(t, strings.HasPrefix(r.stderr, tc.warning+selectionPrefix), r.stderr)
				default:
					require.Equal(t, 0, r.code, r.stderr)
					assert.True(t, strings.HasPrefix(r.stderr, selectionPrefix), "no warning: %s", r.stderr)
					assert.NotContains(t, r.stderr, "warning")
				}
			})
		}
	}
}

func TestQuotaLine(t *testing.T) {
	reset := testNow.In(time.FixedZone("x", 3*3600))
	withChecks := func(checks ...config.Check) config.CLI {
		return config.CLI{Name: "alpha", Availability: &config.Availability{Checks: checks}}
	}
	tests := []struct {
		name string
		cli  config.CLI
		v    readiness.Verdict
		want string
	}{
		{name: "no availability section", cli: config.CLI{Name: "alpha"}, v: readiness.Verdict{Windows: []string{readiness.WindowWeekly}},
			want: "agrouter: weekly subscription quota exhausted"},
		{name: "account denial without a window", cli: withChecks(config.Check{Name: "usage", ErrorMessage: "Limit"}),
			v: readiness.Verdict{Check: "usage"}, want: "Limit; subscription quota exhausted"},
		{name: "whitespace preserved, reset in UTC", cli: withChecks(config.Check{Name: "usage", ErrorPrefix: "WARN  ", ErrorMessage: " x "}),
			v:    readiness.Verdict{Check: "usage", Windows: []string{readiness.WindowFiveHour}, ResetAt: reset},
			want: "WARN   x ; five-hour subscription quota exhausted; resets at 2026-10-13T12:00:00Z"},
		{name: "the blocking check's wording, not another's",
			cli: withChecks(config.Check{Name: "usage", ErrorPrefix: "A: ", ErrorMessage: "usage hit"},
				config.Check{Name: "limits", ErrorPrefix: "B: ", ErrorMessage: "limits hit"}),
			v: readiness.Verdict{Check: "limits", Windows: []string{readiness.WindowWeekly}}, want: "B: limits hit; weekly subscription quota exhausted"},
		{name: "a check no longer configured falls back to the default prefix",
			cli: withChecks(config.Check{Name: "usage", ErrorPrefix: "A: ", ErrorMessage: "usage hit"}),
			v:   readiness.Verdict{Check: "gone", Windows: []string{readiness.WindowWeekly}}, want: "agrouter: weekly subscription quota exhausted"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, quotaLine(tc.cli, tc.v))
		})
	}
}

func TestPreflightBlock(t *testing.T) {
	cli := config.CLI{Name: "alpha"}
	tests := []struct {
		name   string
		v      readiness.Verdict
		code   int
		reason string
		line   string
	}{
		{name: "quota", v: readiness.Verdict{Status: readiness.StatusUnavailable, Dimension: readiness.DimensionQuota,
			Windows: []string{readiness.WindowWeekly}}, code: runner.ExitStartFailure, reason: "subscription quota exhausted",
			line: "agrouter: weekly subscription quota exhausted"},
		{name: "executable", v: readiness.Verdict{Status: readiness.StatusUnavailable, Dimension: readiness.DimensionExecutable,
			Reason: readiness.ReasonExecutableMissing}, code: runner.ExitStartFailure, reason: "executable missing",
			line: "agrouter: alpha unavailable: executable_missing"},
		{name: "auth", v: readiness.Verdict{Status: readiness.StatusUnavailable, Dimension: readiness.DimensionAuth,
			Reason: readiness.ReasonAuthFailed}, code: runner.ExitStartFailure, reason: "authentication failed",
			line: "agrouter: alpha unavailable: auth_failed"},
		{name: "capability", v: readiness.Verdict{Status: readiness.StatusUnavailable, Dimension: readiness.DimensionCapability,
			Reason: readiness.ReasonUnsupportedModel}, code: runner.ExitStartFailure, reason: "model not supported",
			line: "agrouter: alpha unavailable: unsupported_model"},
		{name: "unverified", v: readiness.Verdict{Status: readiness.StatusUnknown, Dimension: readiness.DimensionQuota,
			Reason: readiness.ReasonProbeThrottled}, code: exitUsage, reason: "availability unverified",
			line: "agrouter: alpha availability unverified: probe_throttled"},
		{name: "a dimension without its own wording", v: readiness.Verdict{Status: readiness.StatusUnavailable,
			Dimension: "other", Reason: "x"}, code: runner.ExitStartFailure, reason: "unavailable",
			line: "agrouter: alpha unavailable: x"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := preflightBlock(cli, tc.v)

			assert.Equal(t, tc.code, err.code)
			assert.Equal(t, tc.line, err.line)
			assert.Equal(t, tc.line, err.Error())
			assert.Equal(t, routingSkipped(tc.reason), err.routingSkipped()+"\n")
			assert.Equal(t, runSkipped(tc.reason), err.runSkipped()+"\n")
		})
	}
}

func TestPreflightErrors_ErrorAndCode(t *testing.T) {
	blocks := preflightErrors{
		{line: "agrouter: alpha unavailable: auth_failed", code: runner.ExitStartFailure, cli: "alpha"},
		{line: "agrouter: beta availability unverified: probe_throttled", code: exitUsage, cli: "beta"},
	}

	assert.Equal(t, "agrouter: alpha unavailable: auth_failed\nagrouter: beta availability unverified: probe_throttled", blocks.Error())
	assert.Equal(t, runner.ExitStartFailure, blocks.code(), "the exit code is the first block's")
}
