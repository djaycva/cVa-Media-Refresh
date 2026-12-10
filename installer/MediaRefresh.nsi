; cVa Media Refresh installer (NSIS 3)
; Built by build.sh / build.ps1:  makensis -DVERSION=x.y.z installer/MediaRefresh.nsi
;
; - First install: asks for the Plex and Tautulli IP addresses, Plex token and
;   Tautulli API key, and saves them to C:\ProgramData\MediaRefresh\config.ini.
; - Update: shows the saved details and asks whether to keep them or enter new ones.
; - Offers a scheduled task that runs the refresh in the background (no
;   window, as SYSTEM) once a day or every few hours.
; - Lets every account change C:\ProgramData\MediaRefresh, so the app's
;   Settings panel can save there and the background task shares it.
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
!define TASKNAME  "cVa Media Refresh"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\cVaMediaRefresh"
!define OLDKEY    "Software\Microsoft\Windows\CurrentVersion\Uninstall\MediaRefresh"
!define CFGDIR    "$APPDATA\MediaRefresh"   ; $APPDATA = C:\ProgramData with SetShellVarContext all
!define CFGFILE   "${CFGDIR}\config.ini"
!define DEF_PLEX  "192.168.1.9:32400"
!define DEF_TAUT  "192.168.1.9:8282"
!define DEF_TIME  "03:00"
!define DEF_EVERY "Once a day"
!define USERS_SID "*S-1-5-32-545"           ; BUILTIN\Users, whatever the Windows language
!define TOKEN_HELP "https://support.plex.tv/articles/204059436-finding-an-authentication-token-x-plex-token/"

Name "${APPNAME}"
OutFile "..\dist\cVaMediaRefresh-Setup-${VERSION}.exe"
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

; Server details
Var PlexUrl
Var PlexToken
Var TautUrl
Var TautKey
Var OldPlexToken
Var OldTautKey
Var HasExisting      ; 1 = config.ini already has details
Var KeepExisting     ; 1 = keep them (update page)
; Background schedule
Var SchedOn          ; 1 = create the scheduled task
Var SchedEvery       ; one of the DropList labels
Var SchedTime        ; HH:MM
; Controls
Var hPlexUrl
Var hPlexToken
Var hTautUrl
Var hTautKey
Var hKeep
Var hNew
Var hSchedOn
Var hSchedEvery
Var hSchedTime
Var hSchedEveryLbl
Var hSchedTimeLbl

!define MUI_ICON "..\resources\app.ico"
!define MUI_UNICON "..\resources\app.ico"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TEXT "This installs ${APPNAME} ${VERSION}.$\r$\n$\r$\nEach time it runs, it asks Plex to scan all libraries, waits until the scan has finished, then refreshes Tautulli's media info for the libraries you pick.$\r$\n$\r$\nYou'll need your Plex token and Tautulli API key (unless you're updating and keep the saved ones).$\r$\n$\r$\nIf ${APPNAME} is open, setup will close it."
!define MUI_FINISHPAGE_TEXT "${APPNAME} is installed.$\r$\n$\r$\nOpen it from the Start menu. Use Settings in the app to change the Plex or Tautulli details.$\r$\n$\r$\nRun setup again to change the background schedule. Logs are kept for 30 days in ${CFGDIR}\logs."

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
Page custom ExistingPage ExistingPageLeave
Page custom ServerPage ServerPageLeave
Page custom SchedulePage SchedulePageLeave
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

  ; Details from an earlier install (or saved by the app's Settings panel).
  ReadINIStr $PlexUrl   "${CFGFILE}" "Plex" "URL"
  ReadINIStr $PlexToken "${CFGFILE}" "Plex" "Token"
  ReadINIStr $TautUrl   "${CFGFILE}" "Tautulli" "URL"
  ReadINIStr $TautKey   "${CFGFILE}" "Tautulli" "APIKey"
  StrCpy $OldPlexToken $PlexToken
  StrCpy $OldTautKey $TautKey
  StrCpy $HasExisting 0
  StrCpy $KeepExisting 0
  ${If} $PlexToken != ""
  ${OrIf} $TautKey != ""
    StrCpy $HasExisting 1
    StrCpy $KeepExisting 1   ; also what a silent (/S) update does
  ${EndIf}
  ${If} $PlexUrl == ""
    StrCpy $PlexUrl "${DEF_PLEX}"
  ${EndIf}
  ${If} $TautUrl == ""
    StrCpy $TautUrl "${DEF_TAUT}"
  ${EndIf}

  ; Background schedule from the last install. First install: offered (on),
  ; except in a silent install, which never adds a task by itself.
  ReadRegStr $SchedOn    HKLM "${UNINSTKEY}" "ScheduleOn"
  ReadRegStr $SchedEvery HKLM "${UNINSTKEY}" "ScheduleEvery"
  ReadRegStr $SchedTime  HKLM "${UNINSTKEY}" "ScheduleTime"
  ${If} $SchedOn == ""
    ${If} ${Silent}
      StrCpy $SchedOn 0
    ${Else}
      StrCpy $SchedOn 1
    ${EndIf}
  ${EndIf}
  ${If} $SchedEvery == ""
    StrCpy $SchedEvery "${DEF_EVERY}"
  ${EndIf}
  ${If} $SchedTime == ""
    StrCpy $SchedTime "${DEF_TIME}"
  ${EndIf}
FunctionEnd

Function un.onInit
  SetRegView 64
  SetShellVarContext all
FunctionEnd

; ---- Update: keep the saved details or enter new ones ----------------------

Function ExistingPage
  ${If} $HasExisting != 1
    Abort   ; first install: go straight to the details page
  ${EndIf}
  !insertmacro MUI_HEADER_TEXT "Plex and Tautulli" "Setup found the details saved by your current install."
  nsDialogs::Create 1018
  Pop $0
  ${If} $0 == error
    Abort
  ${EndIf}

  StrCpy $1 "not saved"
  ${If} $OldPlexToken != ""
    StrCpy $1 "saved"
  ${EndIf}
  StrCpy $2 "not saved"
  ${If} $OldTautKey != ""
    StrCpy $2 "saved"
  ${EndIf}
  ${NSD_CreateLabel} 0 0u 100% 10u "Plex:  $PlexUrl   (token $1)"
  Pop $0
  ${NSD_CreateLabel} 0 12u 100% 10u "Tautulli:  $TautUrl   (API key $2)"
  Pop $0

  ${NSD_CreateRadioButton} 0 34u 100% 12u "&Keep the current IP addresses, Plex token and Tautulli API key"
  Pop $hKeep
  ${NSD_CreateRadioButton} 0 50u 100% 12u "&Enter new ones"
  Pop $hNew
  ${If} $KeepExisting == 1
    ${NSD_Check} $hKeep
  ${Else}
    ${NSD_Check} $hNew
  ${EndIf}
  ${NSD_CreateLabel} 0 70u 100% 20u "You can also change these later with Settings in the app."
  Pop $0
  nsDialogs::Show
FunctionEnd

Function ExistingPageLeave
  ${NSD_GetState} $hKeep $0
  ${If} $0 == ${BST_CHECKED}
    StrCpy $KeepExisting 1
  ${Else}
    StrCpy $KeepExisting 0
  ${EndIf}
FunctionEnd

; ---- Plex & Tautulli details -----------------------------------------------

Function ServerPage
  ${If} $KeepExisting == 1
    Abort   ; keeping the saved details
  ${EndIf}
  !insertmacro MUI_HEADER_TEXT "Plex and Tautulli" "Enter the IP address and key for each server."
  nsDialogs::Create 1018
  Pop $0
  ${If} $0 == error
    Abort
  ${EndIf}

  ; On an update the boxes for the token and key start empty: type a new
  ; one, or leave it blank to keep the saved one.
  StrCpy $1 ""
  StrCpy $2 ""
  ${If} $HasExisting == 1
    StrCpy $PlexToken ""
    StrCpy $TautKey ""
    ${If} $OldPlexToken != ""
      StrCpy $1 "  (leave blank to keep the saved one)"
    ${EndIf}
    ${If} $OldTautKey != ""
      StrCpy $2 "  (leave blank to keep the saved one)"
    ${EndIf}
  ${EndIf}

  ${NSD_CreateLabel} 0 0u 100% 10u "Plex server IP address  (port 32400 is used if you leave it off)"
  Pop $0
  ${NSD_CreateText} 0 11u 100% 12u "$PlexUrl"
  Pop $hPlexUrl

  ${NSD_CreateLabel} 0 29u 100% 10u "Plex token$1"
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

  ${NSD_CreateLabel} 0 99u 100% 10u "Tautulli API key (in Tautulli: Settings > Web Interface > API)$2"
  Pop $0
  ${NSD_CreateText} 0 110u 100% 12u "$TautKey"
  Pop $hTautKey

  ${If} $HasExisting == 1
    ${NSD_SetFocus} $hPlexUrl
  ${Else}
    ${NSD_SetFocus} $hPlexToken
  ${EndIf}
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
  ${AndIf} $OldPlexToken == ""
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
  ${AndIf} $OldTautKey == ""
    MessageBox MB_ICONEXCLAMATION "Enter your Tautulli API key. In Tautulli it's under Settings > Web Interface > API."
    ${NSD_SetFocus} $hTautKey
    Abort
  ${EndIf}
FunctionEnd

Function OpenTokenHelp
  ExecShell "open" "${TOKEN_HELP}"
FunctionEnd

; ---- Background schedule ---------------------------------------------------

Function SchedulePage
  !insertmacro MUI_HEADER_TEXT "Run in the background" "Refresh Plex and Tautulli on a schedule, without opening a window."
  nsDialogs::Create 1018
  Pop $0
  ${If} $0 == error
    Abort
  ${EndIf}

  ${NSD_CreateCheckbox} 0 0u 100% 12u "&Run ${APPNAME} in the background on a schedule"
  Pop $hSchedOn
  ${NSD_OnClick} $hSchedOn SchedToggle

  ${NSD_CreateLabel} 12u 22u 70u 10u "How often:"
  Pop $hSchedEveryLbl
  ${NSD_CreateDropList} 85u 20u 110u 80u ""
  Pop $hSchedEvery
  ${NSD_CB_AddString} $hSchedEvery "Once a day"
  ${NSD_CB_AddString} $hSchedEvery "Every 12 hours"
  ${NSD_CB_AddString} $hSchedEvery "Every 6 hours"
  ${NSD_CB_AddString} $hSchedEvery "Every 3 hours"
  ${NSD_CB_AddString} $hSchedEvery "Every hour"
  ${NSD_CB_SelectString} $hSchedEvery "$SchedEvery"

  ${NSD_CreateLabel} 12u 40u 70u 10u "Starting at:"
  Pop $hSchedTimeLbl
  ${NSD_CreateText} 85u 38u 40u 12u "$SchedTime"
  Pop $hSchedTime
  ${NSD_CreateLabel} 130u 40u 100u 10u "(24-hour, HH:MM)"
  Pop $0

  ${NSD_CreateLabel} 0 62u 100% 50u "It runs as the SYSTEM account, so it works even when nobody is signed in, and it uses the libraries you picked in the app. Each run is logged to ${CFGDIR}\logs (kept for 30 days).$\r$\n$\r$\nYou can still open the app from the Start menu at any time."
  Pop $0

  ${If} $SchedOn == 1
    ${NSD_Check} $hSchedOn
  ${EndIf}
  Call SchedToggle
  nsDialogs::Show
FunctionEnd

Function SchedToggle
  ${NSD_GetState} $hSchedOn $0
  ${If} $0 == ${BST_CHECKED}
    StrCpy $0 1
  ${Else}
    StrCpy $0 0
  ${EndIf}
  EnableWindow $hSchedEvery $0
  EnableWindow $hSchedTime $0
  EnableWindow $hSchedEveryLbl $0
  EnableWindow $hSchedTimeLbl $0
FunctionEnd

Function SchedulePageLeave
  ${NSD_GetState} $hSchedOn $0
  ${If} $0 == ${BST_CHECKED}
    StrCpy $SchedOn 1
  ${Else}
    StrCpy $SchedOn 0
  ${EndIf}
  ${NSD_GetText} $hSchedEvery $SchedEvery
  ${NSD_GetText} $hSchedTime $SchedTime
  ${If} $SchedOn == 1
    Push $SchedTime
    Call CheckTime
    Pop $0
    ${If} $0 == ""
      MessageBox MB_ICONEXCLAMATION "Enter the start time as HH:MM in 24-hour time, for example 03:00 or 18:30."
      ${NSD_SetFocus} $hSchedTime
      Abort
    ${EndIf}
    StrCpy $SchedTime $0
  ${EndIf}
FunctionEnd

; CheckTime: "3:00" / "03:00" -> "03:00"; anything invalid -> "".
Function CheckTime
  Exch $0
  Push $1
  Push $2
  Push $3
  StrLen $1 $0
  ${If} $1 == 4
    StrCpy $0 "0$0"
  ${EndIf}
  StrLen $1 $0
  StrCpy $3 $0 1 2
  ${If} $1 != 5
  ${OrIf} $3 != ":"
    StrCpy $0 ""
    Goto done
  ${EndIf}
  StrCpy $1 $0 2      ; hours
  StrCpy $2 $0 2 3    ; minutes
  ; Each must be two digits: adding 0 to a number gives the same text back.
  IntOp $3 $1 + 0
  IntFmt $3 "%02d" $3
  ${If} $3 != $1
    StrCpy $0 ""
    Goto done
  ${EndIf}
  IntOp $3 $2 + 0
  IntFmt $3 "%02d" $3
  ${If} $3 != $2
  ${OrIf} $1 > 23
  ${OrIf} $2 > 59
    StrCpy $0 ""
  ${EndIf}
done:
  Pop $3
  Pop $2
  Pop $1
  Exch $0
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

; Create, replace or remove the background task.
Function SetUpSchedule
  nsExec::Exec '"$SYSDIR\schtasks.exe" /Delete /TN "${TASKNAME}" /F'
  Pop $0
  ${If} $SchedOn != 1
    DetailPrint "No background schedule"
    Return
  ${EndIf}
  ${Select} $SchedEvery
    ${Case} "Every 12 hours"
      StrCpy $1 "/SC HOURLY /MO 12"
    ${Case} "Every 6 hours"
      StrCpy $1 "/SC HOURLY /MO 6"
    ${Case} "Every 3 hours"
      StrCpy $1 "/SC HOURLY /MO 3"
    ${Case} "Every hour"
      StrCpy $1 "/SC HOURLY /MO 1"
    ${CaseElse}
      StrCpy $SchedEvery "${DEF_EVERY}"
      StrCpy $1 "/SC DAILY"
  ${EndSelect}
  DetailPrint "Scheduling a background refresh: $SchedEvery from $SchedTime"
  nsExec::ExecToLog '"$SYSDIR\schtasks.exe" /Create /F /TN "${TASKNAME}" /TR "\"$INSTDIR\${EXENAME}\" -background" $1 /ST $SchedTime /RU SYSTEM /RL HIGHEST'
  Pop $0
  ${If} $0 == 0
    ; A task that runs as SYSTEM can't be read by normal users, so the app's
    ; Settings panel couldn't show its next run. Let BUILTIN\Users read it.
    nsExec::ExecToLog `"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "$$s = New-Object -ComObject Schedule.Service; $$s.Connect(); $$t = $$s.GetFolder('\').GetTask('${TASKNAME}'); $$t.SetSecurityDescriptor($$t.GetSecurityDescriptor(4) + '(A;;FR;;;BU)', 0)"`
    Pop $1
  ${EndIf}
  ${If} $0 != 0
    MessageBox MB_ICONEXCLAMATION|MB_OK "The background schedule couldn't be created (schtasks returned $0). ${APPNAME} is still installed; run setup again to retry." /SD IDOK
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
  File "..\dist\${EXENAME}"

  ; Shared folder for settings, library choices and logs. Every account may
  ; change it, so the app's Settings panel can save and the background task
  ; (SYSTEM) and the window share one copy.
  CreateDirectory "${CFGDIR}"
  nsExec::Exec '"$SYSDIR\icacls.exe" "${CFGDIR}" /grant ${USERS_SID}:(OI)(CI)M /T /C /Q'
  Pop $0

  ; Plex & Tautulli details. Kept as they are when updating with "Keep"
  ; (and in a silent update). A blank token or key keeps the saved one.
  ${If} $KeepExisting != 1
    WriteINIStr "${CFGFILE}" "Plex" "URL" "$PlexUrl"
    WriteINIStr "${CFGFILE}" "Tautulli" "URL" "$TautUrl"
    ${If} $PlexToken != ""
      WriteINIStr "${CFGFILE}" "Plex" "Token" "$PlexToken"
    ${EndIf}
    ${If} $TautKey != ""
      WriteINIStr "${CFGFILE}" "Tautulli" "APIKey" "$TautKey"
    ${EndIf}
  ${EndIf}

  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\${APPNAME}.lnk" "$INSTDIR\${EXENAME}"

  Call SetUpSchedule

  WriteRegStr   HKLM "${UNINSTKEY}" "DisplayName"          "${APPNAME}"
  WriteRegStr   HKLM "${UNINSTKEY}" "DisplayVersion"       "${VERSION}"
  WriteRegStr   HKLM "${UNINSTKEY}" "Publisher"            "${PUBLISHER}"
  WriteRegStr   HKLM "${UNINSTKEY}" "DisplayIcon"          "$INSTDIR\${EXENAME},0"
  WriteRegStr   HKLM "${UNINSTKEY}" "InstallLocation"      "$INSTDIR"
  WriteRegStr   HKLM "${UNINSTKEY}" "UninstallString"      '"$INSTDIR\Uninstall.exe"'
  WriteRegStr   HKLM "${UNINSTKEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegStr   HKLM "${UNINSTKEY}" "ScheduleOn"           "$SchedOn"
  WriteRegStr   HKLM "${UNINSTKEY}" "ScheduleEvery"        "$SchedEvery"
  WriteRegStr   HKLM "${UNINSTKEY}" "ScheduleTime"         "$SchedTime"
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
  nsExec::Exec '"$SYSDIR\schtasks.exe" /Delete /TN "${TASKNAME}" /F'
  Pop $0
  nsExec::Exec 'taskkill /F /IM ${EXENAME}'
  Pop $0
  Sleep 500
  Delete "$INSTDIR\${EXENAME}"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\${APPNAME}.lnk"
  Delete "$DESKTOP\${APPNAME}.lnk"
  DeleteRegKey HKLM "${UNINSTKEY}"
  ; The Plex token and Tautulli key go with the app, and so do the logs.
  Delete "${CFGFILE}"
  RMDir /r "${CFGDIR}\logs"
  ; Library choices (settings.json) are kept for a later reinstall.
  RMDir "${CFGDIR}"
SectionEnd
