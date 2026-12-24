# Micbogle

Use your Android phone as a microphone on Windows.

## Setup

1. **PC:** open `Micbogle.exe`. The first time, click **Install microphone device**, finish the
   VB-CABLE setup, and restart Windows. If Windows Firewall asks, allow Micbogle.
2. **Phone:** install `Micbogle.apk`, with the phone on the same Wi-Fi as the PC.
3. Open both and tap **Connect**. The phone finds the PC by itself; if it doesn't, type in the
   address shown on the PC.
4. In Discord, OBS, a game or Windows' own settings, choose **CABLE Output** as the microphone.

Needs Android 8 or newer, and 64-bit Windows 10 or 11.

The sound goes straight from phone to PC, unencrypted, and any phone on your network can connect
while Micbogle is open on the PC. Use it on networks you trust.

## Downloads

Every push builds both apps: see the **Actions** tab, under a run's *Artifacts*. Pushing a tag
such as `v1.0` also puts them on the **Releases** page.

Neither app is signed with a paid certificate, so Windows SmartScreen and Android will warn
about an unknown developer.

### Updating the APK without uninstalling (optional)

Android only updates an app signed with the same key, and GitHub makes a new throwaway key for
each build. To keep one key, create it once:

```
keytool -genkeypair -keystore micbogle.jks -alias micbogle -keyalg RSA -keysize 4096 -validity 10000
```

Then add two repository secrets: `ANDROID_KEYSTORE_BASE64` (the output of
`base64 -w0 micbogle.jks`) and `ANDROID_KEYSTORE_PASSWORD`. Keep a copy of the file.

## Credits

The virtual microphone is [VB-CABLE](https://www.vb-cable.com) by VB-Audio. VB-CABLE is
donationware: if you find it useful, please support them.
