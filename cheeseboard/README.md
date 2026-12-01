# Cheese Board

Cheese Board serves CouchMouse Web from the computer you want to control. Keep the phone and computer on the same local network. Open a successful **Build Cheese Board** run and download the artifact for your system. [GitHub Actions builds](https://github.com/Poggecci/couchmouse/actions/workflows/build-cheeseboard.yml)

| Platform | Artifact | Desktop input |
| --- | --- | --- |
| Windows x64 | `CheeseBoard-windows-x64` | Mouse, keyboard, and text. Gamepad in desktop-only testing with ViGEmBus. |
| Linux x64 or Arm64 | `CheeseBoard-linux-x64` or `CheeseBoard-linux-arm64` | Mouse and keyboard in an Xorg session with XTEST |
| macOS Intel or Apple silicon | `CheeseBoard-macos-intel` or `CheeseBoard-macos-apple-silicon` | Mouse, keyboard, and text with Accessibility permission |

## Run and pair

On Windows, extract and open `CheeseBoard.exe`, choose the network adapter, and select **Start**. Scan the QR code and compare the confirmation phrases shown on the phone and desktop. Select **Approve** if they match or **Deny** if they differ. [Windows setup and ViGEmBus](../README.md#couchmouse-web-with-cheese-board-on-windows)

On Linux or macOS, extract the `.tar.gz` inside the downloaded artifact and open a terminal in its directory. On macOS, allow Cheese Board or your terminal in **System Settings → Privacy & Security → Accessibility** when prompted. [Apple Accessibility permissions](https://support.apple.com/guide/mac-help/allow-accessibility-apps-to-access-your-mac-mh43185/mac)

Run with your computer's private LAN IPv4 address.

```sh
./cheeseboard -listen 192.168.1.25
```

Scan the terminal QR code or open the printed URL on your phone. Compare the confirmation phrases in the browser and terminal. If they match, type `approve` followed by the phrase from your phone. Type `deny` for an unexpected request, `new` for another pairing code, `revoke` to revoke pairing, or `quit` to release held inputs and stop the receiver.

Running without `-listen` binds to `127.0.0.1` for testing on the computer itself. LAN pairing and input use unencrypted HTTP and WebSockets. Use a trusted local network.

## Build from source

Install Flutter and Go. On Windows, run `.\tools\build_cheeseboard.ps1` from the repository root. The executable lands in `build\cheeseboard`.

On Linux and macOS, run these commands from the repository root. On macOS, install the Xcode command-line tools so Go can link the system frameworks.

```sh
flutter pub get --enforce-lockfile
flutter build web --no-pub --no-web-resources-cdn --output "$PWD/cheeseboard/web"
cd cheeseboard
mkdir -p ../build/cheeseboard
go build -trimpath -o ../build/cheeseboard/cheeseboard .
```
