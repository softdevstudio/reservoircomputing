package demo

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
)

func call(t *testing.T, s *Session, name, args string, out any) {
	t.Helper()
	b, err := s.Call(name, []byte(args))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSweepZones(t *testing.T) {
	useful, chaotic := 0, 0
	for seed := 1; seed <= 8; seed++ {
		var ps []SweepPoint
		call(t, &Session{}, "sweep", fmt.Sprintf(`{"Units":50,"Seed":%d}`, seed), &ps)
		line := ""
		has := map[string]int{}
		for _, p := range ps {
			has[p.Zone]++
			line += fmt.Sprintf(" %.0f%s", p.Memory, p.Zone[:1])
		}
		t.Log(seed, line)
		if ps[0].Zone == "chaotic" {
			t.Error("a reservoir without links can't be chaotic")
		}
		if has["useful"] > 0 {
			useful++
		}
		if has["chaotic"] > 0 {
			chaotic++
		}
	}
	if useful != 8 || chaotic < 6 {
		t.Errorf("useful in %d of 8, chaotic in %d of 8", useful, chaotic)
	}
}

func TestBucket(t *testing.T) {
	s := &Session{}
	call(t, s, "tankNew", `{"Seed":1}`, nil)
	call(t, s, "tankTick", `{"Steps":3,"Taps":1}`, nil)
	if f := s.Frame(); len(f) != 1600 || f[15*40+10] == 0 {
		t.Error("the tap left no mark")
	}
	var r struct{ Accuracy, LastTap, GapList float64 }
	call(t, s, "learn", `{"A":[[300,300,600]],"B":[[600,300,300]],"Seed":1}`, &r)
	var y float64
	call(t, s, "name", `{"Gaps":[310,305,580]}`, &y)
	if r.Accuracy < 0.95 || y < 0.3 {
		t.Errorf("accuracy %.2f, score %.2f", r.Accuracy, y)
	}
}

func TestChaos(t *testing.T) {
	var r struct {
		ReservoirSteps, LinearSteps int
		Truth, Reservoir            [][]float64
	}
	call(t, &Session{}, "chaos", `{"Seed":3,"Units":200}`, &r)
	t.Log("steps", r.ReservoirSteps, r.LinearSteps)
	if r.ReservoirSteps <= r.LinearSteps || len(r.Truth) != 800 {
		t.Errorf("reservoir %d, linear %d", r.ReservoirSteps, r.LinearSteps)
	}
}

func TestYourData(t *testing.T) {
	var b strings.Builder
	b.WriteString("when,load\n")
	for i := 0; i < 800; i++ {
		x := float64(i)
		v := 50 + 10*math.Sin(x/6) + 4*math.Sin(x/2.5) + 0.2*math.Sin(x*x)
		if i == 500 {
			v += 12
		}
		fmt.Fprintf(&b, "t%d,%g\n", i, v)
	}
	csv, _ := json.Marshal(b.String())
	s := &Session{}
	var c struct {
		Columns []string
		Rows    int
	}
	call(t, s, "columns", `{"CSV":`+string(csv)+`}`, &c)
	if len(c.Columns) != 1 || c.Columns[0] != "load" || c.Rows != 800 {
		t.Errorf("columns: %+v", c)
	}
	var r struct {
		Model     string
		Surprises []struct{ Row int }
		Verdict   string
		Predicted [][]float64
	}
	call(t, s, "train", `{"CSV":`+string(csv)+`,"Target":["load"],"Horizon":1,"Units":80,"Seed":1}`, &r)
	if len(r.Surprises) == 0 || r.Surprises[0].Row != 500 {
		t.Errorf("the planted fault is in row 500, got %v", r.Surprises)
	}
	m, _ := json.Marshal(r.Model)
	var out [][]float64
	call(t, s, "run", `{"Model":`+string(m)+`,"CSV":`+string(csv)+`}`, &out)
	for i := range r.Predicted {
		if out[i][0] != r.Predicted[i][0] {
			t.Fatalf("row %d: the downloaded model answers differently", i)
		}
	}
}

func TestBadCalls(t *testing.T) {
	for _, c := range [][2]string{
		{"nothing", `{}`}, {"learn", `{`}, {"learn", `{"A":[],"B":[]}`}, {"name", `{"Gaps":[300]}`},
		{"tankTick", `{"Steps":1}`}, {"twinStep", `{"Steps":1}`}, {"twinNew", `{"Units":0}`}, {"twinNew", `{"Units":100000}`},
		{"twinNew", `{"Units":10,"Radius":99}`}, {"sweep", `{"Units":5000}`}, {"sweep", `{"Units":0}`}, {"chaos", `{"Units":-1}`}, {"chaos", `{"Units":9999}`},
		{"columns", `{"CSV":""}`}, {"columns", `{"CSV":"a,b\nx,y\n"}`}, {"train", `{"CSV":"a\n1\n2\n","Target":["a"],"Horizon":1,"Units":10}`},
		{"train", `{"CSV":"a\n1\n2\n","Target":[],"Horizon":1,"Units":10}`}, {"train", `{"CSV":"a\n1\n","Target":["a"],"Horizon":-4,"Units":10}`},
		{"run", `{"Model":"{}","CSV":"a\n1\n"}`},
	} {
		out, err := (&Session{}).Call(c[0], []byte(c[1]))
		if err == nil {
			t.Errorf("%s %s gave %s", c[0], c[1], out)
		} else if strings.Contains(err.Error(), "bug") {
			t.Errorf("%s %s: %v", c[0], c[1], err)
		}
	}
}
