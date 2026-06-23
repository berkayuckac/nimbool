package nimbool

import (
	"strconv"
	"testing"
)

var sinkBool bool

func BenchmarkEnabled(b *testing.B) {
	flags := newBenchmarkFlags(b)
	const id ID = 512

	var enabled bool
	for i := 0; i < b.N; i++ {
		enabled = flags.Enabled(id)
	}
	sinkBool = enabled
}

func BenchmarkEnabledMiss(b *testing.B) {
	flags := newBenchmarkFlags(b)
	const id ID = 2048

	var enabled bool
	for i := 0; i < b.N; i++ {
		enabled = flags.Enabled(id)
	}
	sinkBool = enabled
}

func BenchmarkEnabledNegativeID(b *testing.B) {
	flags := newBenchmarkFlags(b)
	const id ID = -1

	var enabled bool
	for i := 0; i < b.N; i++ {
		enabled = flags.Enabled(id)
	}
	sinkBool = enabled
}

func BenchmarkEnabledParallel(b *testing.B) {
	flags := newBenchmarkFlags(b)
	const id ID = 512

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			sinkBool = flags.Enabled(id)
		}
	})
}

func BenchmarkEnabledProcessPercentage(b *testing.B) {
	flags, err := New([]byte(`{"0":50}`))
	if err != nil {
		b.Fatal(err)
	}

	var enabled bool
	for i := 0; i < b.N; i++ {
		enabled = flags.Enabled(0)
	}
	sinkBool = enabled
}

func BenchmarkEnabledForPercentage(b *testing.B) {
	flags, err := New([]byte(`{"0":50}`))
	if err != nil {
		b.Fatal(err)
	}
	const key = "user-123456789"

	var enabled bool
	for i := 0; i < b.N; i++ {
		enabled = flags.EnabledFor(0, key)
	}
	sinkBool = enabled
}

func BenchmarkEnabledRandomPercentage(b *testing.B) {
	flags, err := New([]byte(`{"0":50}`))
	if err != nil {
		b.Fatal(err)
	}

	var enabled bool
	for i := 0; i < b.N; i++ {
		enabled = flags.EnabledRandom(0)
	}
	sinkBool = enabled
}

func BenchmarkReplaceSmall(b *testing.B) {
	benchmarkReplace(b, newBenchmarkPayload(8, 1))
}

func BenchmarkReplaceLarge(b *testing.B) {
	benchmarkReplace(b, newBenchmarkPayload(1024, 1))
}

func BenchmarkReplaceSparse(b *testing.B) {
	benchmarkReplace(b, newBenchmarkPayload(64, 128))
}

func newBenchmarkFlags(b *testing.B) *Flags {
	b.Helper()

	flags, err := New(newBenchmarkPayload(1024, 1))
	if err != nil {
		b.Fatal(err)
	}
	return flags
}

func benchmarkReplace(b *testing.B, payload []byte) {
	b.Helper()

	flags, err := New([]byte(`{}`))
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := flags.Replace(payload); err != nil {
			b.Fatal(err)
		}
	}
}

func newBenchmarkPayload(count, step int) []byte {
	payload := make([]byte, 0, count*10)
	payload = append(payload, '{')
	for i := 0; i < count; i++ {
		if i > 0 {
			payload = append(payload, ',')
		}
		payload = append(payload, '"')
		payload = strconv.AppendInt(payload, int64(i*step), 10)
		if i%2 == 0 {
			payload = append(payload, `":100`...)
		} else {
			payload = append(payload, `":0`...)
		}
	}
	payload = append(payload, '}')
	return payload
}
