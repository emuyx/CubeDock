# CubeDock Android host

Native Kotlin host + embedded Go engine + WebView console. The Go engine is the
same `internal/engine` used on desktop; the Android host only owns the process,
the foreground service, the loopback console and the WebView.

## Status

`SCAFFOLD` / `UNVERIFIED`. This directory contains the first Android vertical
slice:

- `mobile/` Go facade (gomobile bind target): `Start/Stop/Port/StatusJSON/Call`
- Kotlin `CubeDockService` foreground service
- Kotlin `MainActivity` WebView loading `http://127.0.0.1:<port>/?app=1`
- WebUI `MobileAppShell` (bottom navigation + safe-area) when the
  `CubeDockApp` user-agent token or `?app=1` is present
- Loopback-only HTTP; no LAN console

Not built on all host machines yet: this scaffold requires Go 1.27.4,
`gomobile`, an Android SDK/NDK, JDK 17 or 21, and Gradle 8.9+ (or Android
Studio). The current workspace has the SDK but no NDK/gomobile/Gradle, so the
AAR/APK were not built here.

## Build

```powershell
# 1) Build the Go AAR (also rebuilds the embedded WebUI)
.\scripts\build_android.ps1

# 2) Open android/ in Android Studio, or use Gradle:
cd android
.\gradlew.bat :app:assembleDebug
```

If the Gradle wrapper is absent, Android Studio can generate it, or run
`gradle wrapper --gradle-version 8.9` with a local Gradle install.

## Run

- Install the debug APK on an arm64 device.
- First launch starts the foreground service and loads the console.
- Create the administrator account in the WebView (the normal `/login` and
  setup flow is reused).
- Add accounts and start rooms as on desktop.
- The notification has a stop action; the service keeps the engine alive in the
  background.

## Not done yet

- Android Keystore-backed `SecretStore` (first slice uses the 0600 fallback)
- SAF resource-pack import
- Doze/WakeLock tuning, ABI split, release signing
- Real-device verification of proxy/transfer modes
- Native UI for high-frequency pages (currently all via WebView)
