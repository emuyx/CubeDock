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
    if (-not $go) { throw 'go not found; install Go 1.27.4' }

    $gomobile = Get-Command gomobile -ErrorAction SilentlyContinue
    if (-not $gomobile) {
        Write-Output 'Installing gomobile…'
        go install golang.org/x/mobile/cmd/gomobile@latest
        if ($LASTEXITCODE -ne 0) { throw 'go install gomobile failed' }
        $env:PATH = "$(go env GOPATH)\bin;$env:PATH"
        $gomobile = Get-Command gomobile -ErrorAction SilentlyContinue
        if (-not $gomobile) { throw 'gomobile not found after install' }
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
    gomobile bind -target=android/arm64 -androidapi 26 -o android\app\libs\cubedock.aar ./mobile
    if ($LASTEXITCODE -ne 0) { throw 'gomobile bind failed' }
    Write-Output 'Built android/app/libs/cubedock.aar'

    if (Test-Path android\gradlew.bat) {
        Push-Location android
        try {
            .\gradlew.bat :app:assembleDebug
            if ($LASTEXITCODE -ne 0) { throw 'Gradle assembleDebug failed' }
        } finally {
            Pop-Location
        }
        Write-Output 'Built android/app/build/outputs/apk/debug/app-debug.apk'
    } else {
        Write-Output 'Gradle wrapper not found. Open android/ in Android Studio (or run `gradle wrapper`) to assemble the APK/AAB.'
    }
} finally {
    Pop-Location
}
