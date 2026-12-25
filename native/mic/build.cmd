@echo off
setlocal
rem Development only. This builds an unsigned image. No signing or installation.
pushd "%~dp0"
set "B=%CD%\build"
if not exist "%B%" mkdir "%B%"
if "%WindowsSdkDir%"=="" goto :fail
set "V=10.0.26100.0"
set "I=%WindowsSdkDir%Include"
set "K=%WindowsSdkDir%Lib"
if not exist "%I%\%V%\km\ntddk.h" goto :fail
if not exist "%I%\wdf\kmdf\1.31\wdf.h" goto :fail
cd Source
for %%D in (Main Filters Utilities Inc) do (
 for %%F in (%%D\*.cpp) do (
  cl.exe /nologo /kernel /std:c++17 /O2 /GS /GR- /Zl /Oi /D_NEW_DELETE_OPERATORS_ /D_KERNEL_MODE /D_AMD64_=1 /DAMD64 /D_WIN32_WINNT=0x0A00 /DNTDDI_VERSION=0x0A00000A /DWINVER=0x0a00 /DUNICODE /D_UNICODE /DPC_IMPLEMENTATION /DDEBUG_LEVEL=DEBUGLVL_TERSE /DDEPRECATE_DDK_FUNCTIONS=1 /I. /IInc /IMain /IFilters /IUtilities /I"%I%\wdf\kmdf\1.31" /I"%I%\%V%\km" /I"%I%\%V%\km\crt" /I"%I%\%V%\shared" /c "%%F" /Fo"%B%\%%~nF.obj" || goto :fail
 )
)
cd "%B%"
link.exe /nologo /MACHINE:X64 /DRIVER:WDM /SUBSYSTEM:NATIVE,10.0 /NODEFAULTLIB /ENTRY:FxDriverEntry /DYNAMICBASE /NXCOMPAT /INTEGRITYCHECK /OPT:REF /OPT:ICF /RELEASE /OUT:PCRMic.sys adapter.obj basetopo.obj common.obj mintopo.obj minwavert.obj minwavertstream.obj NewDelete.obj hw.obj kshelper.obj micarraytopo.obj /LIBPATH:"%K%\%V%\km\x64" /LIBPATH:"%K%\wdf\kmdf\x64\1.31" ntoskrnl.lib hal.lib wmilib.lib ks.lib portcls.lib stdunk.lib libcntpr.lib bufferoverflowfastfailk.lib wdfldr.lib wdfdriverentry.lib wdmsec.lib || goto :fail
copy /Y "%~dp0PCRMic.inf" "%B%\" >nul
echo Unsigned build in %B%. Requires validation, catalog and Microsoft signing before deployment.
popd
exit /b 0
:fail
echo Use an x64 Developer Command Prompt with WDK 26100 and KMDF 1.31.
popd
exit /b 1
