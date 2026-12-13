# Lapdesk 3.0 user guide

[Download the Windows ZIP](https://github.com/big-al-owlgang/LapDesk/releases/download/v3.0.0/Lapdesk-3.0-Complete.zip) · [Back to the overview](../README.md)

## Check the download

Use **Lapdesk-3.0-Complete.zip** under the release's **Assets**. The two archives GitHub labels “Source code” are for building the app yourself.

In the folder where you saved the download, run this in PowerShell.

```powershell
Get-FileHash .\Lapdesk-3.0-Complete.zip -Algorithm SHA256
```

Compare the whole hash with the one below, ignoring capitalization.

```text
fc9e782a2b4cd597147d21012c45e0cac048bab62b45c55de95316ef6d7874d2
```

Right-click the ZIP, choose **Extract All**, and choose a folder such as `Documents\Lapdesk\3.0`. The enclosed `SHA256.txt` lists the hashes for the executable and icon. To check the executable, run `Get-FileHash .\Lapdesk.exe -Algorithm SHA256` in the extracted folder.

A matching hash identifies the file. It cannot establish publisher identity or guarantee safety. This build is unsigned. If SmartScreen warns you, choose **Don't run** while you check the file. Use Microsoft Defender to scan the download. Keep the app closed if you see a mismatch or threat alert.

## Install or upgrade

You can run the extracted executable directly. If you already use Lapdesk, stop the timer, save the project and exit the old version first. Keep the same Windows account, back up the data folder and extract the new version to a fresh folder. Create a new shortcut pointing to the new executable.

**Import your 2.9 records before adding any projects in 3.0.** In 2.9, save your open project and exit the tray app. Back up `%LOCALAPPDATA%\Lapdesk` independently. Open 3.0 under the same Windows account and select **Import a copy from 2.9**. Check your projects, existing deadlines, notes and totals. This copies the records and timer settings. Backups stay with their original version.

Version 3.0 writes to `%LOCALAPPDATA%\Lapdesk-3`. The two versions share an application lock. They keep separate records and changes do not sync. Stick with one version for paid work.

If Lapdesk reports a missing runtime, install [Microsoft Edge WebView2](https://developer.microsoft.com/microsoft-edge/webview2/) from Microsoft.

## Time a work session

1. Select **Add project**. Check the starting date and enter your hourly rate in US dollars.
2. Choose **Add & open**, then **Start lap**. Use **Stop** when you take a break.
3. Start another lap when you return. To switch projects or quit, stop the current lap and choose **Save project**.
4. Select a date in the calendar to see exact lap times and rounded totals.

With the default inactivity setting, five minutes without mouse or keyboard input ends the current lap. Those five minutes count. Input in any app in the same Windows session resets the wait. Reading or thinking can trigger a stop. Adjust the limit or disable it under **Settings** while no project is open.

## Deadlines and completed projects

In **Add project** or **Edit details**, enable **Task duration timer**. Enter the entire duration and set **Accepted at** to when you accepted the task. For example, a two-hour task accepted at 9 AM ends at 11 AM even if you enter it at 9:20 AM.

Lapdesk offers reminders at one day, 12 hours, 6 hours, 2 hours, 1 hour, 30 minutes, 15 minutes and 5 minutes, whenever those times fall within the task window. **Snooze** delays a reminder and **Dismiss** clears that warning. Later warnings still apply. The live countdown appears when fewer than six hours remain.

![A 30-minute task reminder with Snooze and Dismiss](reminder.png)

Keep Lapdesk open or minimized for live reminders. If Windows sleeps or you exit, the deadline still advances. Lapdesk checks the latest applicable reminder when it resumes.

At expiry, Lapdesk marks the project **Complete** and stops its running lap at the deadline. A different project's timer continues. Review the stopped entry and choose **Save project**. To finish early, select a saved project and choose **Mark complete**.

To reopen a project, go to **Manage projects → Complete → Edit details**, set **Status** to **Active**, and save. You can start a new deadline or leave it off. Archived projects stay hidden from the dropdown and their reminders are muted until restored.

## Minimize and reopen

Minimize sends Lapdesk to the system tray by default. Click the green clock near the Windows clock to reopen the window. Check the hidden icons arrow if needed. Right-click for **Open Lapdesk** or **Exit**. If you prefer the taskbar, turn off **Minimize to system tray** under **Settings**.

![Settings for inactivity, tray behavior and daily rounding](settings.png)

## Check time and earnings

Lapdesk adds the exact time for each project and local calendar date before rounding once. A lap that crosses midnight contributes to both dates. The default rounds to the nearest minute, with exact ties going to the even minute. You can select **Round up at 31 seconds** instead. Follow the reporting rules for your project.

Earnings use each day's reportable minutes multiplied by that day's hourly rate and divided by 60. Each day rounds to cents. New rates apply to new work dates. To fix a saved day's rate, edit a lap on that date.

The withholding estimates use fixed budgeting percentages of 35% for tax and 25% for other reserves. For $100 earned, that suggests $35 plus $25. These amounts are estimates. Lapdesk does not move money, determine your tax liability or submit your time.

## Notes, corrections and exports

- Use **Notes** to keep up to 512 KiB of text for a project. The editor autosaves locally.
- With the project closed, select a date and use **Add lap** or **Edit**. To remove a lap, use **Delete lap** in the editor. Enter a reason of up to 300 words. The record appears under **Notes → Lap change log**.
- Change notes are individually protected in the app. **Delete entire log** clears the entire change history after confirmation. Older backups may retain it.
- Use **Project log → Copy entry** for a single financial snapshot. Each row shows cumulative values. Use the latest deposit estimate as the total to set aside.
- **Export CSV** offers laps with daily earnings and a separate financial log. Check the files before sharing them.

![Financial history showing changes and cumulative totals](log.png)

A save creates a financial row only when a work date's reportable time or earnings changes. To remove eligible empty saves from older versions, select the closed project and use **Project log → Clean up empty saves**. Select the rows and confirm. Lapdesk makes a recovery copy first.

## Optional planning

[Make Ends Meet](planning.md) uses saved earnings to fund monthly bills, savings and vacation costs. It includes day-off comparisons and deadline warnings. To hide the planner, turn off **Settings → Show Make Ends Meet tab**. You can use all timer features without a budget.

## Backups and privacy

Enter `%LOCALAPPDATA%\Lapdesk-3` in the File Explorer address bar. Keep this folder private. Records, notes and backups are plain text. The current data file is `time.json` and the previous save is `time.json.bak`.

Automatic snapshots run at launch and every minute while Lapdesk is running and the computer is awake. The oldest automatic copies rotate out at 1,440 snapshots or 256 MiB, whichever limit comes first. Lapdesk always retains the newest snapshot. Separate copies made before deleting a project, cleaning up logs or restoring a backup do not expire automatically.

Close the current work session before choosing **Backups → Restore backup**. Restoring replaces **all projects and your monthly plan** with the selected snapshot. Lapdesk saves a separate copy of your current data first. Review any lap that was running in the snapshot. For protection from drive failure, keep an independent copy of the data folder on another drive.
