> ⚠️ **Tinkerie is in alpha.** Everything works, but it's still being tested on real hardware, so expect rough edges and changes. Please [report](https://github.com/normanlove/tinkerie/issues) anything that doesn't work.

Free maker tools by **nrmluvdev**: Wirie, Makie, Tunie, Flashie, Scopie, Meterie, Probie, Codie and Fixie in one program.

### Which file?
- **Windows 10/11:** `Tinkerie-{VERSION}-windows.exe` (just run it), or `Tinkerie-{VERSION}-windows.zip` if your connection blocks .exe downloads (it also has the source)
- **Mac:** `…-mac-apple-silicon.zip` (M1 or newer) or `…-mac-intel.zip`
- **Linux PC:** `…-linux-x86_64.tar.gz`
- **Raspberry Pi:** `…-pi-64bit.tar.gz` (64-bit Raspberry Pi OS) or `…-pi-32bit.tar.gz`

Each package has a *READ ME FIRST.txt*.

<!-- release notes for 0.35.0-alpha: package.sh checks this line, so update the notes with every version -->
### New in {VERSION}
- **Drivie is now Updatie, and has a System update tab.** It finds out which version of Windows, Linux or macOS you have and gets the newest one without waiting for it to be offered:
  - **Windows:** shows your version and when Microsoft stopped updating it, then shows what is holding updates back (a locked target version such as 21H2, delayed or paused feature updates, an internal update server, switched-off update services, low disk space) and removes them on request, saving each setting to a .reg file first. It then fetches the update through Windows Update or Microsoft's own Installation Assistant (checked as signed by Microsoft). It reports the Windows 11 requirements but never bypasses them.
  - **Linux:** package updates (apt, dnf, zypper, pacman) and release upgrades: Ubuntu's upgrader, Debian's documented steps with an /etc/apt backup, and Fedora's offline upgrade.
  - **macOS:** software updates, and Apple's full installer for the next macOS.
  - Like the Drivers tab it never restarts the computer by itself.
- **Fixed: Drivers installed nothing.** On a Surface Go 3, Updatie found 14 drivers and installed none. Windows PowerShell mangled the list of drivers to install, so none matched. Fixed. Drivers that get no answer now show as failed rather than waiting, failures come with a plain-words explanation, and a new **Save log** button saves everything Updatie did for a bug report.
- Updatie and its System update tab are new and have had little testing on real computers: please [report anything odd](https://github.com/normanlove/tinkerie/issues).

Licensed under GPL-3.0-or-later.

Windows code signing is being set up (until then Windows may warn about an unrecognised app): free code signing provided by [SignPath.io](https://signpath.io), certificate by [SignPath Foundation](https://signpath.org). See the [code signing policy](https://tinkerie.net/code-signing.html) and [privacy statement](https://tinkerie.net/code-signing.html#privacy).
