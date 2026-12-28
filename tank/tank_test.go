package tank

import (
	"math"
	"testing"
)

func TestWaterStaysCalmAndLevel(t *testing.T) {
	w := New(1)
	w.Tap(10, 10)
	last := math.Inf(1)
	for i := 0; i < 3000; i++ {
		w.Step()
		sum := 0.0
		for _, h := range w.Heights() {
			sum += h
		}
		if math.Abs(sum) > 1e-9 {
			t.Fatalf("step %d: water appeared or vanished (%g)", i, sum)
		}
		if e := w.Energy(); e > last*(1+1e-9)+1e-15 {
			t.Fatalf("step %d: energy rose from %g to %g", i, last, e)
		} else {
			last = e
		}
	}
	if last > 1e-6 {
		t.Errorf("ripples should die out, energy left %g", last)
	}
}

func TestTapsAtTheEdgeAreSafe(t *testing.T) {
	w := New(1)
	for _, p := range [][2]int{{-5, -5}, {0, 0}, {Size, Size}, {1000, 3}} {
		w.Tap(p[0], p[1])
	}
	w.Step()
}

func TestListenerTellsRhythmsApart(t *testing.T) {
	// Both end on the same gap, so the last gap alone gives nothing away.
	a, b := Rhythm{300, 600, 300}, Rhythm{600, 300, 300}
	l, err := Learn([]Rhythm{a}, []Rhythm{b}, 3)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("tank %.3f, last gap only %.3f, gap list %.3f", l.Accuracy, l.LastGap, l.GapList)
	if l.Accuracy < 0.97 {
		t.Errorf("tank accuracy %.3f, want at least 0.97", l.Accuracy)
	}
	if l.LastGap > 0.6 {
		t.Errorf("the last gap alone should be close to chance, got %.3f", l.LastGap)
	}
	sa, _ := l.Name(Rhythm{310, 590, 305})
	sb, _ := l.Name(Rhythm{590, 310, 305})
	if sa < 0.3 || sb > -0.3 {
		t.Errorf("fresh taps: A gave %.2f, B gave %.2f", sa, sb)
	}
}

func TestSameRhythmTwiceIsChance(t *testing.T) {
	a := Rhythm{300, 300, 600}
	l, err := Learn([]Rhythm{a}, []Rhythm{a}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if l.Accuracy > 0.65 {
		t.Errorf("identical rhythms can't be told apart, yet accuracy is %.3f", l.Accuracy)
	}
}

func TestBadRhythms(t *testing.T) {
	ok := Rhythm{300}
	for _, bad := range []Rhythm{{}, {10}, {math.NaN()}, {5000}, make(Rhythm, 40)} {
		if _, err := Learn([]Rhythm{ok}, []Rhythm{bad}, 1); err == nil {
			t.Errorf("%v was accepted", bad)
		}
	}
	if _, err := Learn(nil, []Rhythm{ok}, 1); err == nil {
		t.Error("an empty side was accepted")
	}
}
