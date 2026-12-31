<div align="center">
  <img src="internal/gui/icons/app-256.png" width="112" alt="The AJK icon: a bin with pointed ears">
  <h1>AJK · Agent Junk Killer</h1>
  <p><b>Claude Code and Codex write the code and leave. AJK cleans up the gigabytes they left behind.</b></p>
  <p>
    <a href="https://github.com/zixin947/ajk/releases/latest"><img src="https://img.shields.io/github/v/release/zixin947/ajk?label=release&color=0d9488" alt="Latest release"></a>
    <img src="https://img.shields.io/badge/macOS-12%2B-1a211e" alt="macOS 12 or later">
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-1a211e" alt="MIT license"></a>
  </p>
  <p><a href="README.md">简体中文</a> · English</p>
  <p><a href="#install">Install</a> · <a href="#how-it-works">How it works</a> · <a href="#what-it-finds">What it finds</a> · <a href="#safety">Safety</a> · <a href="#questions">Questions</a></p>
</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/demo-clean-dark.en.webp">
  <img src="docs/images/demo-clean.en.webp" alt="Press Clean up, check the list, confirm, and the pieces fly into the fox while free space goes from 31 GB to 45.6 GB">
</picture>

<p align="center"><sub>The projects and sizes in these recordings are made up.</sub></p>

Working with coding agents means new projects and worktrees every day, each with its own `node_modules`, `target` or `.venv`. They end up all over the disk, and hardly anyone goes back to clean them.

AJK finds them, lists them by project, and ticks only what has **been left alone and can be made again**. You look, you confirm, and the space is back.

- **It knows who left it.** AJK reads the local records of 26 agents, among them Claude Code, Codex and Cursor, to show who worked in which project. Where the records say so, it also names the agent that installed or built a folder.
- **It stays out of your way.** Projects changed in the last 7 days are not ticked. Before cleaning, you are told what will need installing again, and with which command.
- **It leaves your sessions alone.** Conversations, logs, settings and sign-ins are never cleaned. AJK only shows how big sessions and logs are.
- **When in doubt, it keeps the file.** Anything tracked by Git, in use, or found to hold keys or databases stays.
- **Everything happens on your computer.** No sign-up and no uploads. AJK goes online only to look for and download new versions, and when you press the button to star it, which uses the `gh` signed in to GitHub on this computer. You can turn off the daily check in the app.

## Install

AJK runs on macOS 12 or later, on Intel and Apple silicon, and on 64-bit Windows 10 and 11.

### Windows

Download `AJK-windows.zip` from the [Windows release](https://github.com/zixin947/ajk/releases/tag/windows-v0.4.0), unzip it, and double-click `AJK.exe`. There is nothing to install. The app is not code-signed: if Windows blocks the first launch, click More info › Run anyway. The release page also has the command line version and the requirements.

### macOS desktop app

1. Download `AJK-macos.zip` from the [latest release](https://github.com/zixin947/ajk/releases/latest), unzip it, and drag `AJK.app` into Applications.
2. macOS blocks the first launch, because the app is not notarized by Apple. Open System Settings › Privacy & Security, scroll down, and click Open Anyway.
3. If agents have worked in Desktop, Documents or Downloads, macOS asks during the first scan whether AJK may read them. Folders you refuse are skipped.

When there is a new version, the app says so at the top right. Click Update to download it, then Reopen to switch. v0.3.0 cannot do this yet, so download the new version yourself once.

### macOS command line

```sh
curl -fsSL https://raw.githubusercontent.com/zixin947/ajk/main/scripts/install.sh | bash
```

This installs to `~/.local/bin/ajk` and checks the SHA256 of the download. Update later with `ajk update`. If the shell cannot find `ajk`, add `~/.local/bin` to your `PATH`. Most command-line messages are in Chinese for now. The app is available in English.

### Let your agent do it

In Claude Code, run:

```
/plugin marketplace add zixin947/ajk
/plugin install ajk@ajk-tools
```

Then ask it to use ajk to see what can be cleaned. It scans, shows you the list, and cleans only after you agree. For Codex, see the [plugin notes](docs/subsystems/plugins.md) (in Chinese).

## How it works

### 1. Open it and it scans

Projects appear as they are found, and their sizes grow as they are measured. The next time you open AJK, the last result is there right away.

<img src="docs/images/demo-scan.en.webp" alt="First scan: projects appear one by one and their sizes add up">

### 2. Look before you decide

Group by project, agent or kind. Sort by size or by how long things have been idle. Open a project to see how big each item is, how old it is, how to get it back, and why something is not ticked.

<img src="docs/images/demo-browse.en.webp" alt="Changing the grouping and the order, then opening a project to see how to restore it and why an item is not ticked">

On macOS, a folder that is in use says which program has it open. If you no longer need that program, click Stop…, then decide whether to clean.

<img src="docs/images/stop.en.png" width="560" alt="Stopping a program: its name, when it was started, a reminder to save first, and a note that nothing is deleted yet">

### 3. Confirm and clean

AJK checks every item again before you confirm. What has changed since the scan is unticked, and projects you are still working on are called out.

The fox shows how full your disk is. The less room is left, the more it frowns. When the disk is nearly full and there is something to clean, the app sends you a notice. On macOS you are also told when an agent’s own data suddenly grows within a day.

### 4. See what is growing

History shows how much was added and cleaned in the last few days, and which projects grew most. On macOS it also says how much each agent’s own data grew, and which kind grew most. That part is only shown, never deleted.

<img src="docs/images/growth.en.png" alt="11.4 GB added in 7 days and 8.9 GB cleaned, with the projects that grew most listed below">

### Or let it run on its own

Automatic cleaning is off by default. Once on, it checks every 7 days and only considers things idle for more than 14 days. It sends you a notice with the list first, waits at least 24 hours, and can be called off at any time before that.

### Command line

```sh
ajk scan                 # scan, read-only
ajk clean --dry-run      # show what would be cleaned
ajk clean                # pick items, then type yes
ajk history              # what was cleaned
ajk undo                 # bring back a removed branch
ajk protect add PATH     # never clean this project or folder
ajk roots add PATH       # scan another folder
ajk web                  # the same interface in your browser
```

`scan`, `clean` and `history` accept `--json`. `ajk clean --safe --yes` cleans eligible dependencies, build output and test output without asking. On macOS, the UI and interactive `ajk clean` also tick eligible developer tool caches. Automatic cleaning, `--safe` and `--yes` without explicit IDs skip these caches.

## What it finds

| Kind | Examples | Ticked by default | How it is cleaned |
| --- | --- | --- | --- |
| Dependencies | `node_modules`, `.venv` | Idle for more than 7 days, with a manifest or lockfile | Deleted, install again |
| Build output | `target`, `dist`, `.next`, `__pycache__` | Idle for more than 7 days. In JS projects, `dist` and `build` must also be ignored by Git | Deleted, build again |
| Test output | Coverage and test reports, `.pytest_cache` | Idle for more than 7 days | Deleted, test again |
| Worktrees | Git worktrees made by agents | Never | `git worktree remove`, keeping branches and commits |
| Old local branches | Made by agents, merged, no commits for 30 days | Never | Only the local branch goes, and you can undo it |
| Tool caches | npm, pnpm, Yarn, Bun, pip, Go. On macOS also npx and uv | On macOS, eligible caches. Choose Bun manually if a project links into its cache. The estimate excludes uv and pnpm | With each tool's own command |
| Cargo caches and Xcode build data (macOS) | Dependencies downloaded and unpacked in `~/.cargo`, and Xcode's DerivedData, one row per project | Yes, when eligible. Xcode data used in the last 7 days, or of a project AJK cannot verify, cannot be ticked | Deleted, downloaded or made again later |
| Homebrew downloads (macOS) | Downloads named with a 64-digit hex prefix and `--` in the default folder, plus direct links to them | Yes when verified. Busy downloads are skipped | Installed software stays. Files are downloaded again when needed, unless an old version is no longer available upstream |
| Tool caches shown for their size (macOS) | Gradle, Playwright browsers | Cannot be ticked | Size only |
| Old agent versions and caches (macOS) | Old program versions and desktop app web caches of Claude Code, Codex and Cursor, and what OpenCode downloaded for itself. Old Cursor versions are shown for their size only | Verified unused versions and rebuildable caches only. Select Cursor temporary images by hand | Deleted. The version in use and the one before it are kept |
| Agents' own data | Sessions and logs. On macOS also file snapshots, databases and virtual machines | Cannot be ticked | Size only |
| Local models (macOS) | Standard Ollama and LM Studio folders | Cannot be ticked | Size only. Hard links to the same file count once |
| Files agents wrote | Scripts and tests not in Git | Cannot be ticked | Listed only |

Idle means that neither the project nor the item has changed. The full rules are in the [scan notes](docs/subsystems/scan.md) (in Chinese).

The 26 agents AJK knows: Claude Code, Codex, Cursor, T3 Code, Orca, Antigravity, OpenCode, Copilot CLI, Droid, Devin, Cline, Kimi Code, Qoder, Grok Build, Kiro, Gemini CLI, DeepSeek Harness, Hermes, Pi, oh-my-pi, OpenClaw, ZCode, WorkBuddy, MiniMax Code, Step Code and CatPaw. On macOS, AJK can only tell how big the sessions of Kiro and Gemini CLI are, not which projects they worked in.

Dependencies and build output left by other agents are found as well, only without a name on them. On macOS, interactive cleanup selects projects without agent records only after at least 30 idle days for the project files, Git activity and output. At least one regular file in the project root must also have a status change time at least 30 days old. If there are no regular files there, the selected folder must have been created and last changed more than 30 days ago. Recent copies and extractions, unknown dates and active projects stay unchecked. A service started elsewhere also counts when its command line names the project. If a service starts or source files change after review, AJK skips that project’s selected defaults.

On macOS, the app and interactive CLI use the later of the modification and status change times for directories and regular files with a single link in outputs and dependencies. Files with multiple hard links use only the modification time. If the directory timestamp falls within three seconds of a regular `.DS_Store` or `.localized` file’s creation, modification or status change, AJK uses the latest status change among all other direct entries, including subdirectories. Moving old files, changing permissions or adding tags can clear a default selection. After confirmation, even a Finder write can cause AJK to skip the directory. Scan again to review it. Automatic cleanup, low-disk alerts, `--safe` and `--yes` still use the original timestamps.

On macOS, choose **Start unchecked** on a cache row to keep that tool’s cache by default. You can still select it once or restore the default in Settings. The initial estimate includes busy caches. At confirmation, AJK lists any caches still in use and deducts their estimated savings. Clearing a cache may require a new download or build, which can fail offline.

Search sessions by project name or path. **Show locations** under growth lists the three largest files in that category at scan time. History shows each estimate, how much space the cleanup appears to have freed and why an item was skipped.

## Safety

Dependencies, build output, test output, old agent versions and caches, Cargo caches and Xcode build data are **deleted for good and cannot be undone**. So AJK checks a lot before it acts.

- **Every item is checked again.** Anything that changed since the scan, is in use, or cannot be checked is skipped.
- **AJK keeps** Git-tracked files, nested repositories, Electron packaging icons and signing files, system folders, synced folders and projects you marked to keep.
- **Worktrees have to pass every check before you can tick them.** No uncommitted changes, commits pushed or [known to be merged](docs/subsystems/worktrees.md), no lock, and no private files that Git ignores. On macOS there is one exception, a lock Claude Code left behind when it quit: once you confirm, AJK unlocks the worktree first and then removes it.
- **Everything is on record.** History shows what was deleted, how big it was, where it was, and how to get it back.

On macOS, AJK checks dependencies, builds and test outputs for databases, sign-in data, keys and `.env` files, audio and video recordings, office documents, PDFs and spreadsheets. AJK protects the whole folder if a file looks personal and no identical copy will remain outside the cleanup. Common scripts and notes placed directly at the top of `node_modules` or a virtual environment also trigger protection.

Clearing npm’s cache also removes temporary clones under `_cacache/tmp/git-cloneXXXXXX`, including interrupted downloads. Keep your work elsewhere.

In a Git repository, AJK looks for surviving copies up to the repository root, including originals under `vendor`. PEM files containing only public certificates can be cleaned with dependencies and build output. A `.pem` file in build output or at the top level of a dependency folder still requires interactive confirmation.

In build output, AJK treats documents, audio and video inside an app’s `Contents` folder as part of the app if it has an `Info.plist` file or a `MacOS` directory. AJK still checks databases, sign-in files, keys, spreadsheets and photos with camera filenames. Keep personal files outside app bundles.

In `node_modules`, AJK compares the creation times of certificates, keys and files such as `token.json` with the creation time of the package’s valid `package.json`. A difference of up to three minutes usually means the file shipped with the package. Since pnpm reuses files during upgrades, certificates and keys inside valid packages under `.pnpm` may be older than the manifest. AJK may also remove older keys moved there, or personal keys and sign-in files added during installation or replaced in place. Keep them outside the dependency folder. Profile directories and `.env` files have separate checks.

**Ordinary images and CSVs are deleted with build outputs, test results and coverage reports.** AJK still checks CSVs inside recognized app bundles. AJK still checks HEIC files, raw camera images and names that look like camera photos or system screenshots, such as `IMG_1234.jpg` and `Screenshot 2026-05-10.png`. Common copy names such as `IMG_1234 copy.jpg` are also checked. Images with a hash or size suffix, such as `IMG_1234-800w.jpg`, count as generated output. In dependency folders, AJK checks whether images and CSVs came with a package.

Ordinary scripts and notes inside packages, logs, ordinary JSON, web pages and archives may also be deleted. AJK can miss personal files in copied projects, files added soon after installation and in-place replacements. Other systems check only the top level for sensitive dependency files and build databases. Review the list, back up what you need, move it out of the folder and scan again. [See the rules and exceptions](docs/subsystems/safety.md#macos-夹带文件保护).

## Questions

<details>
<summary><b>Can I keep working after a clean-up?</b></summary>

Yes, after installing or building again.

- **Dependencies** come back from the lockfile. With only a manifest, you may get different versions. The list and History show the command and the folder to run it in.
- **Build output and tool caches** have to be built or downloaded again. Keep them if you are about to work offline.
- **Test reports** can be made again, but may differ. Save the ones you need.
- If a program is running in a project or has its files open, nothing in that project is ticked.

</details>

<details>
<summary><b>Why does the freed space differ from the size shown?</b></summary>

On macOS, several files can share the same data on disk, as pnpm dependencies often do. AJK estimates what will really be freed. Open a project to see both numbers.

</details>

<details>
<summary><b>A project is missing from the list</b></summary>

AJK looks in common folders such as `~/code` and `~/Projects`, and wherever agents have worked. On macOS it also looks up to two levels into your home folder, and at projects recently opened in editors such as VS Code, Cursor and the JetBrains IDEs.

Desktop, Documents and Downloads are left out unless an agent has worked there. You can include them in Settings. For any other place, use Add folder… below the list, or `ajk roots add`.

<img src="docs/images/origin.en.png" alt="An open project showing that Claude Code installed its dependencies, with a button below the list to add a missing folder">

</details>

<details>
<summary><b>How do I keep it away from a project?</b></summary>

Click the shield next to an item, or run `ajk protect add PATH`.

</details>

<details>
<summary><b>Why does macOS block the app?</b></summary>

Notarization needs a paid Apple developer account, which this project does not have. Every release comes with a SHA256 list and a Sigstore signature that you can [verify yourself](docs/subsystems/release.md), or you can build AJK from source.

</details>

<details>
<summary><b>What about Windows and Linux?</b></summary>

Windows has a [portable version](https://github.com/zixin947/ajk/releases/tag/windows-v0.4.0). There are no Linux packages for now, but you can build from source and use `ajk web`.

</details>

## Development

You need Go 1.26 or later.

```sh
make test      # Go tests
make test-ui   # interface tests, needs Node.js
make cli       # the command line, as ./ajk
make app       # the macOS app, as bin/AJK.app
```

The [documentation](docs/subsystems) is in Chinese. If AJK deleted, missed or misjudged something, please [open an issue](https://github.com/zixin947/ajk/issues). Wrong deletions come first.

## License

[MIT](LICENSE). See [third-party material](docs/third-party.md) for the open-source code and agent icons it uses.
