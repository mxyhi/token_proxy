//go:build !nogui

package gui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// A Linux alert dismissed with its × opened the main window over the
// desktop with the focus (#2513): Wails reports the dismissal as
// DefaultActionIdentifier, so there only the click's own id opens Usage.
func TestDismissedAlertOpensNothing(t *testing.T) {
	alert, turn, mask := "magpie-alert-1", turnNotice+"1", maskNotice+"1761700000000000001-17617"
	for _, c := range []struct {
		goos, id, action string
		want             string
	}{
		{"linux", alert, notifications.DefaultActionIdentifier, ""}, // dismissed
		{"linux", alert, linuxClick, "usage"},                       // clicked
		{"linux", turn, linuxClick, ""},
		{"linux", mask, notifications.DefaultActionIdentifier, ""},
		{"linux", mask, linuxClick, "masking&key=1761700000000000001"},
		{"darwin", alert, notifications.DefaultActionIdentifier, "usage"},
		{"darwin", mask, notifications.DefaultActionIdentifier, "masking&key=1761700000000000001"},
		{"darwin", maskNotice + "0-1", notifications.DefaultActionIdentifier, "masking"},
		{"windows", alert, notifications.DefaultActionIdentifier, "usage"},
		{"windows", turn, notifications.DefaultActionIdentifier, ""},
		{"windows", mask, notifications.DefaultActionIdentifier, "masking&key=1761700000000000001"},
	} {
		r := notifications.NotificationResponse{ID: c.id, ActionIdentifier: c.action}
		if got := clickView(c.goos, r); got != c.want {
			t.Errorf("clickView(%s, %s %s) = %q, want %q", c.goos, c.id, c.action, got, c.want)
		}
	}
}

// The click comes back as linuxClick only from a notification sent under
// clickCategory, whose action has that id.
func TestLinuxAlertSentUnderClickCategory(t *testing.T) {
	if o := notice("linux", "magpie-alert-1", "t", "b"); o.CategoryID != clickCategory.ID {
		t.Fatalf("Linux alert's category = %q, want %q", o.CategoryID, clickCategory.ID)
	}
	if a := clickCategory.Actions; len(a) != 1 || a[0].ID != linuxClick || linuxClick != "default" {
		t.Fatalf("clickCategory's actions = %+v, want one with the body's key %q", a, "default")
	}
	for _, goos := range []string{"darwin", "windows"} {
		if o := notice(goos, "magpie-alert-1", "t", "b"); o.CategoryID != "" {
			t.Errorf("%s alert's category = %q, want none", goos, o.CategoryID)
		}
	}
}

// The words of a notification are an account's, a vendor's or a folder's
// name: on Linux a body is markup, and Windows refuses a toast past 5 KB.
func TestNoticeWordsAreText(t *testing.T) {
	const body = `<a href="https://x.example">Sign in</a> <img src="file:///x"> R&D`
	if o := notice("linux", "magpie-alert-1", "t", body); o.Body != `&lt;a href="https://x.example"&gt;Sign in&lt;/a&gt; &lt;img src="file:///x"&gt; R&amp;D` {
		t.Errorf("Linux body = %q", o.Body)
	}
	for _, goos := range []string{"darwin", "windows"} {
		if o := notice(goos, "magpie-alert-1", "t", body); o.Body != body {
			t.Errorf("%s body = %q", goos, o.Body)
		}
	}
	for _, goos := range []string{"darwin", "linux", "windows"} {
		o := notice(goos, "magpie-alert-1", strings.Repeat("名", 3000), strings.Repeat("字", 3000))
		if len(o.Title) > 256 || len(o.Body) > 1024 || !utf8.ValidString(o.Title+o.Body) {
			t.Errorf("%s: a title of %d bytes and a body of %d", goos, len(o.Title), len(o.Body))
		}
	}
}
