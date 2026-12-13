# Building and testing Lapdesk

The [Source](../Source) folder contains the Go application, embedded HTML, CSS and JavaScript, tests, clock artwork and icon resource. The Windows application uses Microsoft Edge WebView2. The release ZIP contains the same source files as this tag.

## Build the Windows executable

Version 3.0 was built with Go 1.24.4 for Windows x64. To reproduce the build from the repository root in PowerShell, use the same Go version and preserve the checked-in line endings.

```powershell
Set-Location Source
$env:GOOS = "windows"
$env:GOARCH = "amd64"
go mod download
go mod verify
go build -buildvcs=false -trimpath -ldflags="-H windowsgui -s -w" -o ../Lapdesk.exe .
Get-FileHash ../Lapdesk.exe -Algorithm SHA256
```

To cross-compile from Linux, start at the repository root.

```sh
cd Source
go mod download
go mod verify
GOOS=windows GOARCH=amd64 go build -buildvcs=false -trimpath -ldflags="-H windowsgui -s -w" -o ../Lapdesk.exe .
sha256sum ../Lapdesk.exe
```

The SHA-256 of the unsigned Lapdesk 3.0 executable is `bd33d649f557229aaf0afcd03b4383f85731e01448070cf189d9360c8fff40ec`.

## Automated checks

Run these commands from `Source` on Linux with a native Go toolchain, Python 3, Node.js 20 or later, Playwright for Python and Chromium installed. The headless tests use synthetic data and a simulated native bridge. Use an isolated test environment. The tests exercise clipboard copying and launch Chromium with its sandbox disabled.

```sh
go vet -buildvcs=false .
GOOS=windows GOARCH=amd64 go vet -buildvcs=false .
go test -race -count=1 -buildvcs=false .
node plan_test.js
python3 test.py
python3 test_planner.py
python3 check_icon.py ../Lapdesk.exe
```

Set `CHROMIUM` to the browser executable if it differs from `/usr/bin/chromium`. Set `REAL_MINUTE=1` for the full 60-second backup test. Set `PREVIEW` to an existing output directory to save demo screenshots and taskbar thumbnails.

The planner tests cover priority allocation, rounding, cross-month savings, an optional vacation cost, deadlines, planned workdays, editing, backup recovery and hiding the planner. The UI tests simulate the Windows bridge and use sample records.

## Windows checks

Before relying on the timer, test with a sample project. Native Windows behavior still needs a live Windows check.

- Start a lap, minimize Lapdesk and verify that the green clock appears in the notification area. Restore the window from the tray.
- Confirm the inactivity limit ends a lap at the intended time, including while the window is minimized.
- Set a six-minute task timer. After one minute, try snoozing the five-minute warning. Start a short sample lap before the deadline and confirm it stops exactly at expiry. Review the entry before saving it.
- Check the taskbar thumbnail, close guard, CSV export and backup folder. Test restoration only with disposable data in a separate Windows account.

- With an independent backup, save and close a disposable 2.9 project, then import it into an empty 3.0 profile. Confirm 2.9 records are unchanged. Check that the two apps cannot run simultaneously.
- Verify drag reordering, the optional timer progress, days off and a vacation crossing a month boundary. Hide the planner, restart and verify that time tracking works independently.

## Icons and third-party notices

The existing `rsrc_windows_amd64.syso` is picked up by a normal Go build. If you change the SVG in `app.html`, run `python3 make_icon.py` from `Source` and regenerate the resource before rebuilding.

```sh
go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico Lapdesk.ico -o rsrc_windows_amd64.syso
```

See [third-party notices](../Source/notices.txt) for the bundled components.
