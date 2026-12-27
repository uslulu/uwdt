package backend

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var lastReport string

func BenchmarkSupportReport(b *testing.B) {
	s := NewTestStore(b)
	a := App{store: s, bridge: NewBridge(context.Background(), s, nil)}
	data := strings.Repeat("[12:00:00] [INFO] [XRAY] DNS lookup timeout "+strings.Repeat("x", 83)+"\n", 32768)
	if err := os.WriteFile(filepath.Join(s.baseDir, "logs", "sample.log"), []byte(data), 0600); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		lastReport = a.GenerateReport()
	}
	b.ReportMetric(float64(len(lastReport)), "output-B")
}
