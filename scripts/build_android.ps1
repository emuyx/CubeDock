param([switch]$Release)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    if (-not (Get-Command npm -ErrorAction SilentlyContinue)) {
        throw 'npm not found; install Node.js to build the embedded console'
    }
    if (-not (Test-Path 'webui-src\node_modules')) {
        npm ci --prefix webui-src
        if ($LASTEXITCODE -ne 0) { throw 'npm ci failed' }
    }
    npm --prefix webui-src run build
    if ($LASTEXITCODE -ne 0) { throw 'frontend build failed' }

    $go = Get-Command go -ErrorAction SilentlyContinue
    if (-not $go) { throw 'go not found; install Go 1.27.5' }

    $gomobile = Get-Command gomobile -ErrorAction SilentlyContinue
    if (-not $gomobile) {
        Write-Output 'Installing gomobile...'
        # Use the golang.org/x/mobile version pinned in go.mod.
        go install golang.org/x/mobile/cmd/gomobile
        if ($LASTEXITCODE -ne 0) { throw 'go install gomobile failed' }
        $env:PATH = "$(go env GOPATH)\bin;$env:PATH"
        $gomobile = Get-Command gomobile -ErrorAction SilentlyContinue
        if (-not $gomobile) { throw 'gomobile not found after install' }
    }
    if (-not (Select-String -Path go.mod -Pattern 'tool golang.org/x/mobile/cmd/gobind' -Quiet)) {
        go install golang.org/x/mobile/cmd/gobind
        if ($LASTEXITCODE -ne 0) { throw 'go install gobind failed' }
    }

    $sdk = $env:ANDROID_SDK_ROOT
    if (-not $sdk) { $sdk = $env:ANDROID_HOME }
    if (-not $env:ANDROID_NDK_HOME -and $sdk -and (Test-Path (Join-Path $sdk 'ndk'))) {
        $ndk = Get-ChildItem (Join-Path $sdk 'ndk') -Directory |
            Sort-Object Name -Descending |
            Select-Object -First 1
        if ($ndk) { $env:ANDROID_NDK_HOME = $ndk.FullName }
    }
    if (-not $env:ANDROID_NDK_HOME) {
        throw 'Android NDK not found. Set ANDROID_NDK_HOME (or install an NDK under ANDROID_HOME\ndk).'
    }
    if (-not $sdk) {
        throw 'Android SDK not found. Set ANDROID_HOME to your SDK directory.'
    }

    Write-Output "Using NDK: $env:ANDROID_NDK_HOME"
    gomobile init
    if ($LASTEXITCODE -ne 0) { throw 'gomobile init failed' }

    New-Item -ItemType Directory -Path android\app\libs -Force | Out-Null
    # Gradle ABI splits produce one APK per architecture; the AAR must contain
    # both so each split has its own libgojni.so.
    gomobile bind '-target=android/arm64,android/amd64' -androidapi 26 -ldflags=-checklinkname=0 -o android\app\libs\cubedock.aar ./mobile
    if ($LASTEXITCODE -ne 0) { throw 'gomobile bind failed' }
    Write-Output 'Built android/app/libs/cubedock.aar (arm64 + x86_64)'

    if ($Release -and -not (Test-Path android\keystore.properties)) {
        Write-Warning 'keystore.properties not found; release output will be unsigned.'
    }
    $tasks = if ($Release) {
        @('clean', ':app:assembleRelease', ':app:bundleRelease')
    } else {
        @('clean', ':app:assembleDebug')
    }

    Push-Location android
    try {
        if (Test-Path gradlew.bat) {
            .\gradlew.bat $tasks --no-daemon
        } elseif (Get-Command gradle.bat -ErrorAction SilentlyContinue) {
            gradle.bat $tasks --no-daemon
        } else {
            Write-Output 'Gradle not found. Open android/ in Android Studio or install Gradle 8.9+ to assemble the APK/AAB.'
            return
        }
        if ($LASTEXITCODE -ne 0) { throw 'Gradle build failed' }
        if ($Release) {
            Write-Output 'Built release split APKs under android/app/build/outputs/apk/release/:'
            Write-Output '  app-arm64-v8a-release.apk (or -unsigned)'
            Write-Output '  app-x86_64-release.apk (or -unsigned)'
            Write-Output 'Built AAB: android/app/build/outputs/bundle/release/app-release.aab'
        } else {
            Write-Output 'Built split APKs under android/app/build/outputs/apk/debug/:'
            Write-Output '  app-arm64-v8a-debug.apk'
            Write-Output '  app-x86_64-debug.apk'
        }
    } finally {
        Pop-Location
    }
} finally {
    Pop-Location
}
