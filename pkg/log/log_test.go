package log

import (
	"bytes"
	"strings"
	"testing"

	logrus "github.com/sirupsen/logrus"
)

// capture redirects the logrus output to a buffer for the duration of the test
func capture(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	logger := logrus.StandardLogger()
	oldOut, oldFormatter := logger.Out, logger.Formatter
	logger.SetOutput(&buf)
	logger.SetFormatter(&logrus.TextFormatter{DisableTimestamp: true, DisableColors: true})
	t.Cleanup(func() {
		logger.SetOutput(oldOut)
		logger.SetFormatter(oldFormatter)
	})
	return &buf
}

func TestLevels(t *testing.T) {
	buf := capture(t)

	Info("an info")
	Infof("formatted %v", "info")
	Warn("a warning")
	Warnf("formatted %v", "warning")
	Error("an error")
	Errorf("formatted %v", "error")

	out := buf.String()
	for _, want := range []string{
		`level=info msg="an info"`,
		`level=info msg="formatted info"`,
		`level=warning msg="a warning"`,
		`level=warning msg="formatted warning"`,
		`level=error msg="an error"`,
		`level=error msg="formatted error"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("log output is missing %q:\n%s", want, out)
		}
	}
}

func TestWithValues(t *testing.T) {
	buf := capture(t)

	InfoWithValues("started", map[string]interface{}{"experiment": "pod-delete"})
	ErrorWithValues("failed", map[string]interface{}{"experiment": "pod-delete"})

	out := buf.String()
	if !strings.Contains(out, `level=info msg=started experiment=pod-delete`) {
		t.Errorf("missing the info entry with its values:\n%s", out)
	}
	if !strings.Contains(out, `level=error msg=failed experiment=pod-delete`) {
		t.Errorf("missing the error entry with its values:\n%s", out)
	}
}

func TestFatalExitsWithOne(t *testing.T) {
	buf := capture(t)
	exitCode := 0
	oldExit := logrus.StandardLogger().ExitFunc
	logrus.StandardLogger().ExitFunc = func(code int) { exitCode = code }
	t.Cleanup(func() { logrus.StandardLogger().ExitFunc = oldExit })

	Fatal("cannot continue")
	if exitCode != 1 {
		t.Errorf("Fatal exit code = %d, want 1", exitCode)
	}
	exitCode = 0
	Fatalf("cannot continue: %v", nil)
	if exitCode != 1 {
		t.Errorf("Fatalf exit code = %d, want 1", exitCode)
	}
	if out := buf.String(); !strings.Contains(out, "level=fatal") || !strings.Contains(out, "cannot continue") {
		t.Errorf("unexpected fatal output:\n%s", out)
	}
}
