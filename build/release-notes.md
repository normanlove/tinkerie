> ⚠️ **Tinkerie is in alpha.** Everything works, but it's still being tested on real hardware, so expect rough edges and changes. Please [report](https://github.com/normanlove/tinkerie/issues) anything that doesn't work.

Free maker tools by **nrmluvdev**: Wirie, Makie, Tunie, Flashie, Scopie, Meterie, Probie, Codie and Fixie in one program.

### Which file?
- **Windows 10/11:** `Tinkerie-{VERSION}-windows.exe` (just run it), or `Tinkerie-{VERSION}-windows.zip` if your connection blocks .exe downloads (it also has the source)
- **Mac:** `…-mac-apple-silicon.zip` (M1 or newer) or `…-mac-intel.zip`
- **Linux PC:** `…-linux-x86_64.tar.gz`
- **Raspberry Pi:** `…-pi-64bit.tar.gz` (64-bit Raspberry Pi OS) or `…-pi-32bit.tar.gz`

Each package has a *READ ME FIRST.txt*.

<!-- release notes for 0.34.0-alpha: package.sh checks this line, so update the notes with every version -->
### New in {VERSION}
- **New app: Drivie**, a driver checker and updater for Windows.
  - It scans the computer and lists every device and peripheral with its driver, and marks the ones whose drivers are missing, faulty or out of date.
  - One button, **Update all drivers**, makes a System Restore point, then downloads and installs every driver Windows Update offers, one at a time, and checks again.
  - It never restarts the computer by itself. When everything is finished it tells you which drivers need a restart, and *Restart now* (a 60 second countdown you can cancel) is up to you.
  - Drivers come only from Windows Update. On Linux, Mac and Raspberry Pi Drivie lists hardware only, and Tinkerie web shows a demo PC.
  - Drivie is brand new and has had little testing on real Windows PCs: please [report anything odd](https://github.com/normanlove/tinkerie/issues).
- Also in 0.33.0: Flashie makes PC install drives (Linux distributions, Windows 11 and 10), and Makie has Gridfinity bins and baseplates.

Licensed under GPL-3.0-or-later.

Windows code signing is being set up (until then Windows may warn about an unrecognised app): free code signing provided by [SignPath.io](https://signpath.io), certificate by [SignPath Foundation](https://signpath.org). See the [code signing policy](https://tinkerie.net/code-signing.html) and [privacy statement](https://tinkerie.net/code-signing.html#privacy).
