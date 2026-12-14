# Lapdesk 3.0.3 user guide

[Download the Windows ZIP](https://github.com/big-al-owlgang/LapDesk/releases/download/v3.0.3/Lapdesk-3.0.3-Complete.zip) · [Screenshots](screenshots.md) · [Back to the overview](../README.md)

## Check the download

Use **Lapdesk-3.0.3-Complete.zip** under the release's **Assets**. The two archives GitHub labels “Source code” are for building the app yourself.

In the folder where you saved the download, run this in PowerShell.

```powershell
Get-FileHash .\Lapdesk-3.0.3-Complete.zip -Algorithm SHA256
```

Compare the whole hash with the one below, ignoring capitalization.

```text
49852db81a18ac1ca2ee018d762af7955922e6795e98d6c41c4345bf019814f1
```

Right-click the ZIP, choose **Extract All**, and choose a folder such as `Documents\Lapdesk\3.0.3`. The enclosed `SHA256.txt` lists hashes for the executable, icon and companion files. To check the executable, run `Get-FileHash .\Lapdesk.exe -Algorithm SHA256` in the extracted folder.

A matching hash identifies the file. It cannot establish publisher identity or guarantee safety. This build is unsigned. If SmartScreen warns you, choose **Don't run** while you check the file. Use Microsoft Defender to scan the download. Keep the app closed if you see a mismatch or threat alert.

## Install or upgrade

You can run the extracted executable directly. If you already use Lapdesk, stop the timer, save the project and exit the old version first. Keep the same Windows account, back up the data folder and extract the new version to a fresh folder. Create a new shortcut pointing to the new executable.

**From 3.0, 3.0.1 or 3.0.2** · Version 3.0.3 reads the same `%LOCALAPPDATA%\Lapdesk-3` folder under the same Windows account. Skip the import. Check the existing projects, planner and settings before starting a lap.

**From 2.9** · Import your records before adding any projects in 3.0.3. In 2.9, save your open project and exit the tray app. Back up `%LOCALAPPDATA%\Lapdesk` independently. Open 3.0.3 under the same Windows account and select **Import a copy from 2.9**. Check your projects, existing deadlines, notes and totals. This copies the records and timer settings. Backups stay with their original version.

The 2.9 and 3.x releases share a launch lock. Each series keeps its own data folder. Changes after import do not sync. Stick with one version for paid work.

If Lapdesk reports a missing runtime, install [Microsoft Edge WebView2](https://developer.microsoft.com/microsoft-edge/webview2/) from Microsoft.

## Time a work session

1. Select **Add project**. Check the starting date and enter your hourly rate in US dollars.
2. Choose **Add & open**, then **Start lap**. Use **Stop** when you take a break. The clock then shows the last lap until you start another lap or save the project.
3. Start another lap when you return. To switch projects or quit, stop the current lap and choose **Save project**.
4. Select a date in the calendar to see exact lap times and rounded totals.

With the default inactivity setting, five minutes without mouse or keyboard input ends the current lap. Those five minutes count. Input in any app in the same Windows session resets the wait. Reading or thinking can trigger a stop. Adjust the limit or disable it under **Settings** while no project is open.

## Return after an inactivity stop

Lapdesk watches for the next keyboard or mouse input in your Windows session after it stops a lap for inactivity. The question also works while minimized. Manual stops never trigger it. Turn off **Settings → Timer → Ask to resume when I return** to keep the automatic stop without this question.

![Example project with a stopped lap and a choice to resume, snooze or exit](resume.png)

- **Yes** starts a new lap when you click. If the clock stopped at 10:05 and you click Yes at 10:13, the eight minutes between laps stay off the clock.
- **Snooze 2 min** keeps the clock stopped and asks again two minutes later. Closing the Windows prompt also snoozes it.
- **Exit project** shows all the laps in this entry. The project stays open for you to check them and choose **Save project**. Only saving closes the entry and posts reportable changes. You can also start another lap on an active project.

If a task expires while the question is open, the deadline takes priority. The project becomes complete. Any earlier inactivity stop stays in effect.

[See the lap review screen](review.png) · [Compare the two Windows reminders](screenshots.md#windows-reminders)

## Optional DataAnnotation reminders

With no project open, go to **Settings → DataAnnotation**. Detection starts **Off**. Choose a method, enter an interval from 1 to 1,440 minutes and save. You can change methods later. Reopen this panel to see detection status.

Lapdesk asks **Are you working?** after it has detected DataAnnotation with the clock stopped for the chosen interval. The default is **30 minutes**. Keep Lapdesk open or minimized. **Yes, open Lapdesk** brings the timer forward so you can pick a project and start it yourself. **Ask later** and closing the reminder both wait another interval. Starting a lap clears the reminder. When detection drops out, Lapdesk hides the alert and pauses the countdown. A full interval without a match resets it. A pending return prompt or an entry you chose to review takes priority.

| Method | What it checks | What to expect |
| --- | --- | --- |
| Browser window titles | The selected tab in each visible or minimized browser window with “DataAnnotation” or “Data Annotation” in the title | No extra setup. It can miss background tabs or match an unrelated page. |
| Browser extension | HTTPS tabs on `dataannotation.tech` and its subdomains, including background tabs | Requires the included Companion in each Chrome or Edge profile you want to use. |

[Compare both settings screens](screenshots.md#dataannotation-settings)

### Check a reminder without logging time

1. Save and close the project. Leave the clock stopped and Lapdesk running. In **Settings → DataAnnotation**, choose **Browser window titles** or **Browser extension**, set **Ask every** to 1 minute and save.
2. Open a DataAnnotation page. For title detection, keep the tab selected in its own browser window. For extension detection, [install the Companion](#set-up-the-optional-extension) first.
3. Reopen **Settings → DataAnnotation**. When a match appears, choose **Test pop-up**. Dismissing the test leaves the next scheduled question and your laps unchanged.
4. Minimize Lapdesk. After about a minute of detection you should see **Are you working?** Choose **Yes, open Lapdesk** to return to the timer. When you finish testing, restore your preferred interval.

| What you see | What to check |
| --- | --- |
| No matching window | Make sure the selected tab’s title includes DataAnnotation. If the page only says “Projects”, use the extension in Chrome or Edge. |
| Waiting for the extension | Load the extracted Companion folder in the same browser profile as the DA tab. Click its clock icon to refresh. |
| Wait paused | The signal dropped. When it returns, the remaining wait continues unless the gap lasted a full interval. |
| Resume the clock? | Mouse or keyboard activity followed an automatic stop. Answer that question or finish reviewing the entry before expecting a work reminder. |

### Set up the optional extension

The 3.0.2 Companion still works if its folder stays in place. If you move or delete that folder, load the new copy.

1. Extract the ZIP and keep the **Companion** folder in its permanent location. In Lapdesk, select **Browser extension** and save.
2. Open `chrome://extensions` in Chrome or `edge://extensions` in Edge. Turn on **Developer mode**, choose **Load unpacked** and select the extracted **Companion** folder containing `manifest.json`. If your browser’s policy blocks unpacked extensions, use window titles instead.
3. Open a DataAnnotation tab, click the companion’s clock icon to refresh or wait up to a minute. Check **Settings → DataAnnotation** for a connection and detection result. If the local port is busy, use the window title option.
4. To disable the feature, select **Off** in Lapdesk and save. To stop the installed extension checking for Lapdesk, disable it or choose **Remove** on the browser’s Extensions page.

![The extension has detected a tab. The remaining wait and Test pop-up appear below the 30-minute interval.](detection.png)

**Privacy** · Window titles are checked locally and discarded. The companion uses site access to query matching tabs. It includes no page scripts. It sends a yes/no result and a temporary random session ID to `127.0.0.1:41283` on the same PC. The app listens only in extension mode. It does not store the signal in backups or expose timer controls through that connection. Browser sessions expire after 90 seconds without updates, so a closed browser can take a moment to clear. The extension does not send URLs, titles, page text, task content or login details. The inactivity check uses only elapsed time since the last input.

A detected window can be idle. Neither method starts a lap or submits time. Lapdesk is an independent tool and has no affiliation with DataAnnotation.

## Deadlines and completed projects

In **Add project** or **Edit details**, enable **Task duration timer**. Enter the entire duration and set **Accepted at** to when you accepted the task. For example, a two-hour task accepted at 9 AM ends at 11 AM even if you enter it at 9:20 AM.

Lapdesk offers reminders at one day, 12 hours, 6 hours, 2 hours, 1 hour, 30 minutes, 15 minutes and 5 minutes, whenever those times fall within the task window. **Snooze** delays a reminder and **Dismiss** clears that warning. Later warnings still apply. The live countdown appears when fewer than six hours remain.

![A 30-minute task reminder with Snooze and Dismiss](reminder.png)

Keep Lapdesk open or minimized for live reminders. If Windows sleeps or you exit, the deadline still advances. Lapdesk checks the latest applicable reminder when it resumes.

At expiry, Lapdesk marks the project **Complete** and stops its running lap at the deadline. A different project's timer continues. Review the stopped entry and choose **Save project**. To finish early, select a saved project and choose **Mark complete**.

To reopen a project, go to **Manage projects → Complete → Edit details**, set **Status** to **Active**, and save. You can start a new deadline or leave it off. Archived projects stay hidden from the dropdown and their reminders are muted until restored.

## Minimize and reopen

Minimize sends Lapdesk to the system tray by default. Click the green clock near the Windows clock to reopen the window. Check the hidden icons arrow if needed. Right-click for **Open Lapdesk** or **Exit**. If you prefer the taskbar, turn off **Minimize to system tray** under **Settings**.

If you lose track of the tray icon, launch the same Lapdesk shortcut again to reopen the existing window. A project that is still open must be saved before you can exit.

Windows reminders wrap their instructions. If a deadline and a return prompt appear together in Lapdesk, you can scroll each reminder separately. **Resume the clock?** starts a new lap only if you choose **Yes**. **Are you working?** brings up the timer if you choose **Yes, open Lapdesk**. Start the lap yourself when you are ready.

[View the Windows prompts and taskbar previews](screenshots.md#windows-reminders)

![Settings for inactivity, return prompts, tray behavior and daily rounding](settings.png)

## Check time and earnings

Lapdesk adds the exact time for each project and local calendar date before rounding once. A lap that crosses midnight contributes to both dates. If a clock change affects a lap, the calendar and the laps CSV show the UTC offset at each end. For example, 01:50 at UTC−04:00 to 01:10 at UTC−05:00 represents 20 minutes. The default rounds to the nearest minute, with exact ties going to the even minute. You can select **Round up at 31 seconds** instead. Follow the reporting rules for your project.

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

Close Notes and save the open project before choosing **Backups → Restore backup**. Restoring replaces **all projects and your monthly plan** with the selected snapshot. Lapdesk saves a separate copy of your current data first. If you cancel while a snapshot is loading, your current records stay in place. Review any lap that was running in the snapshot. For protection from drive failure, keep an independent copy of the data folder on another drive.
