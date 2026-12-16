; NSIS installer for Open App Localizer (SPEC §20.2).
;
; Per-user, not per-machine: the app runs as one person, keeps its data in
; their profile, and updates itself by replacing its own .exe, which it can
; only do in a folder that person can write to. A per-machine install would
; need administrator rights for a program that needs none.
;
; Built by .github/workflows/desktop.yml:
;   makensis -DVERSION=X.Y.Z -DSOURCE_EXE=… -DOUTFILE=… build/windows/installer.nsi

!include "MUI2.nsh"

!ifndef VERSION
  !define VERSION "0.0.0"
!endif
!ifndef SOURCE_EXE
  !define SOURCE_EXE "..\bin\OpenAppLocalizer.exe"
!endif
; CI passes an absolute path; makensis otherwise writes next to this script.
!ifndef OUTFILE
  !define OUTFILE "OpenAppLocalizer-Setup.exe"
!endif

!define APPNAME "Open App Localizer"
!define EXENAME "OpenAppLocalizer.exe"
!define REGKEY "Software\OpenAppLocalizer"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\OpenAppLocalizer"

Name "${APPNAME}"
OutFile "${OUTFILE}"
Unicode true
RequestExecutionLevel user
InstallDir "$LOCALAPPDATA\Programs\${APPNAME}"
InstallDirRegKey HKCU "${REGKEY}" "InstallDir"
ShowInstDetails show
ShowUnInstDetails show

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${APPNAME}"
VIAddVersionKey "FileDescription" "${APPNAME} installer"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Copyright (C) 2026 Mark Licsauer. MPL-2.0."

!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!define MUI_FINISHPAGE_RUN "$INSTDIR\${EXENAME}"

!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Section "${APPNAME}" SecMain
  SetOutPath "$INSTDIR"
  File "/oname=${EXENAME}" "${SOURCE_EXE}"

  WriteRegStr HKCU "${REGKEY}" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayName" "${APPNAME}"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTKEY}" "Publisher" "Mark Licsauer"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayIcon" "$INSTDIR\${EXENAME},0"
  WriteRegStr HKCU "${UNINSTKEY}" "UninstallString" "$\"$INSTDIR\Uninstall.exe$\""
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoRepair" 1

  CreateShortCut "$SMPROGRAMS\${APPNAME}.lnk" "$INSTDIR\${EXENAME}" "" "$INSTDIR\${EXENAME}" 0
  WriteUninstaller "$INSTDIR\Uninstall.exe"
SectionEnd

Section "Uninstall"
  Delete "$SMPROGRAMS\${APPNAME}.lnk"
  Delete "$INSTDIR\${EXENAME}"
  ; What the updater leaves beside it (internal/update/applier_windows.go):
  ; the build it replaced and any half-finished swap.
  Delete "$INSTDIR\${EXENAME}.old"
  Delete "$INSTDIR\${EXENAME}.new"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"

  ; Settings, clones and the keychain entry are the user's, and stay; the
  ; docs' Uninstall page says where they are.
  DeleteRegKey HKCU "${REGKEY}"
  DeleteRegKey HKCU "${UNINSTKEY}"
SectionEnd
