# PC Remote · Desktop Receiver

[![Your phone. Your remote.](showcase/cover.png)](https://pcremote.sursite.in/)

[![Website](showcase/site.svg)](https://pcremote.sursite.in/) [![Google Play](showcase/android.svg)](https://play.google.com/store/apps/details?id=pcremote.sursite.in) [![30s demo](showcase/demo.svg)](https://github.com/SuryagopalDhara/PC-Remote-ALL/releases/download/v1.9.0/PC-Remote-30s.mp4) [![All releases](showcase/releases.svg)](https://github.com/SuryagopalDhara/PC-Remote-ALL/releases)

Control your PC from your Android phone. Pair directly over Bluetooth for basic mouse and keyboard input on compatible devices. For local Wi-Fi or USB tethering, install the desktop receiver below.

## Downloads · v1.9.0

[![Windows setup](showcase/get0.svg)](https://github.com/SuryagopalDhara/PC-Remote-ALL/releases/download/v1.9.0/PC-Remote-Setup-1.9.0-x64.exe) [![Windows ZIP](showcase/get1.svg)](https://github.com/SuryagopalDhara/PC-Remote-ALL/releases/download/v1.9.0/PC-Remote-Windows-1.9.0.zip) [![macOS ZIP](showcase/get2.svg)](https://github.com/SuryagopalDhara/PC-Remote-ALL/releases/download/v1.9.0/PC-Remote-macOS-1.9.0.zip) [![Linux ZIP](showcase/get3.svg)](https://github.com/SuryagopalDhara/PC-Remote-ALL/releases/download/v1.9.0/PC-Remote-Linux-1.9.0.zip)

Windows 11 x64 users can choose Setup. For Windows 10 or other processor types, use the portable ZIP. Extract the complete archive before starting the launcher. See the platform requirements below.

[Verify downloads with SHA-256](https://github.com/SuryagopalDhara/PC-Remote-ALL/releases/download/v1.9.0/SHA256SUMS.txt) · [Android app](https://play.google.com/store/apps/details?id=pcremote.sursite.in) · [Support](mailto:contact@sursite.in)

This repository contains the desktop receiver only. The Android app, website and private support service are separate.

## Connect

1. Download the matching desktop preview above and start it on a trusted network. Use the system tray to reopen it on Windows.
2. On the phone select Wi-Fi or USB tethering. Compare the 12 PC ID digits and enter the PIN displayed by your receiver or your chosen password. Do not share these values.
3. Test the mouse and keyboard in an empty editor. Gamepad sends keyboard keys by default. Use Controller auto only for compatible software. The Windows preview does not install a virtual controller driver. Lock blocks new connections. Disconnect to end a current session.

| Build | Requirements |
| --- | --- |
| Windows portable | Windows 10/11 with WebView2, x86, x64 or ARM64 |
| Windows installer | Windows 11 x64. Optional virtual camera and browser microphone |
| macOS | macOS 11+, Intel or Apple Silicon. Review Accessibility permissions |
| Linux | X11 and XTEST. x86, x64, ARMv7 or ARM64. GTK 3 and WebKitGTK 4.1 enable the embedded GUI on supported 64-bit systems |

Windows has the richest media and Studio integration. See [the native guide](native/README.md) for test coverage, limitations and signing requirements. Installer builds are unsigned. The macOS build is not notarized. Do not turn off OS security features. The experimental system microphone driver is excluded from the installer.

## Android controls

![Mouse and keyboard, landscape gamepad, media, shortcuts, Studio, connections and themes](showcase/screens.jpg)

## Build from source

Use Go 1.23.6 or newer and Python 3.9+. In this directory, run

    go mod download
    go test ./...
    python3 packaging/build.py --windows

This generates portable archives for all three systems. Build the local receiver with go build . instead if preferred. On Windows use py in place of python3. Resources in the Windows .syso files can be regenerated from packaging/remote.ico and packaging/receiver.manifest with akavel/rsrc using -arch amd64, 386 and arm64 respectively. The launcher uses the 386 resource. For the optional native setup follow native/README.md.

## Report a problem

Include the operating system, processor type, app versions and steps to reproduce. Remove private addresses, pairing information and personal data. Report security concerns privately to contact@sursite.in.

## License

Original receiver code is distributed under the [MIT License](LICENSE). Keep the existing dependency notices in packaging/Licenses and the separate third-party terms and attribution in native/mic. The license applies to this desktop project only. It grants no rights to Sursite trademarks or to the separate Android app or web services.
