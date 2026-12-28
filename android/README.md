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
- Host-managed console auth: the Go host issues a per-process session cookie
  and MainActivity injects it into its own WebView, so Android opens straight
  into the console with no administrator setup/login; password setup and login
  are disabled in this mode and the admin-password menu is hidden

Built locally on 2026-12-06 with Go 1.27.5, `gomobile`, NDK r27c,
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
`gradle wrapper --gradle-version 8.12` with a local Gradle install.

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
# storeFile is relative to android/app; the local key usually uses
# storeFile=../cubedock-release.jks

.\scripts\build_android.ps1 -Release
```

Outputs:

```text
android/app/build/outputs/apk/release/app-arm64-v8a-release.apk
android/app/build/outputs/apk/release/app-x86_64-release.apk
android/app/build/outputs/bundle/release/app-release.aab
```

Without a valid `keystore.properties`, Gradle emits the `-unsigned` APKs and
an unsigned AAB. `keystore.properties` and `*.jks` are ignored by Git.

Local signing certificate SHA-256:
`bd261c9223c8de1f5a030621fd3d2a70687e0d729ada8a0bf0ebc747f27a368b`.

### CI signed artifacts

The GitHub Actions `android` job builds signed artifacts when these repository
secrets exist:

- `ANDROID_KEYSTORE_BASE64` — base64 of the `.jks`
- `ANDROID_KEYSTORE_PASSWORD`
- `ANDROID_KEY_ALIAS`
- `ANDROID_KEY_PASSWORD`

It uploads `CubeDock-android-arm64-release`, `CubeDock-android-x86_64-release`
and `CubeDock-android-aab`. Debug APKs remain CI-only and are removed before a
GitHub Release is published.

## Battery optimization / Doze

App menu `⋮` → **电池优化设置** opens the system “allow background” prompt
(falling back to the battery-optimization list). Whitelisting is recommended
for long-running rooms; the foreground service also holds partial WakeLock and
WiFiLock. The loopback engine stays reachable while the screen is locked.

Emulator smoke test (x86_64, whitelisted): background + screen off + forced
deep idle, `/api/setup/status` stayed `200`, process alive; after unforce/wake
it still answered `200`.

## Run

- Install `app-arm64-v8a-debug.apk` on an arm64 phone; use
  `app-x86_64-debug.apk` on an x86_64 emulator.
- First launch starts the foreground service and loads the console directly;
  there is no administrator registration or login step on Android.
- Add accounts and start rooms as on desktop.
- The notification has a stop action; the service keeps the engine alive in the
  background.

## Not done yet

- Real arm64-device long Doze/lock-screen soak (emulator smoke passed)
- Signed-release CI run with repository secrets; store/Play App Signing policy
- Native UI for high-frequency pages (currently all via WebView)
