package corpus

import (
	"path/filepath"
	"testing"
)

// The declaration is checked on every go test run; the pipeline run needs -tags corpus.
func TestManifestDeclaresCorpus(t *testing.T) {
	m, err := Load(filepath.Join("..", "..", "testdata", "corpus", "manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	completed, rejected := 0, 0
	for _, c := range m.Cases {
		if c.Expect == ExpectCompleted {
			completed++
		} else {
			rejected++
		}
	}
	t.Logf("%d cases: %d expect completed, %d expect rejected", len(m.Cases), completed, rejected)
}

func TestGate(t *testing.T) {
	ok := make([]Result, 0, MinCases)
	for i := 0; i < MinCases; i++ {
		ok = append(ok, Result{ID: string(rune('a' + i%26)), Expect: ExpectCompleted, Outcome: ExpectCompleted, Pass: true})
	}
	if err := Summarize(ok).GateError(); err != nil {
		t.Fatalf("all pass: %v", err)
	}
	falseOK := append(append([]Result(nil), ok...), Result{ID: "x", Expect: ExpectRejected, Outcome: ExpectCompleted})
	if Summarize(falseOK).GateError() == nil {
		t.Fatal("a false completed must fail the gate")
	}
	low := append([]Result(nil), ok...)
	for i := 0; i < 3; i++ {
		low[i].Pass, low[i].Outcome = false, ExpectRejected
	}
	if Summarize(low).GateError() == nil {
		t.Fatal("47/50 completed must fail the 95% gate")
	}
}

func TestEncodeCue(t *testing.T) {
	for _, enc := range []string{"utf-8", "utf-8-bom", "utf-16le-bom", "utf-16be-bom", "utf-16le-nobom", "windows-1252", "iso-8859-1"} {
		if _, err := EncodeCue("TITLE \"Caf\u00e9\"\n", enc, "crlf"); err != nil {
			t.Fatalf("%s: %v", enc, err)
		}
	}
	if b, err := EncodeCue("TITLE \"\u65e5\u672c\"\n", "shift-jis", "lf"); err != nil || len(b) != len("TITLE \"\"\n")+4 {
		t.Fatalf("shift-jis: %v %x", err, b)
	}
}
