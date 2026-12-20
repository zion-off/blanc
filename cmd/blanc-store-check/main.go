package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/store/storetest"
)

const (
	exitOK        = 0
	exitFailure   = 1
	exitUsage     = 2
	exitCancelled = 130

	defaultTimeout = 5 * time.Minute

	noCasesMatched = "blanc-store-check: --run matched no cases; try 'blanc-store-check --help'"

	// runnerFailed is the exit status of the test runner when cases
	// failed and it ran to the end; any other non-zero status means it
	// stopped early, by a panic or the timeout.
	runnerFailed = 1
)

var version = "dev"

const usage = `Usage: blanc-store-check [-v] [--run REGEX] [--option KEY=VALUE]... [--timeout DURATION] COMMAND [ARG]...
       blanc-store-check --list [--run REGEX]

Runs blanc's store conformance suite against a backend program that speaks the
blanc store protocol (see docs/store-protocol.md). Every case starts the
program afresh, as blanc would, and gives it an empty data location.

  -v, --verbose          show backend logs and the output of passing cases
      --run REGEX        only run cases whose name matches REGEX
      --option KEY=VALUE store option sent to the backend; may be repeated
      --timeout DURATION give up on the whole run after DURATION (default 5m0s)
      --list             print the names of the cases --run selects, one per
                         line, and exit without starting a backend
  -h, --help             show this help
      --version          show the version

Notes:
  Each case gets a new empty directory and its location is passed to the
  backend as the option scratch_dir. A backend that keeps data on disk should
  store it there when the option is present. Use --option for everything else
  (connection strings and so on); scratch_dir cannot be overridden.
  Options that blanc itself consumes (max_restarts, request_timeout) are honoured.

Exit status: 0 all cases passed, 1 a case or the run failed, 2 usage error, 130 interrupted.

Examples:
  blanc-store-check ./blanc-store-sqlite
  blanc-store-check --list
  blanc-store-check -v --run '^(items|feed)$' blanc-store-postgres
  blanc-store-check --option dsn=postgres://localhost/blanc_test blanc-store-postgres
  blanc-store-check python3 ./my_backend.py
`

func main() {
	if raw := os.Getenv(childEnv); raw != "" {
		runChild(raw)
		return
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

type options struct {
	verbose bool
	list    bool
	pattern string
	timeout time.Duration
	child   childConfig
}

type usageError struct{ message string }

func (e usageError) Error() string { return e.message }

func run(args []string, stdout, stderr io.Writer) int {
	opts, help, err := parseArgs(args)
	switch {
	case help == helpUsage:
		fmt.Fprint(stdout, usage)
		return exitOK
	case help == helpVersion:
		fmt.Fprintf(stdout, "blanc-store-check %s\n", version)
		return exitOK
	case err != nil:
		fmt.Fprintf(stderr, "blanc-store-check: %v; try 'blanc-store-check --help'\n", err)
		return exitUsage
	case opts.list:
		return listCases(opts.pattern, stdout, stderr)
	}
	return execute(opts, stdout, stderr)
}

type helpRequest int

const (
	helpNone helpRequest = iota
	helpUsage
	helpVersion
)

func parseArgs(args []string) (options, helpRequest, error) {
	fs := pflag.NewFlagSet("blanc-store-check", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.SetInterspersed(false)
	var (
		opts     options
		pairs    []string
		wantHelp bool
		wantVer  bool
	)
	fs.BoolVarP(&opts.verbose, "verbose", "v", false, "")
	fs.BoolVar(&opts.list, "list", false, "")
	fs.StringVar(&opts.pattern, "run", "", "")
	fs.StringArrayVar(&pairs, "option", nil, "")
	fs.DurationVar(&opts.timeout, "timeout", defaultTimeout, "")
	fs.BoolVarP(&wantHelp, "help", "h", false, "")
	fs.BoolVar(&wantVer, "version", false, "")
	if err := fs.Parse(args); err != nil {
		return opts, helpNone, usageError{strings.TrimPrefix(err.Error(), "pflag: ")}
	}
	switch {
	case wantHelp:
		return opts, helpUsage, nil
	case wantVer:
		return opts, helpVersion, nil
	}
	return finishOptions(opts, pairs, fs.Args())
}

func finishOptions(opts options, pairs, rest []string) (options, helpRequest, error) {
	if len(rest) == 0 && !opts.list {
		return opts, helpNone, usageError{"missing COMMAND"}
	}
	if _, err := regexp.Compile(opts.pattern); err != nil {
		return opts, helpNone, usageError{fmt.Sprintf("--run %q is not a valid regular expression: %v", opts.pattern, err)}
	}
	if opts.timeout <= 0 {
		return opts, helpNone, usageError{"--timeout must be positive"}
	}
	parsed := map[string]string{}
	for _, pair := range pairs {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || key == "" {
			return opts, helpNone, usageError{fmt.Sprintf("--option %q must look like KEY=VALUE", pair)}
		}
		if key == scratchOpt {
			return opts, helpNone, usageError{scratchOpt + " is set by blanc-store-check for every case and cannot be overridden"}
		}
		parsed[key] = value
	}
	if len(rest) > 0 {
		opts.child = childConfig{Command: rest[0], Args: rest[1:], Options: parsed, Verbose: opts.verbose}
	}
	return opts, helpNone, nil
}

// listCases prints the names of the cases pattern selects, all of them
// for an empty pattern.
func listCases(pattern string, stdout, stderr io.Writer) int {
	matcher := regexp.MustCompile(pattern)
	listed := 0
	for _, name := range storetest.CaseNames() {
		if matcher.MatchString(name) {
			fmt.Fprintln(stdout, name)
			listed++
		}
	}
	if listed == 0 {
		fmt.Fprintln(stderr, noCasesMatched)
		return exitUsage
	}
	return exitOK
}

func execute(opts options, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rep := reporter{out: stdout, verbose: opts.verbose}
	suite := suiteRun{Child: opts.child, Pattern: casePattern(opts.pattern), Timeout: opts.timeout, Stderr: runnerStderr(opts.verbose, stderr)}
	start := time.Now()
	outcome, err := suite.execute(ctx, rep.caseDone)
	if err != nil {
		fmt.Fprintf(stderr, "blanc-store-check: %v\n", err)
		return exitFailure
	}
	return conclude(ctx, rep, outcome, time.Since(start), stderr)
}

func runnerStderr(verbose bool, stderr io.Writer) io.Writer {
	if verbose {
		return stderr
	}
	return io.Discard
}

func casePattern(user string) string {
	if user == "" {
		return "^" + suiteName + "$"
	}
	return "^" + suiteName + "$/" + user
}

func conclude(ctx context.Context, rep reporter, o suiteOutcome, took time.Duration, stderr io.Writer) int {
	counts := tallyOf(o.Cases)
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		fmt.Fprintln(stderr, "blanc-store-check: interrupted")
		return exitCancelled
	case len(o.Cases) == 0 && o.ExitCode == 0:
		fmt.Fprintln(stderr, noCasesMatched)
		return exitUsage
	case o.ExitCode != 0 && (counts.failed == 0 || o.ExitCode != runnerFailed):
		rep.suiteFailure(o)
		rep.summary(counts, took)
		return exitFailure
	}
	rep.summary(counts, took)
	if counts.failed > 0 {
		return exitFailure
	}
	return exitOK
}
