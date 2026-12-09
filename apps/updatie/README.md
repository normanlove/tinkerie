# Updatie

Driver checker and updater. Part of [Tinkerie](../../README.md), by nrmluvdev.

Updatie scans the computer it runs on, lists every device and peripheral (graphics, sound, network, USB, monitors, cameras, printers, drives…) with the driver each one is using, and shows which have **missing**, **faulty** or **out-of-date** drivers. One button, **Update all drivers**, then does the whole job:

1. scans the devices again,
2. asks Windows Update which drivers it offers this computer (new versions and ones for devices with no driver),
3. makes a System Restore point (if Windows allows it) so it can be undone,
4. downloads and installs each driver, one at a time,
5. asks Windows to look for new hardware and checks again.

**It never restarts the computer.** Some drivers only finish installing after a restart, so Updatie waits until the whole job is done and then shows a *Restart now* button. Restarting is always your choice: *Restart now* starts a 60 second countdown that you can cancel, or just close Updatie and restart later.

## Using it

Open Tinkerie and choose **Updatie** (or run `Tinkerie --app updatie`). Windows asks once whether Updatie may make changes to the computer (installing drivers needs administrator rights); choose **Yes**. If you choose No it still scans, but it can't install.

* **Connected devices / Needs attention / All hardware** filter the list. Search by name or maker.
* **Save report** saves the list as a text file you can keep or send to someone helping you.
* **Stop after this one** finishes the driver being installed and skips the rest.
* The *Drivers available* list shows what each driver is for, its date and size, and how each is going.

## What it can and can't do

* Drivers come from **Windows Update** (the same source as Settings ▸ Windows Update ▸ Optional updates ▸ Driver updates), so they are the ones Microsoft and the makers publish and sign. Updatie does not scrape driver websites or install unsigned drivers.
* A device Windows Update has no driver for stays marked *No driver*. Updatie shows its hardware ID, which you can search for or give to the maker.
* On Linux, Raspberry Pi and Mac, Updatie only lists hardware. Downloading and installing drivers is Windows-only.
* Run it with `UPDATIE_DEMO=1` to try the whole flow with made-up devices; nothing is installed or restarted.
* Environment: `UPDATIE_NO_ELEVATE=1` skips the administrator prompt (scan only).

## How it's built

Go, standard library only, like the rest of Tinkerie. Updatie is a small local web server (127.0.0.1, port 47826, falling back to any free port) with its window embedded. Windows is driven through the PowerShell that comes with it (`ps/*.ps1`, embedded): WMI (`Win32_PnPEntity`, `Win32_PnPSignedDriver`) for the devices and the Windows Update Agent COM API for finding, downloading and installing drivers. `engine.go` holds the one-click flow and is the same on every system; `backend_windows.go` (Windows), `sysfs_other.go` (Linux) and `demo.go` are the three backends.
