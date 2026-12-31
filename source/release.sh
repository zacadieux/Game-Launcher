#!/bin/sh
# Build the .deb and Windows zip for the version in main.go, and copy them
# plus a fresh update/latest.json into the Game-Launcher repo checkout ($1).
set -e
cd "$(dirname "$0")"
V=$(sed -n 's/^const Version = "\(.*\)"/\1/p' main.go)
NOTES=$(printf '%s' "${NOTES:-Bug fixes}" | sed 's/\\/\\\\/g; s/"/\\"/g')
G=${1:-/home/claude/game-launcher}
R=build/deb; rm -rf $R; mkdir -p $R/DEBIAN $R/usr/bin $R/usr/share/applications $R/usr/share/doc/cadieux-games
# The Linux build uses WebKitGTK 4.1 for its own window. webview_go asks
# pkg-config for webkit2gtk-4.0, so point that name at 4.1.
PC=build/pkgconfig; mkdir -p $PC
sed 's/-lwebkit2gtk-[0-9.]*/-lwebkit2gtk-4.1/' /usr/lib/x86_64-linux-gnu/pkgconfig/webkit2gtk-4.1.pc > $PC/webkit2gtk-4.0.pc
PKG_CONFIG_PATH=$PWD/$PC CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o $R/usr/bin/cadieux-games .
objdump -p $R/usr/bin/cadieux-games | grep -q 'libwebkit2gtk-4.1' || { echo "linux build has no window support"; exit 1; }
# app icons drawn from the same logo the window uses
for s in 256 128 64 48; do mkdir -p $R/usr/share/icons/hicolor/${s}x${s}/apps; rsvg-convert -w $s -h $s ui/icon.svg -o $R/usr/share/icons/hicolor/${s}x${s}/apps/cadieux-games.png; done
mkdir -p $R/usr/share/icons/hicolor/scalable/apps && cp ui/icon.svg $R/usr/share/icons/hicolor/scalable/apps/cadieux-games.svg
cat > $R/usr/share/applications/cadieux-games.desktop <<EOF
[Desktop Entry]
Type=Application
Name=Cadieux Creations
GenericName=Game Launcher
Comment=Download, update and play all the Cadieux games
Keywords=games;launcher;Cadieux Games;
Exec=cadieux-games
Icon=cadieux-games
Terminal=false
Categories=Game;
StartupWMClass=cadieux-games
EOF
cat > $R/DEBIAN/control <<EOF
Package: cadieux-games
Version: $V
Section: games
Priority: optional
Architecture: amd64
Depends: dpkg, xdg-utils, libwebkit2gtk-4.1-0, libgtk-3-0
Recommends: chromium-browser | chromium | google-chrome-stable | microsoft-edge-stable, pkexec | policykit-1
Maintainer: Cadieux Carpentry LLC <noreply@cadicarp.com>
Description: Cadieux Creations game launcher
 One place to download, update and play Heavy Diggin', Slinger,
 Abyssal Salvage, Sea Seeker and every other Cadieux game. Games install for
 your user only, update themselves, and browser games play offline.
EOF
echo "Cadieux Creations launcher. Copyright Cadieux Carpentry LLC." > $R/usr/share/doc/cadieux-games/copyright
rm -f build/*.deb build/*.zip build/*.exe
dpkg-deb --root-owner-group -Zxz --build $R build/cadieux-games_${V}_amd64.deb >/dev/null
W=build/win/CadieuxGames; rm -rf build/win; mkdir -p $W
winres/build-syso.sh "$V"   # icon, version info and manifest for the Windows exe
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui -s -w" -o $W/CadieuxGames.exe .
(cd winres && makensis -V2 -DVERSION="$V" -DEXE="$(cd .. && pwd)/$W/CadieuxGames.exe" -DOUT="$(cd .. && pwd)/build/CadieuxCreations-Setup-${V}.exe" installer.nsi)
printf 'Cadieux Creations %s for Windows (64-bit)\r\n\r\nThe easiest way to install is CadieuxCreations-Setup.exe from github.com/zacadieux/Game-Launcher (update folder).\r\nThis zip is the portable version: run CadieuxGames.exe. Nothing to install: it adds itself to the Start menu as Cadieux Creations the first time, and games and settings go in %%LOCALAPPDATA%%\\CadieuxGames.\r\nIt opens in its own window using Microsoft Edge WebView2, which every Windows 10/11 PC has.\r\nIf SmartScreen says it does not recognise the app, choose "More info" and "Run anyway".\r\nLater versions update themselves from inside the launcher.\r\n' $V > $W/README.txt
(cd build/win && zip -qr ../CadieuxGames-${V}-windows.zip CadieuxGames)
[ -d "$G/update" ] || exit 0
for f in $G/update/cadieux-games_*_amd64.deb $G/update/CadieuxGames-*-windows.zip $G/update/CadieuxCreations-Setup-[0-9]*.exe; do
  case "$f" in *1.10.0*) ;; *) rm -f "$f" ;; esac  # 1.10.0 stays while cadicarp.com links to it
done
cp build/cadieux-games_${V}_amd64.deb build/CadieuxGames-${V}-windows.zip build/CadieuxCreations-Setup-${V}.exe $G/update/
# the same files under names that never change, for download links (website, README)
cp build/cadieux-games_${V}_amd64.deb $G/update/cadieux-creations-latest_amd64.deb
cp build/CadieuxCreations-Setup-${V}.exe $G/update/CadieuxCreations-Setup-latest.exe
cp build/CadieuxGames-${V}-windows.zip $G/update/CadieuxCreations-latest-windows.zip
S=$(sha256sum build/CadieuxCreations-Setup-${V}.exe|cut -d' ' -f1)
D=$(sha256sum build/cadieux-games_${V}_amd64.deb|cut -d' ' -f1); Z=$(sha256sum build/CadieuxGames-${V}-windows.zip|cut -d' ' -f1)
cat > $G/update/latest.json <<EOF
{
 "version": "$V",
 "notes": "$NOTES",
 "linux": { "file": "cadieux-games_${V}_amd64.deb", "sha256": "$D" },
 "windows": { "file": "CadieuxGames-${V}-windows.zip", "sha256": "$Z" },
 "windowsSetup": { "file": "CadieuxCreations-Setup-${V}.exe", "sha256": "$S" }
}
EOF
mkdir -p $G/source && rm -f $G/source/*.go && cp *.go go.mod go.sum catalog.json release.sh $G/source/ && rm -rf $G/source/ui $G/source/winres && cp -r ui winres $G/source/ && rm -f $G/source/winres/app.rc
echo "Released $V"
