package nimbool

import (
	"strconv"
	"sync"
	"testing"
)

func TestNewLoadsJSONPayload(t *testing.T) {
	const (
		checkout ID = 1
		search   ID = 2
	)

	flags, err := New([]byte(`{"1":100,"2":0}`))
	if err != nil {
		t.Fatal(err)
	}

	if !flags.Enabled(checkout) {
		t.Fatal("checkout should be enabled")
	}
	if flags.Enabled(search) {
		t.Fatal("search should be disabled")
	}
}

func TestNewRejectsInvalidPayloads(t *testing.T) {
	tests := []struct {
		name    string
		payload string
	}{
		{name: "invalid JSON", payload: `{"0":`},
		{name: "null", payload: `null`},
		{name: "array", payload: `[100]`},
		{name: "named flag key", payload: `{"checkout":100}`},
		{name: "negative flag ID", payload: `{"-1":100}`},
		{name: "max flag ID", payload: `{"` + strconv.Itoa(maxInt()) + `":100}`},
		{name: "boolean value", payload: `{"0":true}`},
		{name: "fractional percentage", payload: `{"0":50.5}`},
		{name: "percentage above 100", payload: `{"0":101}`},
		{name: "negative percentage", payload: `{"0":-1}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := New([]byte(tt.payload)); err == nil {
				t.Fatal("expected New to fail")
			}
		})
	}
}

func TestZeroValueFlagsReadFalse(t *testing.T) {
	var flags Flags

	for _, id := range []ID{-1, 0, 1} {
		if flags.Enabled(id) {
			t.Fatalf("Enabled(%d) = true, want false", id)
		}
		if flags.EnabledFor(id, "user-1") {
			t.Fatalf("EnabledFor(%d) = true, want false", id)
		}
		if flags.EnabledRandom(id) {
			t.Fatalf("EnabledRandom(%d) = true, want false", id)
		}
	}
}

func TestEnabledKeepsPercentageDecisionUntilReplace(t *testing.T) {
	flags, err := New([]byte(`{"0":50}`))
	if err != nil {
		t.Fatal(err)
	}

	enabled := flags.Enabled(0)
	for i := 0; i < 1000; i++ {
		if flags.Enabled(0) != enabled {
			t.Fatal("Enabled should keep the same process-local decision until Replace")
		}
	}
}

func TestEnabledForUsesStableKeyedPercentage(t *testing.T) {
	flags, err := New([]byte(`{"0":50}`))
	if err != nil {
		t.Fatal(err)
	}

	enabledKey := findKeyFor(t, flags, 0, true)
	disabledKey := findKeyFor(t, flags, 0, false)

	for i := 0; i < 1000; i++ {
		if !flags.EnabledFor(0, enabledKey) {
			t.Fatal("EnabledFor should keep enabled key sticky")
		}
		if flags.EnabledFor(0, disabledKey) {
			t.Fatal("EnabledFor should keep disabled key sticky")
		}
	}
}

func TestEnabledRandomUsesPercentagePerLookup(t *testing.T) {
	flags, err := New([]byte(`{"0":50}`))
	if err != nil {
		t.Fatal(err)
	}

	var enabled, disabled bool
	for i := 0; i < 1000 && (!enabled || !disabled); i++ {
		if flags.EnabledRandom(0) {
			enabled = true
		} else {
			disabled = true
		}
	}

	if !enabled || !disabled {
		t.Fatal("50 percent flag should return both enabled and disabled over repeated lookups")
	}
}

func TestLookupModesHonorZeroAndHundred(t *testing.T) {
	flags, err := New([]byte(`{"0":0,"1":100}`))
	if err != nil {
		t.Fatal(err)
	}

	if flags.Enabled(0) || flags.EnabledFor(0, "user-1") || flags.EnabledRandom(0) {
		t.Fatal("0 percent flag should be disabled for every lookup mode")
	}
	if !flags.Enabled(1) || !flags.EnabledFor(1, "user-1") || !flags.EnabledRandom(1) {
		t.Fatal("100 percent flag should be enabled for every lookup mode")
	}
}

func TestReplacePublishesNewPayload(t *testing.T) {
	const (
		checkout ID = iota
		search
		newFlow
	)

	flags, err := New([]byte(`{"0":100,"1":0}`))
	if err != nil {
		t.Fatal(err)
	}

	if err := flags.Replace([]byte(`{"1":100,"2":100}`)); err != nil {
		t.Fatal(err)
	}

	if flags.Enabled(checkout) {
		t.Fatal("missing checkout flag should read false")
	}
	if !flags.Enabled(search) {
		t.Fatal("search should read true after replace")
	}
	if !flags.Enabled(newFlow) {
		t.Fatal("new flow should read true after replace")
	}
}

func TestLookupModesReturnFalseForMissingIDs(t *testing.T) {
	flags, err := New([]byte(`{"0":100}`))
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []ID{-1, 1} {
		if flags.Enabled(id) {
			t.Fatalf("Enabled(%d) = true, want false", id)
		}
		if flags.EnabledFor(id, "user-1") {
			t.Fatalf("EnabledFor(%d) = true, want false", id)
		}
		if flags.EnabledRandom(id) {
			t.Fatalf("EnabledRandom(%d) = true, want false", id)
		}
	}
}

func TestReplaceRejectsInvalidPayloadAndKeepsCurrentPayload(t *testing.T) {
	flags, err := New([]byte(`{"0":100,"1":0}`))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		payload string
	}{
		{name: "invalid JSON", payload: `{"0":`},
		{name: "invalid percentage", payload: `{"0":101}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := flags.Replace([]byte(tt.payload)); err == nil {
				t.Fatal("expected Replace to fail")
			}
			if !flags.Enabled(0) {
				t.Fatal("failed Replace should keep previously enabled flag")
			}
			if flags.Enabled(1) {
				t.Fatal("failed Replace should keep previously disabled flag")
			}
		})
	}
}

func TestConcurrentReplaceAndRead(t *testing.T) {
	flags, err := New([]byte(`{"0":100}`))
	if err != nil {
		t.Fatal(err)
	}
	const id ID = 0

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				_ = flags.Enabled(id)
				_ = flags.EnabledFor(id, "user-1")
				_ = flags.EnabledRandom(id)
			}
		}()
	}

	for i := 0; i < 100; i++ {
		if i%2 == 0 {
			_ = flags.Replace([]byte(`{"0":50}`))
		} else {
			_ = flags.Replace([]byte(`{"0":0}`))
		}
	}
	wg.Wait()
}

func findKeyFor(t *testing.T, flags *Flags, id ID, want bool) string {
	t.Helper()

	for i := 0; i < 10000; i++ {
		key := strconv.Itoa(i)
		if flags.EnabledFor(id, key) == want {
			return key
		}
	}
	t.Fatalf("could not find key with EnabledFor=%v", want)
	return ""
}
