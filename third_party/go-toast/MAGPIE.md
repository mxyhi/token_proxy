# go-toast v2.0.3, as magpie builds it

git.sr.ht/~jackmordaunt/go-toast/v2 (Unlicense or MIT, LICENSE here), the
packages Wails' notifications use (`wintoast` and `internal`), without tests,
examples, `toast.go` and `tmpl`, and with one change:

- wintoast: `pushPowershell` and `buildPowershell` are gone. When Windows
  refused a toast (one past 5 KB, a thread in another COM mode, notifications
  off), upstream wrote the notification's XML into a PowerShell script, inside
  a double-quoted here-string, and ran it: `$(…)` in the words was run as a
  command. The words are an account's, a vendor's or a folder's name. `Push`
  now returns COM's error and `errNoPowershell`, and the caller shows the
  notification with `gateway.ShowDesktopOSNotification`, which hands the words
  over in the environment.

go.mod's replace points here. To take a new upstream version, copy those files
over these and take the PowerShell path out again: `TestToastStartsNoProgram`
and, on Windows, `TestDesktopNotificationToastRunsNothing` fail with it.
