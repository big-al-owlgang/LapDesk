<p align="center"><img src="Source/clock.png" width="76" height="76" alt=""></p>

<h1 align="center">Lapdesk</h1>

<p align="center">A free time and earnings tracker for Windows 10 and 11 (x64).<br>One project at a time. No account, ads or subscription.</p>

<p align="center">
  <strong><a href="https://github.com/big-al-owlgang/LapDesk/releases/download/v3.0.1/Lapdesk-3.0.1-Complete.zip">Download Lapdesk 3.0.1 for Windows</a></strong>
  &nbsp; · &nbsp; <a href="https://github.com/big-al-owlgang/LapDesk/releases/tag/v3.0.1">Release notes and checksums</a>
  &nbsp; · &nbsp; <a href="docs/guide.md">User guide</a>
</p>

Start the clock when you begin working. Stop for a break and start another **lap** when you come back. Lapdesk keeps the exact times, adds up your laps by project and day, and shows the hours, total reportable minutes and earnings together.

![Lapdesk showing three laps and a 90-minute workday for an example project](docs/overview.png)

## Start tracking

1. Download **Lapdesk-3.0.1-Complete.zip**, [check the file](docs/guide.md#check-the-download) and choose **Extract All**. Open **Lapdesk.exe** from the extracted folder. Lapdesk uses [Microsoft Edge WebView2](https://developer.microsoft.com/microsoft-edge/webview2/).
2. Choose **Add project**, check the starting date, enter your hourly pay in USD and select **Add & open**.
3. Use **Start lap** and **Stop** throughout your session. Choose **Save project** before switching projects or exiting.

**Updating from 3.0?** Save your current project, exit Lapdesk completely and back up `%LOCALAPPDATA%\Lapdesk-3`. Extract 3.0.1 into a fresh folder. It opens your existing records automatically.

**Coming from 2.9?** Save and exit 2.9 first. Keep a backup and extract 3.0.1 to a new folder. Choose **Import a copy from 2.9** before adding a project. The new version has its own data folder. The two copies do not sync. [Read the upgrade steps](docs/guide.md#install-or-upgrade).

**Windows security** · This executable is unsigned. SmartScreen may show “Unknown publisher.” Keep Windows protections enabled and scan the download with Defender. [Automated Windows checks](https://github.com/big-al-owlgang/LapDesk/actions/runs/49154424589) covered the tray, all three return choices, browser window titles and the companion with sample pages. Try a sample entry on your PC before you rely on it for paid work.

## New in 3.0.1 · Reminders when the clock is stopped

**Back from a break?** After an inactivity stop, the next keyboard or mouse input brings up **Resume the clock?** Choose **Yes** to start a new lap now, **Snooze 2 min** to ask again or **Exit project** to [review your laps](docs/review.png) and press **Save project** yourself. The break stays off the clock.

![Resume the clock after an inactivity stop](docs/resume.png)

**Forgot to start the timer?** Under **Settings → DataAnnotation**, choose browser window titles or the optional Chrome and Edge extension for background tabs. With the clock stopped, the default interval is 30 minutes. **Yes, open Lapdesk** brings you back to the timer to choose a project and start it yourself. Detection starts off. Both prompts work while Lapdesk is minimized.

[Set up DataAnnotation reminders](docs/guide.md#optional-dataannotation-reminders) · [See the settings](docs/detection.png) · [Review the companion source](Companion)

## Keep track of time and pay

- **Calendar and reports** — Check exact times, choose daily rounding, copy a saved entry or export laps and project history as CSV.
- **Deadlines and breaks** — Set an optional countdown from task acceptance. Snooze or dismiss reminders. The timer can stop at a deadline or after a configurable period of inactivity.
- **Notes and corrections** — Add, edit or remove a lap with an explanation. Review the change history alongside your project notes.
- **Backups** — Keep tracking from the system tray. Lapdesk takes a local snapshot at launch and every minute while running.

[Task reminder](docs/reminder.png) · [Project log](docs/log.png) · [Timer settings](docs/settings.png)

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

[Build and test](docs/build.md) · [Third-party notices](Source/notices.txt) · [3.0](https://github.com/big-al-owlgang/LapDesk/releases/tag/v3.0.0) · [2.9](https://github.com/big-al-owlgang/LapDesk/releases/tag/v2.9.0)
