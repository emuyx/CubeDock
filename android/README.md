# CubeDock Android host

Native Kotlin host + embedded Go engine + WebView console. The Go engine is the
same `internal/engine` used on desktop; the Android host only owns the process,
the foreground service, the loopback console and the WebView.

## Status

Functional preview. Core login/room flow is verified on a real arm64 phone;
the mobile shell, Keystore credential store, SAF pack import and foreground
keep-alive are implemented.

- `mobile/` Go facade (gomobile bind target): `Start/Stop/Port/StatusJSON/Call`
- Kotlin `CubeDockService` foreground service with partial WakeLock/WifiLock
- Android Keystore (AES-256-GCM) credential store, migrating old plaintext files
- Kotlin `MainActivity` WebView loading `http://127.0.0.1:<port>/?app=1`
- SAF multi-file resource-pack import from the 资源包 tab
- WebUI `MobileAppShell` (bottom navigation + safe-area) when the
  `CubeDockApp` user-agent token or `?app=1` is present
- Loopback-only HTTP; no LAN console

Built locally on 2026-12-06 with Go 1.27.4, `gomobile`, NDK r27c,
JDK 21 and Gradle 8.12. The build produces one APK per ABI rather than a
universal APK.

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

The script binds one AAR containing both arm64 and x86_64, and Gradle ABI
splits produce:

```text
android/app/build/outputs/apk/debug/app-arm64-v8a-debug.apk   # phones
android/app/build/outputs/apk/debug/app-x86_64-debug.apk      # emulators
```

`-ldflags=-checklinkname=0` is required by `wlynxg/anet` on Go 1.23+.

## Release build

```powershell
# Optional: configure a signing key first
Copy-Item android\keystore.properties.example android\keystore.properties
# edit storeFile/storePassword/keyAlias/keyPassword

.\scripts\build_android.ps1 -Release
```

Outputs:

```text
android/app/build/outputs/apk/release/app-arm64-v8a-release-unsigned.apk
android/app/build/outputs/apk/release/app-x86_64-release-unsigned.apk
android/app/build/outputs/bundle/release/app-release.aab
```

With a valid `keystore.properties`, the APKs are signed and lose the
`-unsigned` suffix. `keystore.properties` and `*.jks` are ignored by Git.

## Run

- Install `app-arm64-v8a-debug.apk` on an arm64 phone; use
  `app-x86_64-debug.apk` on an x86_64 emulator.
- First launch starts the foreground service and loads the console.
- Create the administrator account in the WebView (the normal `/login` and
  setup flow is reused).
- Add accounts and start rooms as on desktop.
- The notification has a stop action; the service keeps the engine alive in the
  background.

## Not done yet

- Real-device verification of Keystore/SAF/lock-screen/Doze behavior
- Release signing key and store submission
- Battery-optimization exemption guidance
- Native UI for high-frequency pages (currently all via WebView)
