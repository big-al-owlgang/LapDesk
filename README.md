<p align="center"><img src="Source/clock.png" width="76" height="76" alt=""></p>

<h1 align="center">Lapdesk</h1>

<p align="center">A free time and earnings tracker for Windows 10 and 11 (x64).</p>

<p align="center">
  <strong><a href="https://github.com/big-al-owlgang/LapDesk/releases/download/v2.9.0/Lapdesk-2.9-Complete.zip">Download Lapdesk 2.9 for Windows</a></strong>
  &nbsp; · &nbsp; <a href="https://github.com/big-al-owlgang/LapDesk/releases/tag/v2.9.0">Release notes and checksums</a>
  &nbsp; · &nbsp; <a href="docs/guide.md">User guide</a>
</p>

Lapdesk records each stretch of work as a **lap**. Start when you begin work, stop for a break, and save when you're ready to switch projects. The calendar shows your exact times alongside the rounded minutes you can report.

![Lapdesk showing three work sessions, 90 reportable minutes, and $45 in earnings for a sample project](docs/overview.png)

## Get started

1. Download **Lapdesk-2.9-Complete.zip** above. Right-click the ZIP in File Explorer and choose **Extract All**.
2. Check the file using the [verification steps](docs/guide.md#check-the-download), then open **Lapdesk.exe**. No installer or administrator access is needed. Lapdesk uses the [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/).
3. Choose **Add project**, enter a name and hourly rate, and select **Add & open**.
4. Press **Start lap** when you begin working. Use **Stop** for breaks and **Save project** to finish the entry.

**Windows security** — This build is unsigned. SmartScreen may show “Unknown publisher.” Keep Windows protections enabled. The app was built and tested on Linux with simulated Windows input and browser integration. The native Windows tray, reminders and taskbar still need verification on Windows.

## What you can track

- **Time and pay** — Track one open project at a time. See hours and minutes, total minutes, daily earnings and suggested amounts to set aside.
- **Deadlines** — Enter when you accepted a task and how long you have. The deadline runs through breaks. Only work laps count toward pay.
- **Corrections** — Add, edit or remove a lap with an explanation. Review changes alongside your project notes.
- **Reports** — Copy a saved entry or export CSV files for laps, daily pay and the project log.
- **Backups** — Lapdesk takes local snapshots at launch and every minute while running, including when minimized.

[See a task reminder](docs/reminder.png) · [View the project log](docs/log.png) · [Explore timer settings](docs/settings.png)

## Privacy and support

Lapdesk requires no account or subscription. It keeps your records in plain text under `%LOCALAPPDATA%\Lapdesk`. Anyone with access to that folder can read your data. Keep an independent backup on another drive.

To [report a problem](https://github.com/big-al-owlgang/LapDesk/issues), include your Windows and Lapdesk versions and instructions for reproducing it with a sample project. Keep real project names, pay, notes, exports and backup files private.

## Source

[Build and test Lapdesk](docs/build.md) · [Third-party notices](Source/notices.txt)

Lapdesk is free to download and use. The notices above apply to the listed dependencies.
