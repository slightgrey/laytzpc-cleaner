# Privacy statement

Last changed: 24 December 2026

**LaytzPC Cleaner collects nothing about you.** There is no telemetry, account, advertising or crash reporting. Its makers can't see that you use it.

## What stays on your PC

The app keeps its data in `%LOCALAPPDATA%\LaytzPC Cleaner`:

| What | Contents |
|---|---|
| `settings.json` | Your exclude list, your project folders and your choices |
| `logs` | What each cleanup removed or skipped: date, category, **file name and path**, size and result |
| `WebView2` | Files of the Microsoft component that draws the window |
| `Update` | A downloaded update, until the next start of the app |

**Logs can be personal, because file names and paths can be.** They may show your Windows user name, project names or document titles. Logs are deleted after 30 days, when the app starts. Look through them before you share one, for example in a bug report.

Scan results are kept in memory only, and are gone when you close the app.

## When the app uses the internet

Only if you turn on **Settings > Check for a new version when the app starts**. It is off until you do. The app then:

- asks GitHub which version is newest, each time it starts and when you choose **Check now**
- downloads the installer from GitHub, but only when you choose **Download and install**

GitHub can see your internet address and the name of this app, and handles them under [its own privacy statement](https://docs.github.com/site-policy/privacy-policies/github-general-privacy-statement). Nothing about your files or your PC is sent.

**Open download page** opens a website in your browser.

## Other software

- **Microsoft Edge WebView2** draws the app's window. The app turns off its background connections as far as Microsoft allows, but Microsoft decides what it does.
- **npm, Composer and Docker** are run only when you choose to clean their caches. They may use the internet by themselves.

## Remove your data

Uninstall the app and answer **Yes** when it asks about your settings and history, or delete `%LOCALAPPDATA%\LaytzPC Cleaner`.
