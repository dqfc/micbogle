---
layout: default
title: Micbogle
---

Open Micbogle on your phone and your computer, tap **Connect**, and your phone is the microphone.
Any phone app works with any computer app, as long as both are on the same Wi-Fi.

## Download

| Computer | Phone |
|:--|:--|
| [Windows](https://github.com/dqfc/micbogle/releases/latest/download/Micbogle.exe) | [Android](https://github.com/dqfc/micbogle/releases/latest/download/Micbogle.apk) |
| [Linux (.deb)](https://github.com/dqfc/micbogle/releases/latest/download/micbogle.deb) | [iPhone (unsigned .ipa)](https://github.com/dqfc/micbogle/releases/latest/download/Micbogle.ipa) |
| [Linux (.tar.gz)](https://github.com/dqfc/micbogle/releases/latest/download/micbogle-linux.tar.gz) | |

## Install on Linux with apt

For Ubuntu 22.04, Debian 12, Linux Mint 21 and newer, on 64-bit Intel or AMD. Updates then arrive
with the rest of your system's.

```bash
sudo wget -O /etc/apt/keyrings/dqfc.gpg https://dqfc.github.io/apt/dqfc.gpg
echo "deb [signed-by=/etc/apt/keyrings/dqfc.gpg arch=amd64] https://dqfc.github.io/apt stable main" | sudo tee /etc/apt/sources.list.d/dqfc.list
sudo apt update
sudo apt install micbogle
```

This adds the [dqfc apt repository](https://dqfc.github.io/apt/), which has other apps too.

**Added it before it moved?** If your `micbogle.list` points to `dqfc.github.io/micbogle/apt`, run the
commands above, then remove the old entry:

```bash
sudo rm /etc/apt/sources.list.d/micbogle.list /etc/apt/keyrings/micbogle.gpg
```

To uninstall Micbogle, run `sudo apt remove micbogle`.

## Set up

**Windows:** the first time, click **Install microphone device**, finish the VB-CABLE setup and
restart Windows. In your apps, choose **CABLE Output** as the microphone.

**Linux:** in your apps, choose **Micbogle** as the microphone. It is there while Micbogle is open.

**Android:** needs Android 8 or newer.

**iPhone:** needs iOS 15 or newer, and a tool such as [Sideloadly](https://sideloadly.io) or
[AltStore](https://altstore.io) to install it with your own Apple ID. With a free Apple ID it stops
working after 7 days until you install it again.

Windows and Android warn about an unknown developer, because the apps have no paid certificate.

## Good to know

The sound goes straight from phone to computer over your own network. It is not encrypted, and any
phone on that network can connect while Micbogle is open on the computer, so use it on networks you
trust.

The virtual microphone on Windows is [VB-CABLE](https://www.vb-cable.com) by VB-Audio, which is
donationware. If you find it useful, please support them.
