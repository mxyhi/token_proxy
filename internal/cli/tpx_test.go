package cli

import (
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/update"
)

func TestTPXHelp(t *testing.T) {
	old := update.TokenProxy
	update.TokenProxy = true
	t.Cleanup(func() { update.TokenProxy = old })
	help := distributionHelp(mainUsage())
	for _, literal := range []string{"TPX · Token Proxy", "  tpx update", "magpie://import", "/v1/magpie/usage"} {
		if !strings.Contains(help, literal) {
			t.Errorf("missing %q", literal)
		}
	}
	if strings.Contains(help, "\n  magpie ") || !strings.Contains(distributionHelp(helpFor([]string{"serve"})), "tpx serve") {
		t.Fatal("help still recommends the upstream command")
	}
}
