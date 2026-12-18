package transport

import (
	"bytes"
	"log"
	"os"
	"testing"
)

func TestLogLevels(t *testing.T) {
	cfg, logger, out, stderr := Config, Logger, os.Stdout, os.Stderr
	defer func() { Config, Logger, os.Stdout, os.Stderr = cfg, logger, out, stderr }()
	for _, level := range []string{"info", "warn", "error"} {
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
		expectedOut, expectedErr, expectedFile := "", "Error: connection failed\n", "[ERROR] connection failed\n"
		if level != "error" {
			expectedErr = "Warning: late\n" + expectedErr
			expectedFile = "[WARN] late\n" + expectedFile
		}
		if level == "info" {
			expectedOut = "ready\n"
			expectedFile = "[INFO] ready\n" + expectedFile
		}
		if stdout.String() != expectedOut || errors.String() != expectedErr || file.String() != expectedFile {
			t.Fatalf("%s stdout=%q stderr=%q file=%q", level, stdout.String(), errors.String(), file.String())
		}
	}
}
