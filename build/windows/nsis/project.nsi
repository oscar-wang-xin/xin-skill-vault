Unicode true

####
## Please note: Template replacements don't work in this file. They are provided with default defines like
## mentioned underneath.
## If the keyword is not defined, "wails_tools.nsh" will populate them.
## If they are defined here, "wails_tools.nsh" will not touch them. This allows you to use this project.nsi manually
## from outside of Wails for debugging and development of the installer.
## 
## For development first make a wails nsis build to populate the "wails_tools.nsh":
## > wails build --target windows/amd64 --nsis
## Then you can call makensis on this file with specifying the path to your binary:
## For a AMD64 only installer:
## > makensis -DARG_WAILS_AMD64_BINARY=..\..\bin\app.exe
## For a ARM64 only installer:
## > makensis -DARG_WAILS_ARM64_BINARY=..\..\bin\app.exe
## For a installer with both architectures:
## > makensis -DARG_WAILS_AMD64_BINARY=..\..\bin\app-amd64.exe -DARG_WAILS_ARM64_BINARY=..\..\bin\app-arm64.exe
####
## The following information is taken from the wails_tools.nsh file, but they can be overwritten here.
####
## !define INFO_PROJECTNAME    "my-project" # Default "xinskillvault"
## !define INFO_COMPANYNAME    "My Company" # Default "Oscar"
## !define INFO_PRODUCTNAME    "My Product Name" # Default "Xin Skill Vault"
## !define INFO_PRODUCTVERSION "1.0.0"     # Default "0.1.0"
## !define INFO_COPYRIGHT      "(c) Now, My Company" # Default "© 2026, My Company"
###
## !define PRODUCT_EXECUTABLE  "Application.exe"      # Default "${INFO_PROJECTNAME}.exe"
## !define UNINST_KEY_NAME     "UninstKeyInRegistry"  # Default "${INFO_COMPANYNAME}${INFO_PRODUCTNAME}"
####
## !define REQUEST_EXECUTION_LEVEL "admin"            # Default "admin"  see also https://nsis.sourceforge.io/Docs/Chapter4.html
## !define WAILS_INSTALL_SCOPE     "user"             # Default "machine" - set to "user" for per-user install ($LOCALAPPDATA) without UAC prompt
####
## Include the wails tools
####
!include "wails_tools.nsh"
!include "LogicLib.nsh"

## This project ships the per-user installer only: it installs under
## $LOCALAPPDATA\Programs and never asks for UAC.
## The packaging entry point is dev/tools/package-official.sh, which always
## passes INSTALL_SCOPE=user.
!if "${WAILS_INSTALL_SCOPE}" != "user"
    !ifndef ALLOW_MACHINE_INSTALLER
        !error "This project ships the per-user installer only. Build with INSTALL_SCOPE=user (see dev/tools/package-official.sh)."
    !endif
!endif

# The version information for this two must consist of 4 parts
VIProductVersion "${INFO_PRODUCTVERSION}.0"
VIFileVersion    "${INFO_PRODUCTVERSION}.0"

VIAddVersionKey "CompanyName"     "${INFO_COMPANYNAME}"
VIAddVersionKey "FileDescription" "${INFO_PRODUCTNAME} Installer"
VIAddVersionKey "ProductVersion"  "${INFO_PRODUCTVERSION}"
VIAddVersionKey "FileVersion"     "${INFO_PRODUCTVERSION}"
VIAddVersionKey "LegalCopyright"  "${INFO_COPYRIGHT}"
VIAddVersionKey "ProductName"     "${INFO_PRODUCTNAME}"

# Enable HiDPI support. https://nsis.sourceforge.io/Reference/ManifestDPIAware
ManifestDPIAware true

!include "MUI.nsh"

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
# !define MUI_WELCOMEFINISHPAGE_BITMAP "resources\leftimage.bmp" #Include this to add a bitmap on the left side of the Welcome Page. Must be a size of 164x314
!define MUI_FINISHPAGE_NOAUTOCLOSE # Wait on the INSTFILES page so the user can take a look into the details of the installation steps
!define MUI_ABORTWARNING # This will warn the user if they exit from the installer.


!insertmacro MUI_PAGE_WELCOME # Welcome to the installer page.
# !insertmacro MUI_PAGE_LICENSE "resources\eula.txt" # Adds a EULA page to the installer
## A per-user install never elevates, so a folder that needs administrator
## rights fails at write time. Probe once when leaving the directory page and
## keep the user on that page when the probe cannot be created.
!define MUI_DIRECTORYPAGE_VERIFYONLEAVE
!insertmacro MUI_PAGE_DIRECTORY # In which folder install page.
!insertmacro MUI_PAGE_INSTFILES # Installing page.
!insertmacro MUI_PAGE_FINISH # Finished installation page.

!insertmacro MUI_UNPAGE_INSTFILES # Uninstalling page

## Chinese Windows gets SimpChinese, everything else falls back to English.
## NSIS picks the language from the system locale, so no dialog is shown.
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "SimpChinese"


## The following two statements can be used to sign the installer and the uninstaller. The path to the binaries are provided in %1
#!uninstfinalize 'signtool --file "%1"'
#!finalize 'signtool --file "%1"'

Name "${INFO_PRODUCTNAME}"
OutFile "..\..\..\bin\${INFO_PROJECTNAME}-${ARCH}-installer.exe" # Name of the installer's file.
!if "${WAILS_INSTALL_SCOPE}" == "user"
    InstallDir "$LOCALAPPDATA\Programs\${INFO_PRODUCTNAME}"
!else
    InstallDir "$PROGRAMFILES64\${INFO_COMPANYNAME}\${INFO_PRODUCTNAME}"
!endif
ShowInstDetails show # This will always show the installation details.

Function .onInit
   !insertmacro wails.checkArchitecture

   ## Older releases shipped a machine-wide installer as well. This build is
   ## per-user only, so upgrading without uninstalling would leave two copies.
   ## Warn once and let the user continue: a stale key can survive an uninstall.
   SetRegView 64
   ReadRegStr $R3 HKLM "${UNINST_KEY}" "DisplayIcon"
   StrCmp $R3 "" xsv_no_old_scope
   ${If} $LANGUAGE == ${LANG_SIMPCHINESE}
      MessageBox MB_YESNO|MB_ICONEXCLAMATION "检测到已有的系统级安装：$\r$\n$R3$\r$\n$\r$\n这一版只提供用户级安装，会装到当前用户目录。继续安装会在机器上留下两份，建议先在「设置 → 应用」里卸载旧版。$\r$\n$\r$\n仍然继续吗？" IDYES xsv_no_old_scope
   ${Else}
      MessageBox MB_YESNO|MB_ICONEXCLAMATION "An existing system-wide install was found:$\r$\n$R3$\r$\n$\r$\nThis release installs per user only, so continuing leaves both copies on the machine. Uninstall the old one first (Settings > Apps).$\r$\n$\r$\nContinue anyway?" IDYES xsv_no_old_scope
   ${EndIf}
   Abort
   xsv_no_old_scope:
FunctionEnd

## Directory-page probe: walk up from $INSTDIR to the first folder that can hold
## a file. Release the page when one is found; otherwise keep the user on it.
Function .onVerifyInstDir
    StrCpy $R0 "$INSTDIR"
    ${Do}
        ClearErrors
        FileOpen $R1 "$R0\.xsv-install-probe" w
        ${IfNot} ${Errors}
            FileClose $R1
            Delete "$R0\.xsv-install-probe"
            Return
        ${EndIf}
        ${GetParent} "$R0" $R2
        ${If} "$R2" == ""
        ${OrIf} "$R2" == "$R0"
            ${If} $LANGUAGE == ${LANG_SIMPCHINESE}
                MessageBox MB_ICONSTOP|MB_OK "这个目录无法写入：$\r$\n$INSTDIR$\r$\n$\r$\n用户级安装只需要你有写权限的位置，请使用默认位置，或下载便携版。"
            ${Else}
                MessageBox MB_ICONSTOP|MB_OK "This folder cannot be written to:$\r$\n$INSTDIR$\r$\n$\r$\nThe per-user installer only needs a folder you own. Use the default location, or download the portable build."
            ${EndIf}
            Abort
        ${EndIf}
        StrCpy $R0 "$R2"
    ${Loop}
FunctionEnd

Section
    !insertmacro wails.setShellContext

    !insertmacro wails.webview2runtime

    SetOutPath $INSTDIR
    
    !insertmacro wails.files

    ; 提示词浮窗（xin-helper）：独立 exe，和主程序装在同一目录（卸载时 $INSTDIR 整个删掉）
    !if /FileExists "..\..\..\bin\xin-helper.exe"
        File "/oname=xin-helper.exe" "..\..\..\bin\xin-helper.exe"
    !endif

    ; 本地只读 MCP server：独立 console exe，编辑器/CLI 以 stdio 子进程方式拉起
    !if /FileExists "..\..\..\bin\xinskillvault-mcp.exe"
        File "/oname=xinskillvault-mcp.exe" "..\..\..\bin\xinskillvault-mcp.exe"
    !endif

    CreateShortcut "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    CreateShortCut "$DESKTOP\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"

    !insertmacro wails.associateFiles
    !insertmacro wails.associateCustomProtocols
    
    !insertmacro wails.writeUninstaller
SectionEnd

Section "uninstall" 
    !insertmacro wails.setShellContext

    RMDir /r "$AppData\${PRODUCT_EXECUTABLE}" # Remove the WebView2 DataPath

    RMDir /r $INSTDIR

    Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
    Delete "$DESKTOP\${INFO_PRODUCTNAME}.lnk"

    !insertmacro wails.unassociateFiles
    !insertmacro wails.unassociateCustomProtocols

    !insertmacro wails.deleteUninstaller
SectionEnd
