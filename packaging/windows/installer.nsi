; Downright NSIS Windows Installer (compiles cleanly on Linux and Windows)
Unicode True
!ifndef VERSION
  !define VERSION "0.1.0"
!endif
!ifndef BIN_PATH
  !define BIN_PATH "downright.exe"
!endif
!ifndef OUT_FILE
  !define OUT_FILE "downright-windows-amd64-setup.exe"
!endif
!ifndef ICON_PATH
  !define ICON_PATH "assets/brand/icon.ico"
!endif

Name "Downright ${VERSION}"
OutFile "${OUT_FILE}"
Icon "${ICON_PATH}"
UninstallIcon "${ICON_PATH}"
InstallDir "$LOCALAPPDATA\Programs\Downright"
InstallDirRegKey HKCU "Software\Downright" "InstallDir"
RequestExecutionLevel user
SetCompressor /SOLID lzma

Page components
Page directory
Page instfiles
UninstPage uninstConfirm
UninstPage instfiles

Section "Downright (Required)" SecCore
  SectionIn RO
  SetOutPath "$INSTDIR"
  File "/oname=downright.exe" "${BIN_PATH}"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  ; Application registration & capabilities
  WriteRegStr HKCU "Software\Downright" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "Software\Downright\Capabilities" "ApplicationName" "Downright"
  WriteRegStr HKCU "Software\Downright\Capabilities" "ApplicationDescription" "Snappy offline Markdown viewer and editor"
  WriteRegStr HKCU "Software\Downright\Capabilities\FileAssociations" ".md" "Downright.Markdown"
  WriteRegStr HKCU "Software\Downright\Capabilities\FileAssociations" ".markdown" "Downright.Markdown"
  WriteRegStr HKCU "Software\Downright\Capabilities\FileAssociations" ".mdown" "Downright.Markdown"
  WriteRegStr HKCU "Software\Downright\Capabilities\FileAssociations" ".mkd" "Downright.Markdown"
  WriteRegStr HKCU "Software\RegisteredApplications" "Downright" "Software\Downright\Capabilities"

  WriteRegStr HKCU "Software\Classes\Downright.Markdown" "" "Markdown Document"
  WriteRegStr HKCU "Software\Classes\Downright.Markdown\DefaultIcon" "" "$INSTDIR\downright.exe,0"
  WriteRegStr HKCU "Software\Classes\Downright.Markdown\shell\open\command" "" '"$INSTDIR\downright.exe" "%1"'

  ; Add/Remove Programs entry
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Downright" "DisplayName" "Downright"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Downright" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Downright" "Publisher" "Christopher Rueber"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Downright" "DisplayIcon" "$INSTDIR\downright.exe,0"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Downright" "UninstallString" '"$INSTDIR\Uninstall.exe"'

  ; Start Menu shortcut
  CreateDirectory "$SMPROGRAMS\Downright"
  CreateShortcut "$SMPROGRAMS\Downright\Downright.lnk" "$INSTDIR\downright.exe"
  CreateShortcut "$SMPROGRAMS\Downright\Uninstall.lnk" "$INSTDIR\Uninstall.exe"
SectionEnd

Section "Associate .md and .markdown files" SecAssoc
  WriteRegStr HKCU "Software\Classes\.md" "" "Downright.Markdown"
  WriteRegStr HKCU "Software\Classes\.markdown" "" "Downright.Markdown"
  WriteRegStr HKCU "Software\Classes\.mdown" "" "Downright.Markdown"
  WriteRegStr HKCU "Software\Classes\.mkd" "" "Downright.Markdown"
  WriteRegStr HKCU "Software\Classes\.md\OpenWithProgids" "Downright.Markdown" ""
  WriteRegStr HKCU "Software\Classes\.markdown\OpenWithProgids" "Downright.Markdown" ""
SectionEnd

Section "Uninstall"
  Delete "$SMPROGRAMS\Downright\Downright.lnk"
  Delete "$SMPROGRAMS\Downright\Uninstall.lnk"
  RMDir "$SMPROGRAMS\Downright"

  Delete "$INSTDIR\downright.exe"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"

  DeleteRegKey HKCU "Software\Classes\Downright.Markdown"
  DeleteRegValue HKCU "Software\RegisteredApplications" "Downright"
  DeleteRegKey HKCU "Software\Downright"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Downright"
SectionEnd
