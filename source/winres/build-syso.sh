#!/bin/sh
# Builds rsrc_windows_amd64.syso (icon, version info, manifest) for the Windows exe.
# Go links any *_windows_amd64.syso in the package into Windows builds only.
set -e
cd "$(dirname "$0")"
V=$1; IFS=. read a b c <<EOF2
$V
EOF2
cat > app.rc <<EOF2

1 ICON "app.ico"
1 24 "app.manifest"
1 VERSIONINFO
FILEVERSION $a,$b,$c,0
PRODUCTVERSION $a,$b,$c,0
FILEOS 0x40004
FILETYPE 0x1
BEGIN
  BLOCK "StringFileInfo"
  BEGIN
    BLOCK "040904B0"
    BEGIN
      VALUE "CompanyName", "Cadieux Carpentry LLC"
      VALUE "FileDescription", "Cadieux Creations"
      VALUE "FileVersion", "$V"
      VALUE "InternalName", "CadieuxGames"
      VALUE "LegalCopyright", "Cadieux Carpentry LLC"
      VALUE "OriginalFilename", "CadieuxGames.exe"
      VALUE "ProductName", "Cadieux Creations"
      VALUE "ProductVersion", "$V"
    END
  END
  BLOCK "VarFileInfo"
  BEGIN
    VALUE "Translation", 0x409, 1200
  END
END
EOF2
x86_64-w64-mingw32-windres --preprocessor=cpp --preprocessor-arg=-P -O coff -i app.rc -o ../rsrc_windows_amd64.syso
