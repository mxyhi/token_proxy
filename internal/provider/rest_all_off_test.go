package provider

import (
	"fmt"
	"testing"

	"github.com/yetone/magpie/internal/filememo"
)

// Rest reads happen while routing: a large provider file must stay parsed
// once, rather than be decoded again for every resting candidate.
func BenchmarkRestsOff(b *testing.B) {
	for _, n := range []int{30, 500} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.Setenv("XDG_CONFIG_HOME", b.TempDir())
			ps := make([]Provider, n)
			for i := range ps {
				ps[i] = Provider{ID: fmt.Sprintf("relay-%d", i), Chat: "https://example.invalid/v1", Key: "k", RestCap: RestCapAllOff}
			}
			if err := store(file{Providers: ps}); err != nil {
				b.Fatal(err)
			}
			defer filememo.Hold()()
			id := ps[n-1].ID
			if !RestsOff(id) {
				b.Fatal("all-off not read")
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if !RestsOff(id) {
					b.Fatal("all-off lost")
				}
			}
		})
	}
}
