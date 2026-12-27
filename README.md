# Micbogle

Use your phone as a microphone on your computer. Any phone app below works with any computer app.
The phone can also be a [gamepad for mGBA](#mgba-gamepad).

Get everything from the [latest release](https://github.com/dqfc/micbogle/releases/latest), or see
the [website](https://dqfc.github.io/micbogle/), which also explains how to install it with apt.

## Computer

**Windows** (64-bit, 10 or 11): open `Micbogle.exe`. The first time, click **Install microphone
device**, finish the VB-CABLE setup, and restart Windows. If Windows Firewall asks, allow Micbogle.
In your apps, choose **CABLE Output** as the microphone.

**Linux** (64-bit Intel/AMD, with PipeWire or PulseAudio): install `micbogle.deb`, or unpack
`micbogle-linux.tar.gz` and run `micbogle`. Nothing else to install. In your apps, choose
**Micbogle** as the microphone; it exists while Micbogle is open. If you use a firewall, allow
port 48123 for TCP and UDP.

## Phone

**Android** (8 or newer): install `Micbogle.apk`.

**iPhone** (iOS 15 or newer): `Micbogle.ipa` is unsigned, because Apple charges for signing. Install
it with a tool such as [Sideloadly](https://sideloadly.io) or [AltStore](https://altstore.io), which
signs it with your own Apple ID. With a free Apple ID it stops working after 7 days until you install
it again. Allow the microphone and Local Network when asked.

## Use

With both on the same Wi-Fi, open Micbogle on the computer and the phone, and tap **Connect**. The
phone finds the computer by itself; if it doesn't, type in the address shown on the computer. It
keeps working with the phone's screen off.

### mGBA gamepad

Tap **mGBA** instead of Connect, and the phone becomes a Game Boy Advance gamepad. On the computer,
select the [mGBA](https://mgba.io) window. There is nothing to set up: Micbogle presses the keys mGBA
uses by default (X, Z, A, S, Enter, Backspace and the arrows). They go to whichever window is
selected, so keep that mGBA. This doesn't need VB-CABLE, and works next to the microphone.

On Linux with Wayland, pressing keys needs a permission that the `.deb` sets up. With the `.tar.gz`,
run this once and restart:

```
echo 'KERNEL=="uinput", SUBSYSTEM=="misc", TAG+="uaccess", OPTIONS+="static_node=uinput"' |
  sudo tee /etc/udev/rules.d/60-micbogle.rules
```

It lets every program you run press keys, as programs on X11 and Windows always can.

### Privacy

The sound and buttons go straight from phone to computer, unencrypted, and any phone on your network
can connect while Micbogle is open on the computer. That includes pressing the keys above.
Use it on networks you trust.

Windows and Android will warn about an unknown developer, because the apps have no paid certificate.

## Building

GitHub builds every push: see the **Actions** tab, under a run's *Artifacts*. Pushing a tag such as
`v1.1.0` publishes a release with that version. To build without a release, use **Run workflow** there.

- `android/` and `ios/` are the phone apps.
- `pc/` is the Windows and Linux app, in Go. Linux needs `libpulse-dev` to build.

The website is on the `gh-pages` branch. The apt repository is [dqfc/apt](https://github.com/dqfc/apt),
which picks up the `.deb` from each new release within about an hour.

### Updating the APK without uninstalling (optional)

Android only updates an app signed with the same key, and GitHub makes a new throwaway key for
each build. To keep one key, create it once:

```
keytool -genkeypair -keystore micbogle.jks -alias micbogle -keyalg RSA -keysize 4096 -validity 10000
```

Then add two repository secrets: `ANDROID_KEYSTORE_BASE64` (the output of
`base64 -w0 micbogle.jks`) and `ANDROID_KEYSTORE_PASSWORD`. Keep a copy of the file.

## Credits

The virtual microphone on Windows is [VB-CABLE](https://www.vb-cable.com) by VB-Audio. VB-CABLE is
donationware: if you find it useful, please support them.
