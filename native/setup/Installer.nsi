Unicode true
!include "MUI2.nsh"
!include "x64.nsh"
!include "LogicLib.nsh"
!define CAM "Software\Classes\CLSID\{87822CD6-4BD1-44AE-AB44-1A6FACB74C22}"
!define CHR "Software\Google\Chrome\NativeMessagingHosts\in.sursite.pcremote"
!define EDGE "Software\Microsoft\Edge\NativeMessagingHosts\in.sursite.pcremote"
!define UN "Software\Microsoft\Windows\CurrentVersion\Uninstall\SursitePCRemote"
!define RUN "Software\Microsoft\Windows\CurrentVersion\Run"
!define MUI_ICON "..\..\packaging\remote.ico"
!define MUI_UNICON "..\..\packaging\remote.ico"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "PC Remote 1.9 for Windows 11"
!define MUI_WELCOMEPAGE_TEXT "Install the Receiver, PC Remote Camera and the optional Web mic files for Chrome and Edge.$\r$\n$\r$\nQuit any previous receiver from its tray menu and close video calls first.$\r$\n$\r$\nThis preview does not install a system microphone driver. Web mic requires one manual browser setup."
!define MUI_FINISHPAGE_TEXT "Open PC Remote from the Start menu. Pair your phone over Wi-Fi or USB tethering, then open Studio to enable your camera or web mic.$\r$\n$\r$\nOpen PC Remote Guide from Start for the Bengali instructions."
Name "PC Remote"
OutFile "${OUT}\PC-Remote-Setup-1.9.0-x64.exe"
VIProductVersion "1.9.0.0"
VIAddVersionKey "ProductName" "PC Remote"
VIAddVersionKey "FileDescription" "PC Remote Receiver and Camera setup"
VIAddVersionKey "CompanyName" "Sursite"
VIAddVersionKey "LegalCopyright" "Sursite"
VIAddVersionKey "FileVersion" "1.9.0.0"
RequestExecutionLevel admin
ManifestDPIAware true
SetCompressor /SOLID lzma
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Function .onInit
 SetRegView 64
 ${IfNot} ${IsNativeAMD64}
   MessageBox MB_ICONSTOP "This installer requires an Intel or AMD x64 edition of Windows 11."
   Abort
 ${EndIf}
 ReadRegStr $0 HKLM "SOFTWARE\Microsoft\Windows NT\CurrentVersion" "CurrentBuildNumber"
 ${If} $0 < 22000
   MessageBox MB_ICONSTOP "The built-in camera requires Windows 11 (build 22000 or newer)."
   Abort
 ${EndIf}
FunctionEnd

Section "PC Remote"
 SetRegView 64
 SetShellVarContext all
 StrCpy $INSTDIR "$PROGRAMFILES64\Sursite\PC Remote"
 SetOutPath "$INSTDIR"
 SetOverwrite on
 File "${BIN}\PCRemote.exe"
 File "${BIN}\PCRemoteCamera.dll"
 File "host.json"
 File "START-HERE-BN.txt"
 SetOutPath "$INSTDIR\WebMic"
 File "..\webmic\*.*"
 SetOutPath "$INSTDIR\Licenses"
 File "..\..\packaging\Licenses\*.txt"
 SetOutPath "$INSTDIR"
 ClearErrors
 WriteRegStr HKLM "${CAM}" "" "PC Remote Camera Source"
 WriteRegStr HKLM "${CAM}\InprocServer32" "" "$INSTDIR\PCRemoteCamera.dll"
 WriteRegStr HKLM "${CAM}\InprocServer32" "ThreadingModel" "Both"
 WriteRegStr HKLM "${CHR}" "" "$INSTDIR\host.json"
 WriteRegStr HKLM "${EDGE}" "" "$INSTDIR\host.json"
 WriteUninstaller "$INSTDIR\Uninstall.exe"
 WriteRegStr HKLM "${UN}" "DisplayName" "PC Remote Receiver and Camera"
 WriteRegStr HKLM "${UN}" "DisplayIcon" "$INSTDIR\PCRemote.exe"
 WriteRegStr HKLM "${UN}" "InstallLocation" "$INSTDIR"
 WriteRegStr HKLM "${UN}" "DisplayVersion" "1.9.0"
 WriteRegStr HKLM "${UN}" "Publisher" "Sursite"
 WriteRegStr HKLM "${UN}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
 WriteRegDWORD HKLM "${UN}" "NoModify" 1
 WriteRegDWORD HKLM "${UN}" "NoRepair" 1
 CreateShortcut "$SMPROGRAMS\PC Remote.lnk" "$INSTDIR\PCRemote.exe"
 CreateShortcut "$SMPROGRAMS\PC Remote Guide.lnk" "$INSTDIR\START-HERE-BN.txt"
 IfErrors 0 +2
 Abort "Some Windows components could not be registered. Close PC Remote and run Setup again."
SectionEnd

Section "Uninstall"
 SetRegView 64
 SetShellVarContext all
 StrCpy $INSTDIR "$PROGRAMFILES64\Sursite\PC Remote"
 ReadRegStr $0 HKCU "${RUN}" "PC Remote Receiver"
 ${If} $0 == '"$INSTDIR\PCRemote.exe" --signin'
   DeleteRegValue HKCU "${RUN}" "PC Remote Receiver"
 ${EndIf}
 DeleteRegKey HKLM "${CAM}"
 DeleteRegKey HKLM "${CHR}"
 DeleteRegKey HKLM "${EDGE}"
 DeleteRegKey HKLM "${UN}"
 Delete "$SMPROGRAMS\PC Remote.lnk"
 Delete "$SMPROGRAMS\PC Remote Guide.lnk"
 Delete /REBOOTOK "$INSTDIR\PCRemote.exe"
 Delete /REBOOTOK "$INSTDIR\PCRemoteCamera.dll"
 Delete "$INSTDIR\host.json"
 Delete "$INSTDIR\START-HERE-BN.txt"
 Delete "$INSTDIR\WebMic\manifest.json"
 Delete "$INSTDIR\WebMic\worker.js"
 Delete "$INSTDIR\WebMic\relay.js"
 Delete "$INSTDIR\WebMic\device.js"
 RMDir "$INSTDIR\WebMic"
 Delete "$INSTDIR\Licenses\Go-LICENSE.txt"
 Delete "$INSTDIR\Licenses\Receiver-MIT.txt"
 Delete "$INSTDIR\Licenses\WebView2Loader.txt"
 Delete "$INSTDIR\Licenses\crypto.txt"
 Delete "$INSTDIR\Licenses\go-ole.txt"
 Delete "$INSTDIR\Licenses\go-webview2.txt"
 Delete "$INSTDIR\Licenses\go-winloader.txt"
 Delete "$INSTDIR\Licenses\image.txt"
 Delete "$INSTDIR\Licenses\purego.txt"
 Delete "$INSTDIR\Licenses\sys.txt"
 Delete "$INSTDIR\Licenses\winrt-go.txt"
 Delete "$INSTDIR\Licenses\xgb.txt"
 RMDir "$INSTDIR\Licenses"
 Delete "$INSTDIR\Uninstall.exe"
 RMDir "$INSTDIR"
 RMDir "$PROGRAMFILES64\Sursite"
SectionEnd
