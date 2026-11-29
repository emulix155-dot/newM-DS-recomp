[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string]$RomPath,
    [string]$BuildRoot = "build-remastered",
    [string]$OutputDirectory = "dist/NSMB-DS-Remastered",
    [string]$LogPath = "",
    [switch]$NoLaunch
)
Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$script:BuildLogPath = $LogPath
$script:BuildPhasePercent = @{
    "Verify exact USA A2DE revision 0 ROM" = 3
    "Resolve Windows build toolchain" = 7
    "Resolve correct NSMB DS box art" = 10
    "Configure NSMB ARM9/ARM7 recompilation" = 12
    "Extract ROM and generate static C banks" = 35
    "Generate the embedded FreeBIOS static code banks" = 43
    "Configure native Nintendo DS runner" = 52
    "Build native runner and resolution tests" = 80
    "Build Windows launcher" = 91
    "Stage local game folder" = 97
    "Collect MinGW runtime DLLs" = 99
}
function Write-BuildLog([string]$Message) {
    if (-not $script:BuildLogPath) { return }
    try {
        if ($Message.StartsWith("@@NSMB_PROGRESS|")) {
            $line = $Message
        } else {
            $line = ("[{0}] {1}" -f (Get-Date -Format "HH:mm:ss"), $Message)
        }
        [IO.File]::AppendAllText($script:BuildLogPath, $line + [Environment]::NewLine, [Text.UTF8Encoding]::new($false))
    } catch {
        # Logging must never prevent the build itself from continuing.
    }
}
function Step([string]$Message) {
    $percent = 5
    if ($script:BuildPhasePercent.ContainsKey($Message)) { $percent = $script:BuildPhasePercent[$Message] }
    Write-BuildLog("@@NSMB_PROGRESS|$percent|$Message")
    Write-Host ""
    Write-Host "==> $Message" -ForegroundColor Cyan
}
function Get-PEImportedDllNames([string[]]$ObjdumpLines) {
    foreach ($line in $ObjdumpLines) {
        # GNU objdump indents its "DLL Name:" records.
        $normalizedLine = ([string]$line).Trim()
        if ($normalizedLine.StartsWith("DLL Name:", [StringComparison]::OrdinalIgnoreCase)) {
            $normalizedLine.Substring("DLL Name:".Length).Trim()
        }
    }
}
function Run([string]$Exe, [string[]]$CommandArgs) {
    # Do not name this parameter $Args: PowerShell reserves $args as an
    # automatic variable, which can shadow the parameter and drop arguments.
    $invocation = ("[{0}] {1}" -f (Split-Path -Leaf $Exe), ($CommandArgs -join " "))
    Write-BuildLog($invocation)
    Write-Host $invocation -ForegroundColor DarkGray
    # Route native stdout and stderr through the PowerShell pipeline so each
    # complete line can be written to the GUI's build log as it is produced.
    & $Exe @CommandArgs 2>&1 | ForEach-Object {
        $outputLine = "$_"
        Write-BuildLog($outputLine)
        Write-Output $outputLine
    }
    if ($LASTEXITCODE -ne 0) { throw "Command failed ($LASTEXITCODE): $Exe" }
}
function Need([string]$Name) {
    $c = Get-Command $Name -ErrorAction SilentlyContinue
    if (-not $c) { throw "Required command '$Name' is missing from PATH." }
    return $c.Source
}
function MsysToolchain {
    $candidates = @()
    if ($env:MSYS2_ROOT) { $candidates += $env:MSYS2_ROOT }
    $candidates += @("C:\msys64", "C:\tools\msys64", "$env:USERPROFILE\msys64")
    foreach ($candidate in $candidates) {
        if (-not $candidate) { continue }
        $rootPath = (Resolve-Path $candidate -ErrorAction SilentlyContinue)
        if (-not $rootPath) { continue }
        $rootPath = $rootPath.Path
        $ucrtBin = Join-Path $rootPath "ucrt64\bin"
        if (Test-Path (Join-Path $ucrtBin "g++.exe")) {
            return @{ Root = $rootPath; Bin = $ucrtBin; Prefix = (Join-Path $rootPath "ucrt64"); Environment = "UCRT64" }
        }
        $mingwBin = Join-Path $rootPath "mingw64\bin"
        if (Test-Path (Join-Path $mingwBin "g++.exe")) {
            return @{ Root = $rootPath; Bin = $mingwBin; Prefix = (Join-Path $rootPath "mingw64"); Environment = "MINGW64" }
        }
    }
    throw "MSYS2 UCRT64 (recommended) or MINGW64 was not found. Install MSYS2 UCRT64 and run: pacman -S --needed mingw-w64-ucrt-x86_64-gcc mingw-w64-ucrt-x86_64-cmake mingw-w64-ucrt-x86_64-ninja mingw-w64-ucrt-x86_64-sdl3"
}

$root = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$rom = (Resolve-Path -LiteralPath $RomPath).Path
$item = Get-Item -LiteralPath $rom
if ($item.Length -ne 33554432) { throw "ROM size must be exactly 33,554,432 bytes." }

Step "Resolve correct NSMB DS box art"
$boxartPath = Join-Path $root "assets\\boxart_nsmb_us.png"
if (-not (Test-Path -LiteralPath $boxartPath) -or (Get-Item -LiteralPath $boxartPath).Length -lt 50000) {
    $boxartUrl = "https://images.launchbox-app.com/a08e82a1-34b7-455e-bdb5-277a28a05cfc.png"
    $boxartTemp = "$boxartPath.download"
    Write-BuildLog "Downloading the North American New Super Mario Bros. DS front cover."
    Invoke-WebRequest -Uri $boxartUrl -OutFile $boxartTemp -UseBasicParsing
    $downloaded = Get-Item -LiteralPath $boxartTemp
    if ($downloaded.Length -lt 50000) {
        Remove-Item -LiteralPath $boxartTemp -Force -ErrorAction SilentlyContinue
        throw "Downloaded NSMB DS box art is unexpectedly small."
    }
    $signature = [IO.File]::ReadAllBytes($boxartTemp)
    if ($signature.Length -lt 8 -or
        $signature[0] -ne 0x89 -or $signature[1] -ne 0x50 -or
        $signature[2] -ne 0x4E -or $signature[3] -ne 0x47) {
        Remove-Item -LiteralPath $boxartTemp -Force -ErrorAction SilentlyContinue
        throw "Downloaded NSMB DS box art is not a valid PNG file."
    }
    Move-Item -LiteralPath $boxartTemp -Destination $boxartPath -Force
}
Write-BuildLog ("NSMB box art ready: {0} bytes" -f (Get-Item -LiteralPath $boxartPath).Length)

Step "Verify exact USA A2DE revision 0 ROM"
$sha1 = (Get-FileHash -LiteralPath $rom -Algorithm SHA1).Hash.ToLowerInvariant()
$sha256 = (Get-FileHash -LiteralPath $rom -Algorithm SHA256).Hash.ToLowerInvariant()
if ($sha1 -ne "a22713711b5cd58dfbafc9688dadea66c59888ce") { throw "Unsupported ROM SHA-1: $sha1" }
if ($sha256 -ne "9f67fef1b4c73e966767f6153431ada3751dc1b0da2c70f386c14a5e3017f354") { throw "Unsupported ROM SHA-256: $sha256" }
# The exact SHA-1/SHA-256 pair above pins this image to USA A2DE revision 0.
# Avoid reopening the source path here: network/UNC providers can reject File.OpenRead
# even after PowerShell's file hashing has successfully read the same file.
Write-Host "Verified USA A2DE revision 0 by exact SHA-1/SHA-256 ($sha1)" -ForegroundColor Green
Write-BuildLog "Verified USA A2DE revision 0 by exact SHA-1/SHA-256 ($sha1)"

Step "Resolve Windows build toolchain"
$msys = MsysToolchain
$bin = $msys.Bin
$env:PATH = "$bin;$env:PATH"
$env:CMAKE_PREFIX_PATH = $msys.Prefix
Write-Host "Using MSYS2 $($msys.Environment): $bin" -ForegroundColor DarkGray
Write-BuildLog "Using MSYS2 $($msys.Environment): $bin"
$cmake = Need "cmake.exe"
$null = Need "ninja.exe"
$null = Need "gcc.exe"
$null = Need "g++.exe"
# Prefer the exact Python interpreter shipped in Support. PYTHONHOME alone
# is not sufficient: using a different host python.exe with this stdlib causes
# ABI errors such as "SRE module mismatch".
$python = $null
if ($env:NSMB_PYTHON -and (Test-Path -LiteralPath $env:NSMB_PYTHON)) {
    $python = (Resolve-Path -LiteralPath $env:NSMB_PYTHON).Path
} elseif ($env:PYTHONHOME -and (Test-Path -LiteralPath (Join-Path $env:PYTHONHOME "python.exe"))) {
    $python = (Resolve-Path -LiteralPath (Join-Path $env:PYTHONHOME "python.exe")).Path
} else {
    $pythonCmd = Get-Command "python.exe" -ErrorAction SilentlyContinue
    if (-not $pythonCmd) { $pythonCmd = Get-Command "py.exe" -ErrorAction SilentlyContinue }
    if (-not $pythonCmd) { throw "Python 3.11+ is required; no interpreter was found." }
    $python = $pythonCmd.Source
}
Write-Host "Using Python interpreter: $python" -ForegroundColor DarkGray
Write-BuildLog "Using Python interpreter: $python"
$pythonProbe = & $python -c "import sys, argparse, re; print('%d.%d.%d' % sys.version_info[:3]); print(sys.executable); print(sys.prefix)"
if ($LASTEXITCODE -ne 0) {
    throw "The selected Python interpreter cannot import its standard library. Check the bundled Support\\python runtime."
}
$pythonVersion = ($pythonProbe | Select-Object -First 1).Trim()
$parts = $pythonVersion.Split('.')
if ([int]$parts[0] -lt 3 -or ([int]$parts[0] -eq 3 -and [int]$parts[1] -lt 11)) { throw "Python 3.11+ required; found $pythonVersion." }
& $python -c "import ndspy" 2>$null
if ($LASTEXITCODE -ne 0) {
    Write-Host "Installing ndspy into the selected Python environment..."
    Run $python @("-m", "pip", "install", "ndspy")
}
$required = @(
    "ndsrecomp\external\arm-recomp-core\cmake\ArmRecompCore.cmake",
    "ndsrecomp\runner\vendor\melonds\GPU3D.cpp",
    "ndsrecomp\vendor\freebios\freebios_images.cpp",
    "third_party\recomp-ui\recomp_ui.cmake"
)
foreach ($relative in $required) {
    if (-not (Test-Path (Join-Path $root $relative))) { throw "Incomplete source checkout; missing $relative. Clone with --recurse-submodules." }
}
if (-not (Test-Path (Join-Path $env:CMAKE_PREFIX_PATH "lib\cmake\SDL3\SDL3Config.cmake"))) {
    throw "SDL3 development package not found in $($msys.Environment). For UCRT64 run: pacman -S --needed mingw-w64-ucrt-x86_64-sdl3"
}
$buildRootPath = if ([IO.Path]::IsPathRooted($BuildRoot)) { $BuildRoot } else { Join-Path $root $BuildRoot }
$outputPath = if ([IO.Path]::IsPathRooted($OutputDirectory)) { $OutputDirectory } else { Join-Path $root $OutputDirectory }
$generatorBuild = Join-Path $buildRootPath "generator"
$runnerBuild = Join-Path $buildRootPath "runner"
$launcherBuild = Join-Path $buildRootPath "launcher"
$banks = Join-Path $root "generated\recomp"
$parallel = "$([Environment]::ProcessorCount)"

# Stage the verified ROM on a local disk. This avoids passing UNC paths to
# CMake/Ninja and to downstream tools that do not consistently support them.
$stagedRomPath = Join-Path ([IO.Path]::GetTempPath()) ("NSMB-DS-Remastered-" + [Guid]::NewGuid().ToString("N") + ".nds")
Copy-Item -LiteralPath $rom -Destination $stagedRomPath
$stagedSize = (Get-Item -LiteralPath $stagedRomPath).Length
$stagedSha1 = (Get-FileHash -LiteralPath $stagedRomPath -Algorithm SHA1).Hash.ToLowerInvariant()
$stagedSha256 = (Get-FileHash -LiteralPath $stagedRomPath -Algorithm SHA256).Hash.ToLowerInvariant()
if ($stagedSize -ne 33554432 -or $stagedSha1 -ne $sha1 -or $stagedSha256 -ne $sha256) {
    Remove-Item -LiteralPath $stagedRomPath -Force -ErrorAction SilentlyContinue
    throw "The local staged ROM does not match the verified source image."
}
$rom = (Resolve-Path -LiteralPath $stagedRomPath).Path
Write-Host "Staged verified ROM on local disk: $rom" -ForegroundColor Green
Write-BuildLog "Staged verified ROM on local disk: $rom"

Push-Location $root
try {
    Step "Configure NSMB ARM9/ARM7 recompilation"
    Run $cmake @("-S", $root, "-B", $generatorBuild, "-G", "Ninja", "-DCMAKE_BUILD_TYPE=Release", "-DCMAKE_PREFIX_PATH=$env:CMAKE_PREFIX_PATH", "-DPython3_EXECUTABLE=$python", "-DNSMB_PYTHON=$python", "-DNSMB_ROM=$rom", "-DNSMB_COALESCE_FALLTHROUGHS=OFF", "-DNSMB_BUILD_LAUNCHER=OFF")
    Step "Extract ROM and generate static C banks"
    Run $cmake @("--build", $generatorBuild, "--target", "nsmb_generate_banks", "--parallel", $parallel)
    if (-not (Test-Path (Join-Path $banks "nsmb_arm9_dispatch.c"))) { throw "The ARM9 static dispatch table was not generated." }

    Step "Generate the embedded FreeBIOS static code banks"
    $recompilerCandidates = @(Get-ChildItem -LiteralPath $generatorBuild -Filter "nds_recompile.exe" -Recurse -File)
    if ($recompilerCandidates.Count -eq 0) { throw "nds_recompile.exe was not produced by the NSMB generator build." }
    $recompiler = $recompilerCandidates[0].FullName
    $ndsGenerated = Join-Path $root "ndsrecomp\generated"
    $freebiosInputs = Join-Path $buildRootPath "freebios-inputs"
    $extractFreebios = Join-Path $root "ndsrecomp\tools\extract_freebios_images.py"
    Run $python @($extractFreebios, "--source", (Join-Path $root "ndsrecomp\vendor\freebios\freebios_images.cpp"), "--out", $freebiosInputs)
    $freebiosJobs = @(
        @{ Config = "freebios9.toml"; Image = "drastic_bios_arm9.bin"; Bank = "freebios_arm9" },
        @{ Config = "freebios7.toml"; Image = "drastic_bios_arm7.bin"; Bank = "freebios_arm7" }
    )
    foreach ($job in $freebiosJobs) {
        $config = Join-Path $root ("ndsrecomp\bios\" + $job.Config)
        $image = Join-Path $freebiosInputs $job.Image
        if (-not (Test-Path $config) -or -not (Test-Path $image)) {
            throw "FreeBIOS static bank input missing: $config or $image."
        }
        Run $recompiler @("--config", $config, "--bin", $image, "--out", $ndsGenerated, "--bank", $job.Bank, "--shards", "1")
    }
    foreach ($requiredBank in @("freebios_arm9_dispatch.c", "freebios_arm7_dispatch.c")) {
        if (-not (Test-Path (Join-Path $ndsGenerated $requiredBank))) { throw "FreeBIOS bank output missing: $requiredBank" }
    }

    Step "Configure native Nintendo DS runner"
    Run $cmake @("-S", (Join-Path $root "ndsrecomp\runner"), "-B", $runnerBuild, "-G", "Ninja", "-DCMAKE_BUILD_TYPE=Release", "-DCMAKE_PREFIX_PATH=$env:CMAKE_PREFIX_PATH", "-DPython3_EXECUTABLE=$python", "-DNDS_BOOTSTRAP_FIRMWARE=ON", "-DNDS_FREEBIOS_ONLY=ON", "-DNDS_TITLE_BANK_DIR=$banks", "-DNDS_TITLE_ROM_SHA1=$sha1", "-DNDS_APPLICATION_NAME=New Super Mario Bros DS Decomp", "-DNDS_RUNNER_OUTPUT_NAME=New Super Mario Bros DS Decomp Runner", "-DNDS_SDL_BACKEND=SDL3", "-DNDS_ENABLE_COMPUTE_RENDERER=ON")
    Step "Build native runner and resolution tests"
    Run $cmake @("--build", $runnerBuild, "--target", "frontend_config_test", "nds_runner", "--parallel", $parallel)
    $ctest = Need "ctest.exe"
    Run $ctest @("--test-dir", $runnerBuild, "-R", "^frontend_config_test$", "--output-on-failure")

    Step "Build Windows launcher"
    Run $cmake @("-S", $root, "-B", $launcherBuild, "-G", "Ninja", "-DCMAKE_BUILD_TYPE=Release", "-DCMAKE_PREFIX_PATH=$env:CMAKE_PREFIX_PATH", "-DPython3_EXECUTABLE=$python", "-DNSMB_PYTHON=$python", "-DNSMB_ROM=$rom", "-DNSMB_COALESCE_FALLTHROUGHS=OFF", "-DNSMB_BUILD_LAUNCHER=ON")
    Run $cmake @("--build", $launcherBuild, "--target", "nsmb_launcher", "--parallel", $parallel)

    Step "Stage local game folder"
    if (Test-Path $outputPath) { throw "Output folder already exists: $outputPath. Remove it or choose another -OutputDirectory." }
    New-Item -ItemType Directory -Path $outputPath -Force | Out-Null
    $launcherExe = Join-Path $launcherBuild "New Super Mario Bros DS Decomp.exe"
    $runnerExe = Join-Path $runnerBuild "New Super Mario Bros DS Decomp Runner.exe"
    foreach ($file in @($launcherExe, $runnerExe)) {
        if (-not (Test-Path $file)) { throw "Expected executable missing: $file" }
        Copy-Item -LiteralPath $file -Destination $outputPath
    }
    Copy-Item -LiteralPath (Join-Path $root "game.toml") -Destination $outputPath
    Copy-Item -LiteralPath $rom -Destination (Join-Path $outputPath "New Super Mario Bros. (USA).nds")
    $assets = Join-Path $launcherBuild "assets"
    if (Test-Path $assets) { Copy-Item -LiteralPath $assets -Destination $outputPath -Recurse -Force }
    $boxart = Join-Path $launcherBuild "boxart.tga"
    if (Test-Path $boxart) { Copy-Item -LiteralPath $boxart -Destination $outputPath -Force }

    $manifest = [ordered]@{
        product = "NSMB DS Remastered"
        version = "0.2.0-alpha"
        built_utc = [DateTime]::UtcNow.ToString("o")
        rom = [ordered]@{ game_code = "A2DE"; revision = 0; sha1 = $sha1; sha256 = $sha256; size_bytes = $item.Length }
        rendering = [ordered]@{ internal_resolution = 8; scope = "3D raster only"; backend = "OpenGL 4.3 compute; driver buffer limits checked at startup" }
        status = "experimental native static recompilation; top-only layout is available; Wii character replacement is not implemented"
        note = "Contains the user's ROM copy. Do not upload or redistribute the output folder."
    }
    $manifest | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath (Join-Path $outputPath "build-manifest.json") -Encoding UTF8
    @"
NSMB DS REMASTERED — EXPERIMENTAL LOCAL BUILD

ROM: USA A2DE revision 0
SHA-1: $sha1
SHA-256: $sha256
3D internal resolution target: 8x

Launch: New Super Mario Bros DS Decomp.exe

The top screen is displayed on its own. Mouse clicks on the visible screen are mapped to the virtual DS touchscreen for menus. The 8x setting applies to the native 3D raster only. The New Super Mario Bros. Wii character replacement is not implemented yet.

This directory contains your local ROM copy. Do not redistribute it.
"@ | Set-Content -LiteralPath (Join-Path $outputPath "BUILD-INFO.txt") -Encoding UTF8
    Step "Collect MinGW runtime DLLs"
    $objdump = Need "objdump.exe"
    # Recursively collect direct and transitive MinGW/UCRT DLL dependencies.
    # SDL3 and libstdc++ have their own runtime imports which are not necessarily
    # listed in the two top-level executables.
    $pending = [Collections.Generic.List[string]]::new()
    $pending.Add($launcherExe)
    $pending.Add($runnerExe)
    $scanned = [Collections.Generic.HashSet[string]]::new([StringComparer]::OrdinalIgnoreCase)
    $systemDllNames = @(
        "KERNEL32.DLL", "USER32.DLL", "ADVAPI32.DLL", "SHELL32.DLL",
        "GDI32.DLL", "OLE32.DLL", "OLEAUT32.DLL", "COMDLG32.DLL",
        "COMCTL32.DLL", "WS2_32.DLL", "IPHLPAPI.DLL", "CRYPT32.DLL",
        "BCRYPT.DLL", "NTDLL.DLL", "RPCRT4.DLL", "SHLWAPI.DLL",
        "SETUPAPI.DLL", "WINMM.DLL", "IMM32.DLL", "VERSION.DLL",
        "DWMAPI.DLL", "POWRPROF.DLL", "OPENGL32.DLL", "GLU32.DLL", "DDRAW.DLL"
    )
    while ($pending.Count -gt 0) {
        $current = $pending[0]
        $pending.RemoveAt(0)
        if (-not (Test-Path -LiteralPath $current)) { continue }
        $fullCurrent = [IO.Path]::GetFullPath($current)
        if (-not $scanned.Add($fullCurrent)) { continue }
        $lines = & $objdump -p $current 2>$null
        if ($LASTEXITCODE -ne 0) { throw "objdump failed for $current" }
        foreach ($dll in (Get-PEImportedDllNames -ObjdumpLines $lines)) {
            $dllUpper = $dll.ToUpperInvariant()
            if ($dllUpper.StartsWith("API-MS-WIN-") -or
                $dllUpper.StartsWith("EXT-MS-WIN-") -or
                $systemDllNames -contains $dllUpper) { continue }
            $source = Join-Path $bin $dll
            $dest = Join-Path $outputPath $dll
            if (Test-Path -LiteralPath $source) {
                if (-not (Test-Path -LiteralPath $dest)) {
                    Copy-Item -LiteralPath $source -Destination $dest
                    Write-BuildLog "Bundled runtime DLL: $dll"
                }
                $pending.Add($dest)
            } elseif (Test-Path -LiteralPath $dest) {
                $pending.Add($dest)
            } else {
                Write-BuildLog "Runtime dependency not found in UCRT64 bin: $dll"
            }
        }
    }
} finally {
    Pop-Location
    if ($stagedRomPath -and (Test-Path -LiteralPath $stagedRomPath)) {
        Remove-Item -LiteralPath $stagedRomPath -Force -ErrorAction SilentlyContinue
    }
}

Write-BuildLog("@@NSMB_PROGRESS|100|Build complete")
Write-BuildLog("BUILD COMPLETE: $outputPath")
Write-Host ""; Write-Host "BUILD COMPLETE: $outputPath" -ForegroundColor Green
Write-Host "The output folder includes your ROM copy; do not redistribute it."
if (-not $NoLaunch) { Start-Process -FilePath (Join-Path $outputPath "New Super Mario Bros DS Decomp.exe") -WorkingDirectory $outputPath }
