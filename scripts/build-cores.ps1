param(
    [string]$NdkPath = ""
)

if (-not $NdkPath) {
    if ($env:ANDROID_NDK_HOME) {
        $NdkPath = Join-Path $env:ANDROID_NDK_HOME "toolchains\llvm\prebuilt\windows-x86_64\bin"
    } elseif ($env:LOCALAPPDATA) {
        $sdkNdk = Join-Path $env:LOCALAPPDATA "Android\Sdk\ndk"
        if (Test-Path $sdkNdk) {
            $latest = Get-ChildItem $sdkNdk -Directory | Sort-Object Name -Descending | Select-Object -First 1
            if ($latest) {
                $NdkPath = Join-Path $latest.FullName "toolchains\llvm\prebuilt\windows-x86_64\bin"
            }
        }
    }
}

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$CoreDir = Join-Path $Root "core"
$DistServer = Join-Path $Root "dist\core\server"
$DistClient = Join-Path $Root "dist\core\client"
$JniLibs = Join-Path $Root "android\app\src\main\jniLibs"
$AndroidAssets = Join-Path $Root "android\app\src\main\assets"
$CoreBin = Join-Path $CoreDir "bin"

New-Item -ItemType Directory -Force -Path $DistServer, $DistClient, $CoreBin, $AndroidAssets | Out-Null
Push-Location $CoreDir

try {
    $serverTargets = @(
        @{ OS = "linux";   Arch = "amd64"; Out = "wrtctun-server-linux-amd64" },
        @{ OS = "linux";   Arch = "arm64"; Out = "wrtctun-server-linux-arm64" },
        @{ OS = "linux";   Arch = "386";   Out = "wrtctun-server-linux-386" },
        @{ OS = "windows"; Arch = "amd64"; Out = "wrtctun-server-windows-amd64.exe" },
        @{ OS = "darwin";  Arch = "amd64"; Out = "wrtctun-server-darwin-amd64" },
        @{ OS = "darwin";  Arch = "arm64"; Out = "wrtctun-server-darwin-arm64" }
    )

    Write-Host "==> Building server cores..." -ForegroundColor Cyan
    $env:CGO_ENABLED = "0"
    foreach ($t in $serverTargets) {
        $dir = Join-Path $DistServer "$($t.OS)-$($t.Arch)"
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        $env:GOOS = $t.OS
        $env:GOARCH = $t.Arch
        $outPath = Join-Path $dir $t.Out
        go build -ldflags="-s -w" -o $outPath ./cmd/server
        if ($LASTEXITCODE -ne 0) { throw "Failed building server $($t.OS)/$($t.Arch)" }
        Write-Host "  [OK] $outPath"
    }
    Copy-Item -Force (Join-Path $DistServer "linux-amd64\wrtctun-server-linux-amd64") (Join-Path $CoreBin "wrtctun-server-linux-amd64")
    Copy-Item -Force (Join-Path $DistServer "linux-amd64\wrtctun-server-linux-amd64") (Join-Path $AndroidAssets "wrtctun-server-linux-amd64")

    Write-Host "==> Building desktop/server client cores..." -ForegroundColor Cyan
    foreach ($t in @(
        @{ OS = "linux";   Arch = "amd64"; Out = "wrtctun-client-linux-amd64" },
        @{ OS = "linux";   Arch = "arm64"; Out = "wrtctun-client-linux-arm64" },
        @{ OS = "windows"; Arch = "amd64"; Out = "wrtctun-client-windows-amd64.exe" },
        @{ OS = "darwin";  Arch = "arm64"; Out = "wrtctun-client-darwin-arm64" }
    )) {
        $dir = Join-Path $DistClient "$($t.OS)-$($t.Arch)"
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        $env:GOOS = $t.OS
        $env:GOARCH = $t.Arch
        $outPath = Join-Path $dir $t.Out
        go build -ldflags="-checklinkname=0 -s -w" -o $outPath ./cmd/client
        if ($LASTEXITCODE -ne 0) { throw "Failed building client $($t.OS)/$($t.Arch)" }
        Write-Host "  [OK] $outPath"
    }

    if (Test-Path $NdkPath) {
        Write-Host "==> Building Android client cores (4 ABIs)..." -ForegroundColor Cyan
        $env:GOOS = "android"
        $env:CGO_ENABLED = "1"
        $androidTargets = @(
            @{ Abi = "arm64-v8a";   Arch = "arm64"; Arm = "";  CC = "aarch64-linux-android24-clang.cmd" },
            @{ Abi = "armeabi-v7a"; Arch = "arm";   Arm = "7"; CC = "armv7a-linux-androideabi24-clang.cmd" },
            @{ Abi = "x86_64";      Arch = "amd64"; Arm = "";  CC = "x86_64-linux-android24-clang.cmd" },
            @{ Abi = "x86";         Arch = "386";   Arm = "";  CC = "i686-linux-android24-clang.cmd" }
        )
        foreach ($a in $androidTargets) {
            $env:GOARCH = $a.Arch
            $env:GOARM = $a.Arm
            $env:CC = Join-Path $NdkPath $a.CC
            $jniOutDir = Join-Path $JniLibs $a.Abi
            $distOutDir = Join-Path $DistClient "android-$($a.Abi)"
            New-Item -ItemType Directory -Force -Path $jniOutDir, $distOutDir | Out-Null
            $soPath = Join-Path $jniOutDir "libclient.so"
            go build -ldflags="-checklinkname=0 -s -w" -o $soPath ./cmd/client
            if ($LASTEXITCODE -ne 0) { throw "Failed building Android ABI $($a.Abi)" }
            Copy-Item -Force $soPath (Join-Path $distOutDir "libclient.so")
            Write-Host "  [OK] Android $($a.Abi) -> $soPath"
        }
    } else {
        Write-Warning "NDK path not found at $NdkPath, skipping Android libclient.so build."
    }
} finally {
    Pop-Location
}
