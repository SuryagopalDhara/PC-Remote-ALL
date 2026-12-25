# Windows 11 x64 components

The main executable is the Go GUI receiver. It also hosts a narrow stdio endpoint for the web mic extension. The installer sets up the 64-bit COM registration and native messaging manifests in Program Files. It does not run the receiver elevated or enable startup. Startup is a per-user preference. Changing the receiver path can leave an older startup entry, so disable that entry in the old version before upgrading.

## Build

Open an x64 Visual Studio Developer Command Prompt with C++ tools, Windows SDK 10.0.26100.0, Go 1.23.6 or newer and NSIS 3 with makensis on PATH. Run build-windows.cmd. This builds the camera, GUI and unsigned setup under native/build. The script targets MSVC. The supplied preview used clang-cl 19, LLD and Windows SDK import libraries for the DLL, Go for the GUI and NSIS for the installer in a Linux cross-build. The Windows script has not been executed on a Windows host. Portable desktop archives from packaging/build.py do not register these components. The microphone kernel project has a separate build and license notices under mic.

## What has been checked

- Android debug JVM tests, installable and preview builds, release bundle and lint. The installable test APK uses a debug signing key. No private keys are shipped.
- Receiver race tests on Linux, Win64 compilation and vet, certificate and PIN rejection, two consecutive loopback TLS sessions, audio queues and JPEG conversion. A simulated output consumer checks signed PCM expansion, rotation and mirroring. A Windows build is necessary to exercise the actual system media APIs.
- ui-tests/native18.py loads the shipped UI and scripts in headless Chromium. The page and extension message ports are fixtures. The audio track, 48 kHz synthetic signal and stop operation use Web Audio. ui-tests/webmic18.py is a separate full Chromium integration test with a local synthetic host. This test still requires a full Chromium environment that can create a profile socket.
- Installer contents, extension ID and host allowlist, x64 PE exports and APK verification. No production signature is provided.

## Windows acceptance checks before release

1. Use a clean Windows 11 x64 test machine with WebView2 and camera access allowed. Check the publisher and source integrity before deployment. Quit a previous receiver. Install, then launch as the standard signed-in user. Pair an Android phone on a private Wi-Fi connection, compare PC IDs, and repeat over USB tethering.
2. Enable Camera at the phone and Use as camera on the PC. Confirm the new camera in Windows Camera and a second video application. Check a real moving image, orientation, front/rear selection, aspect ratio and delivery after closing and reopening the client. Stop on the phone and confirm the camera disappears. Verify no frozen frame persists across a new session.
3. Load the unpacked WebMic folder in Chrome or Edge. Reload an eligible meeting tab. Start the phone microphone and enable Web mic. Confirm that refusal transfers no audio. Approve the intended tab, request new audio and check the meter with a second participant. Check the tab badge, stop, navigation, timeout, disconnect and reconnection. Repeat in both browsers for Meet and Zoom web. Never use confidential calls for validation.
4. Confirm that a system recording device is not advertised on a machine without the signed driver. Test the optional cable path only with a separately provisioned cable. Validate simultaneous phone camera, mic and speaker, headset echo control and the tray Stop outputs command.
5. Remove the browser extension, disable startup, quit the receiver, uninstall, and confirm the COM and browser native host keys are gone. Settings intentionally persist for a reinstall.

## References

- https://learn.microsoft.com/en-us/windows/win32/api/mfvirtualcamera/nf-mfvirtualcamera-mfcreatevirtualcamera
- https://learn.microsoft.com/en-us/windows-hardware/drivers/install/kernel-mode-code-signing-policy--windows-vista-and-later-
- https://developer.chrome.com/docs/extensions/develop/concepts/native-messaging
