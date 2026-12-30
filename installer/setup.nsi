; Needs an administrator password, so a child's standard account can neither install nor remove it.
Unicode true
SetCompressor lzma
!include LogicLib.nsh
!include x64.nsh
!include nsDialogs.nsh
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\HouseRules"
!define EXE "$INSTDIR\HouseRules.exe"
Name "House Rules"
OutFile "..\dist\House-Rules-Setup.exe"
RequestExecutionLevel admin
InstallDir "$PROGRAMFILES64\House Rules"
Icon "icon.ico"
UninstallIcon "icon.ico"
BrandingText " "
ShowInstDetails nevershow
ShowUninstDetails nevershow
VIProductVersion "1.0.0.0"
VIAddVersionKey "ProductName" "House Rules"
VIAddVersionKey "FileDescription" "House Rules Setup"
VIAddVersionKey "FileVersion" "1.0.0"
VIAddVersionKey "LegalCopyright" " "
Var Box
Var Code
Page custom CodePage CodeLeave
Page instfiles
UninstPage uninstConfirm
UninstPage instfiles

Function .onInit
  ${IfNot} ${RunningX64}
    MessageBox MB_OK "House Rules needs 64-bit Windows 10 or 11."
    Abort
  ${EndIf}
  SetRegView 64
FunctionEnd
Function un.onInit
  SetRegView 64
FunctionEnd

Function CodePage
  nsDialogs::Create 1018
  Pop $0
  ${NSD_CreateLabel} 0 0 100% 36u "Open House Rules on your phone, tap Get a pairing code, and type the code here. If this laptop is already connected, leave it empty to update."
  Pop $0
  ${NSD_CreateText} 0 44u 60% 14u ""
  Pop $Box
  ${NSD_SetFocus} $Box
  nsDialogs::Show
FunctionEnd
Function CodeLeave
  ${NSD_GetText} $Box $Code
  ReadEnvStr $1 ProgramData
  ${If} $Code == ""
  ${AndIfNot} ${FileExists} "$1\House Rules\state.json"
    MessageBox MB_OK "Type the pairing code to continue."
    Abort
  ${EndIf}
  ; try the code before changing anything, so a typo can be fixed here
  InitPluginsDir
  File "/oname=$PLUGINSDIR\hr.exe" "..\dist\HouseRules.exe"
  ${If} $Code != ""
    nsExec::Exec 'net stop HouseRules'
    Pop $0
    nsExec::ExecToStack '"$PLUGINSDIR\hr.exe" pair "$Code"'
    Pop $0
    Pop $1
    ${If} $0 != 0
      nsExec::Exec 'net start HouseRules'
      Pop $0
      MessageBox MB_OK "$1"
      Abort
    ${EndIf}
  ${EndIf}
FunctionEnd

Section
  SetShellVarContext all
  nsExec::Exec 'net stop HouseRules'
  Pop $0
  SetOutPath "$INSTDIR"
  File "..\dist\HouseRules.exe"
  File "icon.ico"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  WriteINIStr "$INSTDIR\My Time.url" "InternetShortcut" "URL" "http://127.0.0.1:47613/"
  CreateShortCut "$DESKTOP\My Time.lnk" "$INSTDIR\My Time.url" "" "$INSTDIR\icon.ico"
  CreateShortCut "$SMPROGRAMS\My Time.lnk" "$INSTDIR\My Time.url" "" "$INSTDIR\icon.ico"
  WriteRegStr HKLM "${KEY}" "DisplayName" "House Rules"
  WriteRegStr HKLM "${KEY}" "DisplayVersion" "1.0.0"
  WriteRegStr HKLM "${KEY}" "DisplayIcon" "$INSTDIR\icon.ico"
  WriteRegStr HKLM "${KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegDWORD HKLM "${KEY}" "NoModify" 1
  WriteRegDWORD HKLM "${KEY}" "NoRepair" 1
  nsExec::ExecToStack '"${EXE}" install'
  Pop $0
  Pop $1
  ${If} $0 != 0
    MessageBox MB_OK "House Rules could not start: $1"
  ${Else}
    MessageBox MB_OK "House Rules is running. Finish on your phone: choose which Windows account is hers."
  ${EndIf}
SectionEnd

Section "Uninstall"
  SetShellVarContext all
  nsExec::Exec '"${EXE}" uninstall'
  Pop $0
  Delete "$DESKTOP\My Time.lnk"
  Delete "$SMPROGRAMS\My Time.lnk"
  Delete "${EXE}"
  Delete "$INSTDIR\icon.ico"
  Delete "$INSTDIR\My Time.url"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  ReadEnvStr $1 ProgramData
  Delete "$1\House Rules\state.json"
  RMDir "$1\House Rules"
  DeleteRegKey HKLM "${KEY}"
SectionEnd
