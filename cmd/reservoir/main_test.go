package main

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var bin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "reservoir")
	if err != nil {
		panic(err)
	}
	bin = filepath.Join(dir, "reservoir")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		fmt.Println(string(out))
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func call(t *testing.T, stdin string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	c := exec.Command(bin, args...)
	var o, e bytes.Buffer
	c.Stdin, c.Stdout, c.Stderr = strings.NewReader(stdin), &o, &e
	c.Run()
	return o.String(), e.String(), c.ProcessState.ExitCode()
}

func waves(rows int) string {
	var b strings.Builder
	b.WriteString("day,load,temp,note\n")
	for i := 0; i < rows; i++ {
		x := float64(i)
		fmt.Fprintf(&b, "d%d,%g,%g,ok\n", i, 50+10*math.Sin(x/5)*math.Cos(x/17), 20+5*math.Sin(x/9))
	}
	return b.String()
}

func write(t *testing.T, name, s string) string {
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTrainRunForecastInfo(t *testing.T) {
	data := write(t, "data.csv", waves(600))
	model := filepath.Join(t.TempDir(), "model.json")
	out, errs, code := call(t, "", "train", data, "--target", "load", "--units", "60", "-o", model)
	if code != 0 || !strings.Contains(out, "reservoir (60 units)") || !strings.Contains(out, "linear model") || !strings.Contains(out, "repeat the last value") {
		t.Fatalf("train: %d\n%s%s", code, out, errs)
	}
	out, errs, code = call(t, "", "run", model, data)
	if lines := strings.Count(out, "\n"); code != 0 || lines != 601 || !strings.HasPrefix(out, "load\n") {
		t.Errorf("run: code %d, %d lines, %s", code, lines, errs)
	}
	viaStdin, _, _ := call(t, waves(600), "run", model, "-")
	if viaStdin != out {
		t.Error("standard input gave another answer than the file")
	}
	out, errs, code = call(t, "", "forecast", model, data, "--steps=25")
	if lines := strings.Count(out, "\n"); code != 0 || lines != 26 {
		t.Errorf("forecast: code %d, %d lines, %s", code, lines, errs)
	}
	out, _, code = call(t, "", "info", model)
	if code != 0 || !strings.Contains(out, "load (1 row ahead)") || !strings.Contains(out, "can run on its own output") {
		t.Errorf("info: %d\n%s", code, out)
	}
	// Two inputs, one target: runs, but can't feed on itself.
	if out, errs, code = call(t, "", "train", "--quick", "--inputs", "load,temp", "--target=temp", "--horizon", "3", "-o", model, data); code != 0 {
		t.Fatalf("train two inputs: %s%s", out, errs)
	}
	if _, errs, code = call(t, "", "forecast", model, data); code != 1 || !strings.Contains(errs, "one row ahead") {
		t.Errorf("forecast with the wrong model: %d %s", code, errs)
	}
}

func TestBadInput(t *testing.T) {
	data := write(t, "data.csv", waves(600))
	short := write(t, "short.csv", waves(20))
	hole := write(t, "hole.csv", strings.Replace(waves(600), "d300,", "d300,,", 1))
	word := write(t, "word.csv", strings.Replace(waves(600), "\nd1,", "\nd1,x", 1))
	twice := write(t, "twice.csv", "a,a\n1,2\n")
	gap := write(t, "gap.csv", "a\n"+strings.Repeat("1\n", 99)+"\n"+strings.Repeat("2\n", 99))
	empty := write(t, "empty.csv", "")
	out := filepath.Join(t.TempDir(), "m.json")
	for _, tc := range []struct {
		args string
		code int
		says string
	}{
		{"", 2, "no command"}, {"dance", 2, "unknown command"},
		{"train " + data, 2, "--target"}, {"train " + data + " --target load", 2, "-o"},
		{"train " + data + " --target load -o", 2, "needs a value"},
		{"train --target load -o " + out, 2, "one data file"},
		{"train " + data + " --target load --units 0 -o " + out, 2, "--units"},
		{"train " + data + " --target load --units many -o " + out, 2, "--units"},
		{"train " + data + " --target load --speed 9 -o " + out, 2, "unknown option"},
		{"train " + data + " --target load --horizon 0 -o " + out, 2, "can't also be an input"},
		{"train " + data + " --target wind -o " + out, 1, "the columns are day, load"},
		{"train " + data + " --target note -o " + out, 1, "is not a number"},
		{"train " + data + " --target load --horizon 550 -o " + out, 1, "too few"},
		{"train " + short + " --target load -o " + out, 1, "too few"},
		{"train " + hole + " --target load -o " + out, 1, "wrong number of fields"},
		{"train " + word + " --target load -o " + out, 1, "line 3, column load"},
		{"train " + twice + " --target a -o " + out, 1, "two columns"},
		{"train " + gap + " --target a -o " + out, 1, "line 101 is blank"},
		{"train " + data + " --target load --inputs temp,,load -o " + out, 2, "empty"},
		{"train " + data + " --target load,load -o " + out, 2, "named twice"},
		{"train " + empty + " --target a -o " + out, 1, "empty"},
		{"train nowhere.csv --target a -o " + out, 1, "nowhere.csv"},
		{"run " + data + " " + data, 1, "not a readable model"},
		{"run " + data, 2, "a model file and a data file"},
		{"info nowhere.json", 1, "nowhere.json"},
	} {
		o, e, code := call(t, "", strings.Fields(tc.args)...)
		if code != tc.code || !strings.Contains(e, tc.says) || strings.Contains(e, "panic") || o != "" {
			t.Errorf("%q: code %d (want %d), says %q (want %q)", tc.args, code, tc.code, e, tc.says)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a failed command left a model file")
	}
}

func TestSpacesDontHideALeak(t *testing.T) {
	data := write(t, "data.csv", waves(300))
	_, e, code := call(t, "", "train", data, "--target", "load", "--inputs", "temp, load", "--horizon", "0", "-o", filepath.Join(t.TempDir(), "m.json"))
	if code != 2 || !strings.Contains(e, "can't also be an input") {
		t.Errorf("the target slipped in as an input: %d %s", code, e)
	}
}

func TestHeaderlessAndVersion(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&b, "%g\n", math.Sin(float64(i)/4))
	}
	m := filepath.Join(t.TempDir(), "m.json")
	if out, e, code := call(t, b.String(), "train", "-", "--target", "col1", "--units", "30", "-o", m); code != 0 {
		t.Errorf("a file without a header: %s%s", out, e)
	}
	if out, _, code := call(t, "", "version"); code != 0 || !strings.HasPrefix(out, "reservoir ") {
		t.Errorf("version: %d %q", code, out)
	}
	if out, _, code := call(t, "", "help"); code != 0 || !strings.Contains(out, "forecast") {
		t.Errorf("help: %d", code)
	}
}
