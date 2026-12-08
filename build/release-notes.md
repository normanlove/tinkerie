> ⚠️ **Tinkerie is in alpha.** Everything works, but it's still being tested on real hardware, so expect rough edges and changes. Please [report](https://github.com/normanlove/tinkerie/issues) anything that doesn't work.

Free maker tools by **nrmluvdev**: Wirie, Makie, Tunie, Flashie, Scopie, Meterie, Probie, Codie and Fixie in one program.

### Which file?
- **Windows 10/11:** `Tinkerie-{VERSION}-windows.exe` (just run it), or `Tinkerie-{VERSION}-windows.zip` if your connection blocks .exe downloads (it also has the source)
- **Mac:** `…-mac-apple-silicon.zip` (M1 or newer) or `…-mac-intel.zip`
- **Linux PC:** `…-linux-x86_64.tar.gz`
- **Raspberry Pi:** `…-pi-64bit.tar.gz` (64-bit Raspberry Pi OS) or `…-pi-32bit.tar.gz`

Each package has a *READ ME FIRST.txt*.

<!-- release notes for 0.33.0-alpha: package.sh checks this line, so update the notes with every version -->
### New in {VERSION}
- **Flashie can make PC install drives.** The Write image tab has a new "PC (Intel / AMD, 64-bit)" choice:
  - Linux for PCs: Ubuntu, Debian, Fedora, Linux Mint, Arch, openSUSE, Pop!_OS, Kali, Rocky, AlmaLinux and Alpine, found live from each project's own site and checked against its published checksum;
  - Windows 11 and 10: Flashie asks Microsoft for the official ISO in your language and turns it into a UEFI USB installer. If Microsoft refuses the automatic download on your connection, download the ISO in your browser and pick it with "Use my own image file".
- **Makie has Gridfinity**: bins and baseplates, with magnet holes, stacking lips and dividers.
- Also in 0.32.1: Tinkerie web keeps every tab and app's work apart, with Clear my data buttons for shared computers.

Licensed under GPL-3.0-or-later.

Windows code signing is being set up (until then Windows may warn about an unrecognised app): free code signing provided by [SignPath.io](https://signpath.io), certificate by [SignPath Foundation](https://signpath.org). See the [code signing policy](https://tinkerie.net/code-signing.html) and [privacy statement](https://tinkerie.net/code-signing.html#privacy).
