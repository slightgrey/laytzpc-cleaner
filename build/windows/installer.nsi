# The installer and uninstaller. "wails3 task package" builds them in two steps,
# because the uninstaller must be signed before it goes into the installer:
#   1. with UNINSTALLER set, only to save the uninstaller there
#   2. with FROM set to the folder with all programs, to make the installer
# Both also need VERSION and OUT.
#
# Unlike most installers, this one never removes a folder with everything in it.
# It only removes the files that it installed, by name.
Unicode true
SetCompressor /SOLID lzma
RequestExecutionLevel admin
ManifestDPIAware true
ManifestSupportedOS Win10

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "WinVer.nsh"
!include "x64.nsh"

!define NAME "LaytzPC Cleaner"
!define ID "laytzpc-cleaner"
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${ID}"

Name "${NAME}"
OutFile "${OUT}"
BrandingText " "
# Always the same folder, which only admins can change. The admin helper must
# not be somewhere that other programs can replace it.
InstallDir "$PROGRAMFILES64\${NAME}"

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${NAME}"
VIAddVersionKey "FileDescription" "${NAME} installer"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "CompanyName" "LaytzPC"
VIAddVersionKey "LegalCopyright" "MIT License"

!ifdef UNINSTALLER
  !uninstfinalize 'copy /y "%1" "${UNINSTALLER}"' = 0
!endif

!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "installer.bmp"
!define MUI_WELCOMEFINISHPAGE_BITMAP_STRETCH AspectFitHeight
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TEXT "This installs ${NAME} ${VERSION} for everyone who uses this PC.$\r$\n$\r$\nIf ${NAME} is open, close it first."
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_NOREBOOTSUPPORT
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "Open ${NAME}"
!define MUI_FINISHPAGE_RUN_FUNCTION RunAsUser
!insertmacro MUI_PAGE_FINISH
!ifdef UNINSTALLER
  !insertmacro MUI_UNPAGE_CONFIRM
  !insertmacro MUI_UNPAGE_INSTFILES
!endif
!insertmacro MUI_LANGUAGE "English"

# Going through File Explorer starts the app without admin rights.
Function RunAsUser
  Exec '"$WINDIR\explorer.exe" "$INSTDIR\${ID}.exe"'
FunctionEnd

# Stops here until the app is closed. A running program can't be opened for
# writing, and opening it doesn't change it.
!macro WaitUntilClosed
  StrCpy $1 0
  ${Do}
    ${IfNot} ${FileExists} "$INSTDIR\${ID}.exe"
      ${Break}
    ${EndIf}
    ClearErrors
    FileOpen $0 "$INSTDIR\${ID}.exe" a
    ${IfNot} ${Errors}
      FileClose $0
      ${Break}
    ${EndIf}
    IntOp $1 $1 + 1
    ${If} $1 < 10 # it may be closing right now
      Sleep 500
      ${Continue}
    ${EndIf}
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "${NAME} is still open. Close it, then choose Retry." /SD IDCANCEL IDRETRY +3
    SetErrorLevel 2
    Quit
  ${Loop}
!macroend

Function .onInit
  ${IfNot} ${IsNativeAMD64}
    MessageBox MB_OK|MB_ICONSTOP "${NAME} needs a PC with a 64-bit Intel or AMD processor." /SD IDOK
    SetErrorLevel 3
    Quit
  ${EndIf}
  ${IfNot} ${AtLeastBuild} 19045
    MessageBox MB_OK|MB_ICONSTOP "${NAME} needs Windows 11, or Windows 10 version 22H2. Update Windows, then try again." /SD IDOK
    SetErrorLevel 3
    Quit
  ${EndIf}
  SetRegView 64
  StrCpy $INSTDIR "$PROGRAMFILES64\${NAME}" # ignores /D= on the command line
FunctionEnd

Section
!ifdef UNINSTALLER
  WriteUninstaller "$INSTDIR\uninstall.exe"
!else
  SetShellVarContext all
  !insertmacro WaitUntilClosed
  SetOutPath "$INSTDIR"
  File "${FROM}\${ID}.exe"
  File "${FROM}\${ID}-helper.exe"
  File "${FROM}\LICENSE.txt"
  File "${FROM}\THIRD-PARTY-NOTICES.txt"
  File "${FROM}\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\${NAME}.lnk" "$INSTDIR\${ID}.exe"
  WriteRegStr HKLM "${KEY}" "DisplayName" "${NAME}"
  WriteRegStr HKLM "${KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${KEY}" "Publisher" "LaytzPC"
  WriteRegStr HKLM "${KEY}" "DisplayIcon" "$INSTDIR\${ID}.exe"
  WriteRegStr HKLM "${KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKLM "${KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKLM "${KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKLM "${KEY}" "NoModify" 1
  WriteRegDWORD HKLM "${KEY}" "NoRepair" 1
  SectionGetSize 0 $0
  WriteRegDWORD HKLM "${KEY}" "EstimatedSize" $0
!endif
SectionEnd

!ifdef UNINSTALLER
Function un.onInit
  SetRegView 64
  ${IfNot} ${FileExists} "$INSTDIR\${ID}.exe"
    MessageBox MB_OK|MB_ICONSTOP "${NAME} isn't in this folder." /SD IDOK
    Quit
  ${EndIf}
FunctionEnd

Section "Uninstall"
  !insertmacro WaitUntilClosed

  # The answer is No unless the user picks Yes, also without any windows (/S).
  # The app removes its own data, so that its safety checks apply. It never
  # follows links and leaves files that it doesn't know.
  SetShellVarContext current
  ${If} ${FileExists} "$LOCALAPPDATA\${NAME}\*.*"
    MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "Do you also want to remove your settings, exclude list and cleanup history?$\r$\n$\r$\nThey are in $LOCALAPPDATA\${NAME}$\r$\n$\r$\nChoose No if you may install ${NAME} again." /SD IDNO IDNO keep
    DetailPrint "Removing settings and logs"
    ExecWait '"$INSTDIR\${ID}.exe" --remove-data' $0
    ${If} $0 <> 0
      MessageBox MB_OK|MB_ICONEXCLAMATION "Some of the settings and logs couldn't be removed. You can delete this folder yourself:$\r$\n$\r$\n$LOCALAPPDATA\${NAME}" /SD IDOK
    ${EndIf}
    keep:
  ${EndIf}

  SetShellVarContext all
  Delete "$SMPROGRAMS\${NAME}.lnk"
  Delete "$INSTDIR\${ID}.exe"
  Delete "$INSTDIR\${ID}-helper.exe"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\THIRD-PARTY-NOTICES.txt"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR" # only if it is empty
  DeleteRegKey HKLM "${KEY}"
SectionEnd
!endif
