<p align="center">
  <img src="assets/icon/icon.png" alt="CouchMouse Logo" width="128" height="128" style="border-radius: 24px;" />
</p>

<h1 align="center">CouchMouse</h1>

<p align="center">
  <a href="https://developer.android.com/reference/android/bluetooth/BluetoothHidDevice">
    <img src="https://img.shields.io/badge/Platform-Android%209%2B-green.svg?style=flat-square" alt="Platform" />
  </a>
  <a href="https://flutter.dev">
    <img src="https://img.shields.io/badge/Framework-Flutter-blue.svg?style=flat-square" alt="Framework" />
  </a>
</p>

<p align="center">
  <strong>CouchMouse</strong> is an Android application that turns your device into a driverless Bluetooth HID keyboard and trackpad, and turns Android gaming handhelds into a Bluetooth gamepad. It emulates physical hardware over Bluetooth, working without any client or server software on the host computer.
</p>

---

For phone browser control over your local network, see [CheeseBoard](#cheeseboard).

## Features

### True Driverless Connectivity
No background services, server applications, or desktop clients are needed on your computer. The app works with Windows, macOS, Linux, ChromeOS, iPadOS, and Android TV—any device that accepts standard Bluetooth input.

### Keyboard Layouts
The app includes interactive virtual keyboards supporting six layout options:
- Full-Size (100%): Standard layout with Function keys and a numeric keypad.
- Compact Full-Size (96%): Compressed layout keeping numeric input in a space-efficient form factor.
- Tenkeyless / TKL (80%): Standard layout without the numeric keypad.
- 75% Layout: Compact layout with arrow keys and a vertical navigation bar.
- 65% Layout: Compact layout retaining direct arrow key clusters.
- 60% Layout: Minimalist layout using translation layers for auxiliary keys.

### Trackpad Control
The trackpad provides precise cursor tracking and supports the following settings:
- Adjustable pointer sensitivity (DPI) and scroll speed.
- Toggleable mouse acceleration, scroll momentum, and a trackball mode where a flick keeps the cursor gliding.
- Reversible two-finger scroll direction.
- Left-handed or right-handed trackpad position layouts in landscape mode.
- Mouse click buttons (Left, Middle, Right) and a dedicated scroll wheel zone.

### Interface Modes
- Landscape Mode: Displays a side-by-side view pairing your selected keyboard layout with the trackpad. You can drag the boundaries or swap positions to suit left- or right-handed preferences.
- Portrait Mode: Focuses on single-hand trackpad navigation. Tapping the keyboard button activates the soft keyboard, which opens your device's native system input method editor (IME) to type. The app translates character inputs into HID scan codes, and a quick-access toolbar provides access to modifier keys (Ctrl, Shift, Alt, Win/Cmd), arrow keys, Esc, Tab, and Enter.
- Rich Typing Mode (Settings → Advanced, off by default): in portrait mode, the keyboard opens a visible text box instead, so autocorrect, suggestions and voice typing work. Nothing reaches the host until you tap Send, which types the whole message, with line breaks typed as Enter. Curly quotes, dashes and ellipses are converted to plain characters. The rest of the screen is greyed out while it types. Backspace in an empty box, or the ⌫ toolbar key, deletes on the host.
- Dark Mode (Settings → Advanced, off by default): follows the phone's light or dark system theme.

### Gamepad Mode (Android handhelds)
On devices with built-in controls, such as the AYN Odin and Thor or Retroid handhelds, or on a phone with a controller attached, CouchMouse can forward the physical controls to the host as a standard Bluetooth HID gamepad.
- In **Settings**, turn on **Advanced Settings**, then **Gamepad Mode**. The trackpad and keyboard are replaced by a status screen showing the host connection, the detected controller and a live view of buttons, sticks and triggers.
- Forwards 15 buttons, the D-pad, both analog sticks and both analog triggers. Controllers without analog triggers send a full pull when L2/R2 is pressed.
- Input is captured and sent natively. The Flutter UI is only a status display, so it adds no latency.
- Changes are sent to the host immediately, capped at a report rate you choose in the menu (30, 60, 90 or 125 Hz; default 60). While nothing changes, the full state is still re-sent every 50 ms. That keeps the Bluetooth link from dropping into its slow power-saving mode, and repairs any report Android's Bluetooth stack silently dropped.
- Quick taps are never lost: a button or D-pad press that's released before the next report is still sent as a press, followed by the release.
- If inputs lag or drop on your host, lower the report rate. Sending faster than the Bluetooth link can carry makes reports queue up, which delays every input.
- Stick input is processed as soon as it arrives instead of once per screen frame (Android 11+).
- The screen stays on while gamepad mode is active. Keep CouchMouse in the foreground while playing, because Android only delivers controller input to the focused app.
- The Back, Home and volume keys keep their normal function.

## System Architecture

```mermaid
graph TD
    A[Flutter UI / Gesture Detector] -->|Touch Coordinates / Key Events| B(Input Engine)
    B -->|Method Channel: sendMouseReport / sendKeyboardReport| C(Kotlin MainActivity)
    C -->|Android Bluetooth HID Service| D[BluetoothHidDevice App Profile]
    D -->|Bluetooth SDP Link subclass 0xC8| E[Host Device]
    F[Physical controller: KeyEvent / MotionEvent] -->|GamepadInputMapper, native only| C
```

### HID Descriptors
The device registers itself under subclass code `0xC8` (combo keyboard/mouse `0xC0` plus gamepad `0x08`) using a custom SDP (Service Discovery Protocol) configuration. Keyboard, mouse and gamepad are always registered together as one composite descriptor. Hosts cache the descriptor per pairing, so changing it at runtime would force a re-pair.

#### Keyboard Report (Report ID 1 - 8 Bytes)
- Byte 0: Modifier keys bitmask (Ctrl, Shift, Alt, GUI)
- Byte 1: Reserved padding byte (constant `0x00`)
- Bytes 2-7: Up to 6 active keycode bytes (6-key rollover)

#### Mouse Report (Report ID 2 - 4 Bytes)
- Byte 0: Mouse buttons bitmask (Left Click = `0x01`, Right Click = `0x02`, Middle Click = `0x04`)
- Byte 1: Signed relative X displacement (-127 to 127)
- Byte 2: Signed relative Y displacement (-127 to 127)
- Byte 3: Signed relative scroll wheel vertical movement (-127 to 127)

#### Gamepad Report (Report ID 3 - 13 Bytes)
- Bytes 0-1: 16 buttons, little-endian. Button N is bit N-1, in Linux `BTN_GAMEPAD` order: 1 A, 2 B, 4 X, 5 Y, 7 L1, 8 R1, 9 L2, 10 R2, 11 Select, 12 Start, 13 Home, 14 L3, 15 R3 (3, 6 and 16 unused)
- Byte 2: Hat switch / D-pad in the low nibble (0 = up, clockwise; 8 = centred)
- Bytes 3-10: Left stick X, Y and right stick X (Z), Y (Rz) as signed 16-bit values (-32767 to 32767)
- Byte 11: Right trigger (Simulation: Accelerator), 0-255
- Byte 12: Left trigger (Simulation: Brake), 0-255

## Requirements

### System Requirements
- Android 9.0 (API Level 28) or higher is required. The native `BluetoothHidDevice` APIs do not exist on older versions.
- The host device must support Bluetooth keyboards and mice.

### Gamepad Host Compatibility
CouchMouse appears as a generic HID gamepad, not as an Xbox or PlayStation controller. Android's API does not let an app set the Bluetooth vendor/product ID, so pretending to be an Xbox controller is not possible without root.

| Host | Status |
|---|---|
| Steam (Windows, Linux, macOS, Steam Deck) via Steam Input | Works; configure it as a generic gamepad |
| Linux (evdev / SDL) | Works; buttons map to the standard `BTN_GAMEPAD` codes |
| Android / Android TV | Works |
| Windows games using DirectInput or SDL | Works |
| Windows games that only support XInput | Not detected directly; run them through Steam Input or an XInput wrapper (e.g. x360ce) |
| macOS / iPadOS games using Apple's GameController framework | Not supported; Apple only accepts specific controller models |
| Consoles (Switch, PlayStation, Xbox) | Not supported |

**After updating to a version with gamepad support, unpair and re-pair CouchMouse on the host.** Hosts cache the old keyboard/mouse-only descriptor and won't see the gamepad until you re-pair.

### iPhone Support
The Android app uses the system Bluetooth HID Device profile. On iPhone, use [CouchMouse Web with CheeseBoard](#cheeseboard) for mouse control over your local network.

### Required Permissions
The app requests the following permissions at runtime:
- `BLUETOOTH_CONNECT`: Access paired Bluetooth devices.
- `BLUETOOTH_ADVERTISE`: Allow discovery by host systems.
- `BLUETOOTH_SCAN`: Search for host systems.
- `ACCESS_FINE_LOCATION`: Required on older Android SDKs for Bluetooth scanning.

## Development Setup

### Prerequisites
- Flutter SDK (Stable Channel)
- Android SDK (API 28+)

### Installation and Build
1. Clone the repository:
   ```bash
   git clone https://github.com/yourusername/couchmouse.git
   cd couchmouse
   ```
2. Get dependencies:
   ```bash
   flutter pub get
   ```
3. Build and run in release mode:
   ```bash
   flutter run --release
   ```
   *Note: Running in release mode minimizes latency for pointer gestures.*

## How to Use

1. Turn on Bluetooth on both your phone and the host computer.
2. Open CouchMouse and grant the requested permissions.
3. Open the computer's Bluetooth settings.
4. In CouchMouse, tap the connection dashboard and select **Make Discoverable**.
5. Select your phone from the list of available Bluetooth devices on your computer.
6. Once paired, select your host machine from the device list in CouchMouse and press **Connect**.
7. Rotate your screen horizontally for the side-by-side keyboard and trackpad, or hold it vertically for single-hand trackpad use.

### If Android cannot start Bluetooth input

Open **Bluetooth Connections** to see the registration status. CouchMouse retries once if Android stops responding. **Reset input** releases CouchMouse’s Bluetooth mouse and keyboard registration and requests it again.

If Android still cannot register the app, tap **Phone recovery steps**. On the Galaxy S25 Ultra, turning **Bluetooth** off first, disabling **Bluetooth scanning**, then turning Bluetooth back on and restoring the scanning setting allowed the existing pairing to reconnect. The dialog opens both phone settings screens.

### Using a handheld as a gamepad
1. Pair and connect as above. If you paired before gamepad support existed, unpair and re-pair first.
2. Open **Settings**, turn on **Advanced Settings**, then turn on **Gamepad Mode**.
3. Check that your controller is listed and that pressing buttons lights up the on-screen diagram.
4. Leave CouchMouse open and play. Use **Exit Gamepad Mode** or the menu toggle to return to the trackpad.

### Back Up or Move Your Settings

In **Settings**, turn on **Advanced Settings** and choose **Export Settings** to save a binary CouchMouse backup (.pb) with Android’s file picker. On the new installation, turn on **Advanced Settings**, choose **Import Settings**, and select that file. Import replaces your global and per-computer Couch Mouse preferences, including Trackball, Trackball Friction, Gamepad Mode, and the gamepad report rate. Pair your computer in Android’s Bluetooth settings on the new phone.

<a name="cheese-board"></a>

### CheeseBoard

**Work in progress.** CheeseBoard runs on the computer you want to control and serves CouchMouse Web to your phone’s browser. The browser shares the Android app’s trackpad, keyboard layouts, rich typing box, clipboard action, and settings drawer. The settings backup format works in both clients.

Download the package for Windows x64, Linux x64 or Arm64, or macOS Intel or Apple silicon. [Release downloads](https://github.com/Poggecci/couchmouse/releases/latest) · [GitHub Actions artifacts](https://github.com/Poggecci/couchmouse/actions/workflows/build-cheeseboard.yml)

Connect the computer and phone to the same trusted local network. Start CheeseBoard, scan its QR code with your phone, and approve the request on the computer if the confirmation phrases match. Pairing and input are unencrypted over LAN HTTP.

Windows has a pairing window. Linux and macOS use the terminal. Linux supports mouse and keyboard input on Xorg, and macOS requires Accessibility permission for desktop input. [Platform setup and local builds](cheeseboard/README.md)

<a name="couchmouse-web-with-cheese-board-on-windows"></a>

#### CouchMouse Web with CheeseBoard on Windows

For clipboard text over the LAN, select **Paste**, paste into the field that opens, and select **Send**. CheeseBoard sends the text to the focused Windows app, including Unicode characters.

On iPhone or iPad, tap the CouchMouse keyboard icon, then tap the text field to open the system keyboard. The shortcut row stays open so you can tap the field again after dismissing the keyboard. To use CouchMouse without Safari’s address bar, open the CheeseBoard page in Safari, then choose **Share → Add to Home Screen** and enable **Open as Web App** if offered. You may need to pair again when opening from the Home Screen.

Extract the Windows package and open `CheeseBoard.exe`. To build and run it from source, install Flutter and Go and run these commands from the repository root.

```powershell
.\tools\build_cheeseboard.ps1
.\build\cheeseboard\CheeseBoard.exe
```

1. Check the selected network and select **Start**. CheeseBoard prefers a connected Ethernet or Wi-Fi adapter. A PC on Ethernet and a phone on Wi-Fi can connect when both are on the same LAN. The **Desktop-only test** option (`127.0.0.1`) is for a browser on the PC itself.
2. Scan the QR code and compare the confirmation phrase on your phone and computer. Select **Approve** if they match or **Deny** if they differ. **New pairing code** shows a fresh QR code for another phone. If you open the address manually, tap the connection card and enter the pairing code shown in CheeseBoard.
3. CouchMouse retries interrupted connections automatically. If it cannot reconnect, check that both devices are on the same network and CheeseBoard is running, then open the connection card and tap **Retry**. Use **Revoke** on the desktop to require a new pairing, or **Stop** to close the listener.

If Windows Firewall asks for access, allow CheeseBoard on the private network.

Browser **Gamepad Mode** requires a secure context, so it is unavailable on a phone connected over LAN HTTP. On Windows, you can try it from the **Desktop-only test** address with a controller connected to the PC and a compatible ViGEmBus driver. [ViGEmBus driver](https://github.com/nefarius/ViGEmBus/releases/tag/v1.22.0)

### Linux: Cursor Lags or Stutters

Linux computers also connect to your phone for call and media audio. On some phones, such as the Galaxy S25, this audio slows CouchMouse down. The cursor freezes while a sound plays, or lags by seconds until you reconnect.

1. On the phone, open Bluetooth settings, tap the gear next to your computer, and turn off **Calls** and **Audio** (**Media audio** on some phones).
2. Disconnect and reconnect in CouchMouse.

**Optional:** if the cursor still lags, stop your computer from connecting audio to phones. Needs WirePlumber 0.5 or newer (`wireplumber --version`). Paste this into a terminal:

```bash
mkdir -p ~/.config/wireplumber/wireplumber.conf.d && cat > ~/.config/wireplumber/wireplumber.conf.d/51-couchmouse.conf <<'EOF'
monitor.bluez.rules = [
  {
    matches = [ { device.form-factor = "phone" } ]
    actions = { update-props = { bluez5.auto-connect = [ ] } }
  }
]
EOF
systemctl --user restart wireplumber
```

Then reconnect in CouchMouse. Your phone can still start audio to the computer itself. To undo:

```bash
rm ~/.config/wireplumber/wireplumber.conf.d/51-couchmouse.conf && systemctl --user restart wireplumber
```

### Signing GitHub Releases

Use the same Android signing keystore for every published APK and keep an encrypted backup of the keystore and its passwords. In GitHub Actions, configure these repository secrets.

- `ANDROID_KEYSTORE_BASE64` containing the base64-encoded keystore
- `ANDROID_KEYSTORE_PASSWORD` containing the keystore password
- `ANDROID_KEY_ALIAS` containing the signing key alias
- `ANDROID_KEY_PASSWORD` containing the signing key password

Set the repository variable `ANDROID_SIGNING_CERT_SHA256` to the SHA-256 fingerprint of the signing certificate. Find it with `keytool -list -v -keystore <keystore> -alias <alias>`. The release workflow verifies this fingerprint before publishing. Enable **verify_only** when testing signing without publishing. Keep the application ID and increment the Android version code for each release. Local development builds can use the debug key.

## Testing
- Flutter tests: `flutter test`
- Native JVM unit tests for the HID gamepad report, descriptor and input mapping (`android/app/src/test`): after `flutter build apk` has generated the Gradle wrapper, run `cd android && ./gradlew :app:testDebugUnitTest`
- Manual hardware checklist for gamepad mode: [`docs/gamepad/TESTING.md`](docs/gamepad/TESTING.md)

### Safari keyboard testing

Use Flutter, Go, and Node.js 20 or newer. Run these commands from the repository root. Install the browser once per Playwright version.

```sh
npm --prefix tools/safari ci
npm --prefix tools/safari exec -- playwright install webkit
```

After editing the web UI, rebuild it and run the keyboard check. It exercises the iPhone-sized layout, pairing, a simulated keyboard inset, first-character input, Unicode, Backspace, and reopening the field. Screenshots are saved under `build/safari/`.

```sh
flutter build web --no-web-resources-cdn --output cheeseboard/web
npm --prefix tools/safari run check
```

Use **serve** for a manual check in iPhone Safari or Xcode’s iPhone Simulator. Open the pairing URL printed in the terminal. The fixture auto-approves the test session and logs keyboard reports and sample text. It uses a test input adapter with no Windows input injection. Browse to the new URL if the code expires, or restart **serve** to try a fresh session.

```sh
npm --prefix tools/safari run serve
```

On the same Mac as Simulator, use the default loopback address. For a Mac on the same network as Windows, run `node tools/safari/run.cjs serve --bind ADDRESS:8788` with the Windows LAN address. For an iPhone in [BrowserStack Live](https://www.browserstack.com/docs/live/get-started/launch-dashboard), run [BrowserStack Local](https://www.browserstack.com/docs/live/local-testing/set-up-local-testing) on the machine serving the fixture and use its iOS hostname alias.

```sh
node tools/safari/run.cjs serve --host bs-local.com
```

Tap CouchMouse’s keyboard button, tap the field, and watch where Safari places its address bar and software keyboard. Type a sample, tap the shortcut row, dismiss the keyboard, and reopen the field. Compare portrait and landscape. On an iPhone with Home Screen web apps available, repeat from the Home Screen icon to compare with the normal Safari tab. Playwright covers the page layout and input handling, while the manual check covers the browser chrome and keyboard animation.
