package transport

import (
	"bytes"
	"log"
	"os"
	"regexp"
	"testing"
)

func TestLogLevels(t *testing.T) {
	cfg, logger, out, stderr := Config, Logger, os.Stdout, os.Stderr
	defer func() { Config, Logger, os.Stdout, os.Stderr = cfg, logger, out, stderr }()
	for _, level := range []string{"debug", "info", "warn", "error"} {
		Config.LogLevel = level
		Config.LogColor = true
		var file bytes.Buffer
		Logger = log.New(&file, "", 0)
		var stdout, errors bytes.Buffer
		capture := func() *os.File {
			f, err := os.CreateTemp(t.TempDir(), "logs")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { f.Close() })
			return f
		}
		os.Stdout, os.Stderr = capture(), capture()
		Debug("packet")
		Info("ready")
		Warn("late")
		Error("connection %s", "failed")
		for f, b := range map[*os.File]*bytes.Buffer{os.Stdout: &stdout, os.Stderr: &errors} {
			if _, err := f.Seek(0, 0); err != nil {
				t.Fatal(err)
			}
			if _, err := b.ReadFrom(f); err != nil {
				t.Fatal(err)
			}
		}
		stamp := regexp.MustCompile(`(?m)^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\.\d{3} `)
		expectedOut, expectedErr := "", "[ERROR] connection failed\n"
		if level != "error" {
			expectedErr = "[WARN]  late\n" + expectedErr
		}
		if level == "info" || level == "debug" {
			expectedOut = "[INFO]  ready\n"
		}
		if level == "debug" {
			expectedOut = "[DEBUG] packet\n" + expectedOut
		}
		if stamp.ReplaceAllString(stdout.String(), "") != expectedOut || stamp.ReplaceAllString(errors.String(), "") != expectedErr || stdout.String()+errors.String() != file.String() || !stamp.Match(file.Bytes()) {
			t.Fatalf("%s stdout=%q stderr=%q file=%q", level, stdout.String(), errors.String(), file.String())
		}
	}
}
