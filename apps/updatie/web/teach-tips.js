// Updatie teaching-mode explanations, shown by teach.js. Created by nrmluvdev.
window.TEACH = {
  app: "Updatie",
  intro: "Point at any button or panel in Updatie to learn what it does.",
  tips: {
    "Scan again": ["Scan again", "Looks at the computer's devices again and asks Windows Update whether newer or missing drivers are available. Nothing is installed by this."],
    "Save the device list|Save report": ["Save report", "Saves a plain text list of your devices, their driver versions and which ones need attention, to keep or send to someone helping you."],
    "Teaching tips (F2)": ["Teaching tips", "Turns these explanations on or off. The F2 key does the same."],
    "Update all drivers": ["Update all drivers", "The one-click job: makes a System Restore point, downloads every driver Windows Update offers for this computer (missing and out-of-date ones), installs them one by one, and checks again. It never restarts the computer. When it finishes you decide when to restart."],
    "Stop after this driver|Stop after this one": ["Stop after this one", "Finishes the driver being installed now (stopping half way could damage it) and skips the rest."],
    "Restart now": ["Restart now", "Restarts the computer after a 60 second countdown, which you can cancel. Some drivers only start working after a restart. Updatie only restarts when you press this."],
    "Cancel the restart|Cancel restart": ["Cancel restart", "Stops the restart countdown. Your new drivers will finish setting up the next time you restart."],
    "Connected devices": ["Connected devices", "The things plugged in or built in that you'd think of as hardware: graphics, sound, network, USB devices, monitors, printers, cameras, drives."],
    "Needs attention": ["Needs attention", "Only the devices with a missing, faulty or out-of-date driver."],
    "All hardware": ["All hardware", "Everything Windows lists, including the computer's internal plumbing."],
    "Search devices": ["Search", "Type part of a device's name, maker or group to find it."],
    "Drivers": ["Drivers tab", "Lists your devices and installs missing and out-of-date drivers from Windows Update."],
    "System update": ["System update tab", "Finds out which version of Windows, Linux or macOS you have and installs the newest one without waiting for the system to offer it. On Windows it also shows what has been holding the update back."],
    "Update now": ["Update now", "Installs the ticked updates. For a whole new version it asks first, because that takes a long time. Updatie never restarts the computer by itself: when it finishes you choose when."],
    "Fix all of these": ["Fix all of these", "Removes the settings that stop Windows offering you the new version (a locked version number, delayed feature updates, a switched-off update service). Each setting is saved to a .reg file first so it can be put back."],
    "Save the activity log|Save log": ["Save log", "Saves everything Updatie did and every error message to a text file, to send to someone helping you if an update fails."],
    "Include this": ["Include this", "Tick the updates you want installed. Packages and monthly updates are ticked for you; a new version is ticked only when it is the recommended way."],
  },
};
