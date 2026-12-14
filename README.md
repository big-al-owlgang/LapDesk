<p align="center"><img src="Source/clock.png" width="76" height="76" alt=""></p>

<h1 align="center">Lapdesk</h1>

<p align="center">A free time and earnings tracker for Windows 10 and 11 (x64).<br>One project at a time. No account, ads or subscription.</p>

<p align="center">
  <strong><a href="https://github.com/big-al-owlgang/LapDesk/releases/download/v3.0.3/Lapdesk-3.0.3-Complete.zip">Download Lapdesk 3.0.3 for Windows (ZIP, 6 MB)</a></strong><br>
  <a href="docs/guide.md#install-or-upgrade">Install or upgrade</a>
  &nbsp; · &nbsp; <a href="docs/screenshots.md">Screenshots</a>
  &nbsp; · &nbsp; <a href="https://github.com/big-al-owlgang/LapDesk/releases/tag/v3.0.3">Release notes</a>
  &nbsp; · &nbsp; <a href="https://github.com/big-al-owlgang/LapDesk/releases/download/v3.0.3/SHA256SUMS.txt">SHA-256</a>
</p>

Track one project at a time. Each stretch of work is a **lap**. Lapdesk keeps the exact times, rounds the daily total once per project and shows your reportable minutes and earnings together.

[![Lapdesk timing a third lap, with a task deadline, a calendar and 94 minutes of work so far](docs/timer-running.png)](docs/timer-running.png)

*In this example the clock stopped at 10:15 and a new lap started at 10:25. The ten-minute break is excluded. At $30 an hour, the rounded total of 94 minutes comes to $47.*

## What changed in 3.0.3

**Switching tabs keeps your place in the reminder countdown.** If you switch away with two minutes left and come back a minute later, you still have two minutes left. After a full reminder interval without a match, the next match starts a fresh countdown.

With your project saved and closed, open **Settings → DataAnnotation**. Choose a detection method, save, then reopen the panel. When Lapdesk detects a match, you can see the remaining wait and select **Test pop-up**. The test leaves your clock and reminder schedule alone.

<p align="center"><a href="docs/screenshots.md#dataannotation-settings"><img src="docs/settings-titles.png" width="410" alt="DataAnnotation detected with 24 minutes and 35 seconds until the next reminder and a Test pop-up button"></a></p>

## Reminders while the clock is stopped

Both reminders work from the Windows system tray. Only **Resume the clock?** can start a new lap.

| Returning after an inactivity stop | DataAnnotation is open |
| :--- | :--- |
| [![Resume the clock? Yes, Snooze 2 min or Exit project](docs/windows-resume.png)](docs/windows-resume.png) | [![Are you working? Yes, open Lapdesk or Ask later](docs/windows-work.png)](docs/windows-work.png) |
| **Yes** starts a fresh lap when you click. **Snooze 2 min** leaves the clock stopped. **Exit project** opens [your laps for review](docs/review.png). You press **Save project** yourself. | **Yes, open Lapdesk** brings the timer forward. You choose a project and start the clock yourself. **Ask later** waits another interval, 30 minutes by default. |
| [How to resume after a break](docs/guide.md#return-after-an-inactivity-stop) | [Choose window titles or the optional browser extension](docs/guide.md#optional-dataannotation-reminders) |

The return prompt is on by default. **DataAnnotation detection starts off** and only reminds you when the clock is stopped. Window titles cover the selected tab of each window. To include background tabs in Chrome or Edge, [set up the Companion](docs/guide.md#set-up-the-optional-extension).

## Start tracking

1. Download [**Lapdesk-3.0.3-Complete.zip**](https://github.com/big-al-owlgang/LapDesk/releases/download/v3.0.3/Lapdesk-3.0.3-Complete.zip), [check the file](docs/guide.md#check-the-download) and choose **Extract All**. Open **Lapdesk.exe** from the extracted folder. Lapdesk uses [Microsoft Edge WebView2](https://developer.microsoft.com/microsoft-edge/webview2/).
2. Choose **Add project**, check the starting date, enter your hourly pay in USD and select **Add & open**.
3. Use **Start lap** and **Stop** throughout your session. Choose **Save project** before switching projects or exiting.

**Updating from 3.0, 3.0.1 or 3.0.2?** Save your current project, exit Lapdesk completely and back up `%LOCALAPPDATA%\Lapdesk-3`. Extract 3.0.3 into a fresh folder. It opens your existing records automatically.

**Coming from 2.9?** Save and exit 2.9 first. Keep a backup and extract 3.0.3 to a new folder. Choose **Import a copy from 2.9** before adding a project. The new version has its own data folder. The two copies do not sync. [Read the upgrade steps](docs/guide.md#install-or-upgrade).

**Windows security** · This executable is unsigned. SmartScreen may show “Unknown publisher.” Keep Windows protections enabled and scan the download with Defender. [Automated Windows checks](https://github.com/big-al-owlgang/LapDesk/actions/runs/49394478165) covered the tray, all three return choices, browser window titles and the companion with sample pages. Try a sample entry on your PC before you rely on it for paid work.

## Keep track of time and pay

- **Calendar and reports** — Check exact times, choose daily rounding, copy a saved entry or export laps and project history as CSV.
- **Deadlines and breaks** — Set an optional countdown from task acceptance. Snooze or dismiss reminders. The timer can stop at a deadline or after a configurable period of inactivity.
- **Notes and corrections** — Add, edit or remove a lap with an explanation. Review the change history alongside your project notes.
- **Tray and backups** — Minimize to the green clock near the Windows clock. Lapdesk takes a local snapshot at launch and every minute while running.

[User guide](docs/guide.md) · [Task reminder](docs/reminder.png) · [Project log](docs/log.png) · [Timer settings](docs/settings.png)

## Make Ends Meet

**The planner is optional.** Lapdesk opens on Timer. To keep just the clock, turn off **Settings → Show Make Ends Meet tab**. Funding progress, bill dates on the timer calendar and celebrations are all off by default.

In **Make Ends Meet**, put bills and savings in the order you want to fund them. Saved earnings fill goals after estimated reserves of 35% for tax and 25% for other expenses. Add outside income separately, check off paid bills and carry savings forward. Lapdesk never moves money or connects to a bank.

![Example monthly plan with $1,200 funded, $525 remaining and a daily target of 3 hours 30 minutes](docs/monthly.png)

**Can I take today off?** Compare the average work needed with and without today. Check projects ending in the next 24 hours or in 24–48 hours before deciding. A day off never pauses a deadline.

**Planning a vacation?** Pick the first and last days away. See estimated take-home pay you might miss, optional trip costs and how the workload changes in each month. Review bills and project deadlines before saving the trip.

[Compare a day off](docs/day-off.png) · [Preview a vacation](docs/vacation.png) · [Financial calendar](docs/calendar.png) · [Optional live progress](docs/live-progress.png) · [Planner guide](docs/planning.md)

## Privacy and support

Lapdesk keeps records and backups locally in plain text under `%LOCALAPPDATA%\Lapdesk-3`. Keep an independent backup and protect access to that folder. The estimates are for personal planning. Verify your reporting rules, pay and taxes independently.

To [report a problem](https://github.com/big-al-owlgang/LapDesk/issues), include Windows and Lapdesk versions and steps using a sample project. Keep real names, notes, pay, financial plans and backups private.

## Support Lapdesk

Lapdesk is free. If it makes your workday easier, you’re welcome to leave a tip.

[![Buy me a coffee via PayPal](docs/paypal-coffee.svg)](https://paypal.me/BigALsLuxuryCrdbrd)

You can also send a tip in PayPal using `bigalsluxurycardboard@gmail.com`.

[Build and test](docs/build.md) · [Third-party notices](Source/notices.txt) · [3.0.2](https://github.com/big-al-owlgang/LapDesk/releases/tag/v3.0.2) · [3.0.1](https://github.com/big-al-owlgang/LapDesk/releases/tag/v3.0.1) · [3.0](https://github.com/big-al-owlgang/LapDesk/releases/tag/v3.0.0) · [2.9](https://github.com/big-al-owlgang/LapDesk/releases/tag/v2.9.0)
