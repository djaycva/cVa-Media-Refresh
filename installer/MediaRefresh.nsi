; cVa Media Refresh installer (NSIS 3)
; Built by build.sh / build.ps1:  makensis -DVERSION=x.y.z installer/MediaRefresh.nsi
;
; - Asks for the Plex and Tautulli IP addresses, Plex token and Tautulli API key,
;   and saves them to C:\ProgramData\MediaRefresh\config.ini (prefilled when
;   setup is run again).
; - Installs to Program Files, adds Start menu (and optional desktop)
;   shortcuts, an Apps & features entry and an uninstaller.
; - Removes an older "Media Refresh" (2.2.0) install so there's only one copy.

Unicode true
SetCompressor /SOLID lzma

!ifndef VERSION
  !define VERSION "0.0.0"
!endif
!define APPNAME   "cVa Media Refresh"
!define EXENAME   "MediaRefresh.exe"
!define PUBLISHER "cVa"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\cVaMediaRefresh"
!define OLDKEY    "Software\Microsoft\Windows\CurrentVersion\Uninstall\MediaRefresh"
!define CFGDIR    "$APPDATA\MediaRefresh"   ; $APPDATA = C:\ProgramData with SetShellVarContext all
!define CFGFILE   "${CFGDIR}\config.ini"
!define DEF_PLEX  "192.168.1.9:32400"
!define DEF_TAUT  "192.168.1.9:8282"
!define TOKEN_HELP "https://support.plex.tv/articles/204059436-finding-an-authentication-token-x-plex-token/"

Name "${APPNAME}"
OutFile "../dist/cVaMediaRefresh-Setup-${VERSION}.exe"
InstallDir "$PROGRAMFILES64\${APPNAME}"
RequestExecutionLevel admin
BrandingText "${APPNAME} ${VERSION}"

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${APPNAME}"
VIAddVersionKey "FileDescription" "${APPNAME} Setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "CompanyName" "${PUBLISHER}"
VIAddVersionKey "LegalCopyright" "${PUBLISHER}"

!include "MUI2.nsh"
!include "x64.nsh"
!include "FileFunc.nsh"
!include "LogicLib.nsh"
!include "nsDialogs.nsh"

Var PlexUrl
Var PlexToken
Var TautUrl
Var TautKey
Var hPlexUrl
Var hPlexToken
Var hTautUrl
Var hTautKey

!define MUI_ICON "../resources/app.ico"
!define MUI_UNICON "../resources/app.ico"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TEXT "This installs ${APPNAME} ${VERSION}.$\r$\n$\r$\nEach time it runs, it asks Plex to scan all libraries, waits for the scan, then refreshes Tautulli's media info for the libraries you pick. The window closes by itself when it's done.$\r$\n$\r$\nYou'll need your Plex token and Tautulli API key.$\r$\n$\r$\nIf ${APPNAME} is open, setup will close it."
!define MUI_FINISHPAGE_TEXT "${APPNAME} is installed.$\r$\n$\r$\nOpen it from the Start menu. To run it on a schedule, point Task Scheduler at:$\r$\n$INSTDIR\${EXENAME}$\r$\n$\r$\nTo change the Plex or Tautulli details later, run setup again."

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
Page custom ServerPage ServerPageLeave
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Function .onInit
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP "${APPNAME} needs 64-bit Windows."
    Abort
  ${EndIf}
  SetRegView 64
  SetShellVarContext all

  ; Updating: reuse the folder of the current install (64-bit registry view).
  ReadRegStr $0 HKLM "${UNINSTKEY}" "InstallLocation"
  ${If} $0 != ""
    StrCpy $INSTDIR $0
  ${EndIf}

  ; Prefill from an earlier install.
  ReadINIStr $PlexUrl   "${CFGFILE}" "Plex" "URL"
  ReadINIStr $PlexToken "${CFGFILE}" "Plex" "Token"
  ReadINIStr $TautUrl   "${CFGFILE}" "Tautulli" "URL"
  ReadINIStr $TautKey   "${CFGFILE}" "Tautulli" "APIKey"
  ${If} $PlexUrl == ""
    StrCpy $PlexUrl "${DEF_PLEX}"
  ${EndIf}
  ${If} $TautUrl == ""
    StrCpy $TautUrl "${DEF_TAUT}"
  ${EndIf}
FunctionEnd

Function un.onInit
  SetRegView 64
  SetShellVarContext all
FunctionEnd

; ---- Plex & Tautulli page --------------------------------------------------

Function ServerPage
  !insertmacro MUI_HEADER_TEXT "Plex and Tautulli" "Enter the IP address and key for each server."
  nsDialogs::Create 1018
  Pop $0
  ${If} $0 == error
    Abort
  ${EndIf}

  ${NSD_CreateLabel} 0 0u 100% 10u "Plex server IP address  (port 32400 is used if you leave it off)"
  Pop $0
  ${NSD_CreateText} 0 11u 100% 12u "$PlexUrl"
  Pop $hPlexUrl

  ${NSD_CreateLabel} 0 29u 100% 10u "Plex token"
  Pop $0
  ${NSD_CreateText} 0 40u 100% 12u "$PlexToken"
  Pop $hPlexToken
  ${NSD_CreateLink} 0 54u 100% 10u "Where do I find my Plex token?"
  Pop $0
  ${NSD_OnClick} $0 OpenTokenHelp

  ${NSD_CreateLabel} 0 70u 100% 10u "Tautulli IP address  (port 8181 is used if you leave it off)"
  Pop $0
  ${NSD_CreateText} 0 81u 100% 12u "$TautUrl"
  Pop $hTautUrl

  ${NSD_CreateLabel} 0 99u 100% 10u "Tautulli API key (in Tautulli: Settings > Web Interface > API)"
  Pop $0
  ${NSD_CreateText} 0 110u 100% 12u "$TautKey"
  Pop $hTautKey

  ${NSD_SetFocus} $hPlexToken
  nsDialogs::Show
FunctionEnd

Function ServerPageLeave
  ${NSD_GetText} $hPlexUrl $PlexUrl
  ${NSD_GetText} $hPlexToken $PlexToken
  ${NSD_GetText} $hTautUrl $TautUrl
  ${NSD_GetText} $hTautKey $TautKey

  ${If} $PlexUrl == ""
    MessageBox MB_ICONEXCLAMATION "Enter the Plex server IP address, for example ${DEF_PLEX}."
    ${NSD_SetFocus} $hPlexUrl
    Abort
  ${EndIf}
  ${If} $PlexToken == ""
    MessageBox MB_ICONEXCLAMATION "Enter your Plex token. Use the link under the box if you're not sure where to find it."
    ${NSD_SetFocus} $hPlexToken
    Abort
  ${EndIf}
  ${If} $TautUrl == ""
    MessageBox MB_ICONEXCLAMATION "Enter the Tautulli IP address, for example ${DEF_TAUT}."
    ${NSD_SetFocus} $hTautUrl
    Abort
  ${EndIf}
  ${If} $TautKey == ""
    MessageBox MB_ICONEXCLAMATION "Enter your Tautulli API key. In Tautulli it's under Settings > Web Interface > API."
    ${NSD_SetFocus} $hTautKey
    Abort
  ${EndIf}
FunctionEnd

Function OpenTokenHelp
  ExecShell "open" "${TOKEN_HELP}"
FunctionEnd

; ---- Install ---------------------------------------------------------------

; Remove the 2.2.0 "Media Refresh" install (different name and folder).
Function RemoveOldInstall
  ReadRegStr $1 HKLM "${OLDKEY}" "InstallLocation"
  ${If} $1 != ""
    DetailPrint "Removing the older Media Refresh install from $1"
    Delete "$1\${EXENAME}"
    Delete "$1\Uninstall.exe"
    RMDir "$1"
    Delete "$SMPROGRAMS\Media Refresh.lnk"
    Delete "$DESKTOP\Media Refresh.lnk"
    DeleteRegKey HKLM "${OLDKEY}"
  ${EndIf}
FunctionEnd

Section "${APPNAME} (required)" SecCore
  SectionIn RO
  ; Close a running copy so the exe can be replaced.
  nsExec::Exec 'taskkill /F /IM ${EXENAME}'
  Pop $0
  Sleep 500
  Call RemoveOldInstall

  SetOutPath "$INSTDIR"
  File "../dist/${EXENAME}"

  ; Plex & Tautulli details. Keys are only written when entered, so a silent
  ; (/S) reinstall keeps the existing ones.
  CreateDirectory "${CFGDIR}"
  WriteINIStr "${CFGFILE}" "Plex" "URL" "$PlexUrl"
  WriteINIStr "${CFGFILE}" "Tautulli" "URL" "$TautUrl"
  ${If} $PlexToken != ""
    WriteINIStr "${CFGFILE}" "Plex" "Token" "$PlexToken"
  ${EndIf}
  ${If} $TautKey != ""
    WriteINIStr "${CFGFILE}" "Tautulli" "APIKey" "$TautKey"
  ${EndIf}

  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\${APPNAME}.lnk" "$INSTDIR\${EXENAME}"

  WriteRegStr   HKLM "${UNINSTKEY}" "DisplayName"          "${APPNAME}"
  WriteRegStr   HKLM "${UNINSTKEY}" "DisplayVersion"       "${VERSION}"
  WriteRegStr   HKLM "${UNINSTKEY}" "Publisher"            "${PUBLISHER}"
  WriteRegStr   HKLM "${UNINSTKEY}" "DisplayIcon"          "$INSTDIR\${EXENAME},0"
  WriteRegStr   HKLM "${UNINSTKEY}" "InstallLocation"      "$INSTDIR"
  WriteRegStr   HKLM "${UNINSTKEY}" "UninstallString"      '"$INSTDIR\Uninstall.exe"'
  WriteRegStr   HKLM "${UNINSTKEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKLM "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKLM "${UNINSTKEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKLM "${UNINSTKEY}" "EstimatedSize" "$0"
SectionEnd

Section "Desktop shortcut" SecDesktop
  CreateShortcut "$DESKTOP\${APPNAME}.lnk" "$INSTDIR\${EXENAME}"
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecCore} "The app and a Start menu shortcut."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} "Adds a ${APPNAME} shortcut to the desktop."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

; ---- Uninstall -------------------------------------------------------------

Section "Uninstall"
  nsExec::Exec 'taskkill /F /IM ${EXENAME}'
  Pop $0
  Sleep 500
  Delete "$INSTDIR\${EXENAME}"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\${APPNAME}.lnk"
  Delete "$DESKTOP\${APPNAME}.lnk"
  DeleteRegKey HKLM "${UNINSTKEY}"
  ; The Plex token and Tautulli key go with the app.
  Delete "${CFGFILE}"
  RMDir "${CFGDIR}"
  ; Library choices in each user's %APPDATA%\MediaRefresh are kept.
SectionEnd
