param(
    [string]$Version = "0.1.0-dev",
    [int]$VersionCode = 1,
    [string[]]$Arch = @("arm64", "amd64"),
    [int]$MinSdk = 28,
    [int]$TargetSdk = 36,
    [string]$AppId = "com.northlighthq.windgate",
    [string]$SignKey = "",
    [string]$SignPass = ""
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$dist = Join-Path $root "dist"

if (-not $env:ANDROID_HOME) {
    $env:ANDROID_HOME = Join-Path (Join-Path $env:LOCALAPPDATA "Android") "Sdk"
}

if (-not (Test-Path $env:ANDROID_HOME)) {
    throw "Android SDK not found at $env:ANDROID_HOME. Set ANDROID_HOME."
}

if (-not $env:ANDROID_NDK_ROOT) {
    $ndk = Get-ChildItem (Join-Path $env:ANDROID_HOME "ndk") -Directory -ErrorAction SilentlyContinue | Sort-Object Name | Select-Object -Last 1

    if (-not $ndk) {
        throw "Android NDK not found. Install it with sdkmanager or set ANDROID_NDK_ROOT."
    }

    $env:ANDROID_NDK_ROOT = $ndk.FullName
}

if (-not (Get-Command javac -ErrorAction SilentlyContinue)) {
    $userHome = [Environment]::GetFolderPath("UserProfile")
    $candidates = @()

    if ($env:JAVA_HOME) {
        $candidates += $env:JAVA_HOME
    }

    $candidates += Get-ChildItem (Join-Path $userHome ".jdks") -Directory -ErrorAction SilentlyContinue | Sort-Object Name -Descending | ForEach-Object { $_.FullName }
    $candidates += @("C:\Program Files\Android\Android Studio\jbr", "/Applications/Android Studio.app/Contents/jbr/Contents/Home")
    $jdk = $candidates | Where-Object { Test-Path (Join-Path (Join-Path $_ "bin") "javac*") } | Select-Object -First 1

    if (-not $jdk) {
        throw "No JDK found. Install JDK 17 or newer and set JAVA_HOME."
    }

    $env:JAVA_HOME = $jdk
    $env:PATH = (Join-Path $jdk "bin") + [IO.Path]::PathSeparator + $env:PATH
}

$buildTools = Get-ChildItem (Join-Path $env:ANDROID_HOME "build-tools") -Directory | Sort-Object { [version]($_.Name -replace "[^0-9.].*$", "") } | Select-Object -Last 1
$androidJar = Join-Path (Join-Path (Join-Path $env:ANDROID_HOME "platforms") "android-$TargetSdk") "android.jar"

if (-not (Test-Path $androidJar)) {
    $androidJar = Get-ChildItem (Join-Path $env:ANDROID_HOME "platforms") -Directory | Sort-Object { [int]($_.Name -replace "\D", "") } | Select-Object -Last 1 | ForEach-Object { Join-Path $_.FullName "android.jar" }
}

function Find-Tool([string]$name) {
    $tool = Get-ChildItem $buildTools.FullName -File | Where-Object { $_.BaseName -eq $name } | Sort-Object { $_.Extension -eq "" } | Select-Object -First 1

    if (-not $tool) {
        throw "$name not found in $($buildTools.FullName)"
    }

    return $tool.FullName
}

if (-not (Get-Command gogio -ErrorAction SilentlyContinue)) {
    go install gioui.org/cmd/gogio@v0.10.3
}

$numeric = ($Version -split "-")[0]
$out = Join-Path $dist "windgate-$Version-android.apk"
New-Item -ItemType Directory -Force $dist | Out-Null

$gogioArgs = @(
    "-target", "android",
    "-arch", ($Arch -join ","),
    "-appid", $AppId,
    "-name", "Windgate",
    "-version", "$numeric.$VersionCode",
    "-minsdk", $MinSdk,
    "-targetsdk", $TargetSdk,
    "-icon", (Join-Path (Join-Path $root "packaging") "windgate.png"),
    "-ldflags", "-s -w -X github.com/northlighthq/windgate/internal/core/version.Version=$Version",
    "-o", $out
)

if (-not $SignKey) {
    $SignKey = Join-Path (Join-Path ([Environment]::GetFolderPath("UserProfile")) ".android") "debug.keystore"
    $SignPass = "android"

    if (-not (Test-Path $SignKey)) {
        New-Item -ItemType Directory -Force (Split-Path $SignKey) | Out-Null
        $ErrorActionPreference = "Continue"
        keytool -genkeypair -keystore $SignKey -storepass $SignPass -keypass $SignPass -alias androiddebugkey -keyalg RSA -keysize 2048 -validity 10000 -dname "CN=Android Debug,O=Android,C=US" 2>&1 | Out-Null
        $ErrorActionPreference = "Stop"

        if ($LASTEXITCODE -ne 0) {
            throw "keytool failed"
        }
    }
}

$gogioArgs += @("-signkey", $SignKey, "-signpass", $SignPass, "-work")

Push-Location $root
$work = $null

try {
    $ErrorActionPreference = "Continue"
    $log = gogio @gogioArgs ./cmd/windgate 2>&1 | ForEach-Object { "$_" }
    $code = $LASTEXITCODE
    $line = $log | Where-Object { $_ -match "^WORKDIR=" } | Select-Object -First 1

    if ($line) {
        $work = $line.Substring("WORKDIR=".Length).Trim()
    }

    if ($code -ne 0) {
        $log | Write-Host
        throw "gogio failed"
    }

    if (-not $work -or -not (Test-Path $work)) {
        throw "gogio did not report its work directory"
    }

    $unsigned = Join-Path $work "windgate-unsigned.apk"
    $aligned = Join-Path $work "windgate-aligned.apk"
    go run ./packaging/android/relink -work $work -aapt2 (Find-Tool "aapt2") -androidjar $androidJar -o $unsigned

    if ($LASTEXITCODE -ne 0) {
        throw "relink failed"
    }

    & (Find-Tool "zipalign") -f 4 $unsigned $aligned

    if ($LASTEXITCODE -ne 0) {
        throw "zipalign failed"
    }

    & (Find-Tool "apksigner") sign --ks-pass "pass:$SignPass" --ks $SignKey --out $out $aligned

    if ($LASTEXITCODE -ne 0) {
        throw "apksigner failed"
    }
}
finally {
    $ErrorActionPreference = "Stop"
    Pop-Location

    if ($work -and (Test-Path $work)) {
        Remove-Item $work -Recurse -Force -ErrorAction SilentlyContinue
    }
}

Write-Host $out
