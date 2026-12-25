@echo off
setlocal
rem Use an x64 VS Developer Command Prompt, Windows SDK 26100, Go, NSIS 3.
pushd "%~dp0"
set "B=%CD%\build"
if not exist "%B%" mkdir "%B%"
where cl.exe >nul || goto :fail
where makensis.exe >nul || goto :fail
cl.exe /nologo /std:c++17 /O2 /GS /GR- /Zl /Oi /D_AMD64_=1 /DAMD64 /D_WIN32_WINNT=0x0A00 /DNTDDI_VERSION=0x0A00000F /DUNICODE /D_UNICODE /c camera\Camera.cpp /Fo"%B%\Camera.obj" || goto :fail
link.exe /nologo /DLL /ENTRY:Loader /NODEFAULTLIB /DYNAMICBASE /NXCOMPAT /OPT:REF /OPT:ICF /RELEASE /OUT:"%B%\PCRemoteCamera.dll" "%B%\Camera.obj" mfplat.lib mf.lib mfuuid.lib mfsensorgroup.lib uuid.lib ole32.lib ksuser.lib advapi32.lib kernel32.lib ntdll.lib bufferoverflowu.lib libvcruntime.lib libucrt.lib || goto :fail
set "GOOS=windows"
set "GOARCH=amd64"
set "CGO_ENABLED=0"
cd ..
go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o "%B%\PCRemote.exe" . || goto :fail
cd native
makensis.exe /V3 "/DBIN=%B%" "/DOUT=%B%" "setup\Installer.nsi" || goto :fail
echo Unsigned test installer in %B%
popd
exit /b 0
:fail
echo Build stopped. Check the first error above.
popd
exit /b 1
