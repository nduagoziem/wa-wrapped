# Installer for wa-wrapped release binaries on Windows.
# Run it with PowerShell. Uses built-in Windows tools only.
$ErrorActionPreference = "Stop"

# Settings. Override them with environment variables.
$repo = if ($env:WA_WRAPPED_REPO) { $env:WA_WRAPPED_REPO } else { "nduagoziem/wa-wrapped" }
$version = $env:WA_WRAPPED_VERSION
$installDir = $env:WA_WRAPPED_INSTALL_DIR
$binaryName = "wa-wrapped.exe"

# Print an error and stop.
function Fail([string]$Message) {
    Write-Error "wa-wrapped installer: $Message"
    exit 1
}

# Map the CPU type to a GoReleaser name.
$cpu = $env:PROCESSOR_ARCHITECTURE
if ($env:PROCESSOR_ARCHITEW6432) { $cpu = $env:PROCESSOR_ARCHITEW6432 }
switch ($cpu) {
    "AMD64" { $arch = "amd64" }
    "x86"   { $arch = "amd64" }
    "ARM64" { $arch = "arm64" }
    default { Fail "unsupported architecture: $cpu" }
}

# Allow old PowerShell versions to use TLS 1.2 for GitHub downloads.
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

# Find the latest release tag when no version is set.
if (-not $version) {
    $api = "https://api.github.com/repos/$repo/releases/latest"
    try {
        $release = Invoke-RestMethod -Uri $api -UseBasicParsing -Headers @{ "User-Agent" = "wa-wrapped-installer" }
        $version = $release.tag_name
    } catch {
        Fail "could not find the latest release: $($_.Exception.Message)"
    }
}

# The version must be a semantic version tag, for example v0.1.0.
if ($version -notmatch '^v[0-9]+\.[0-9]+\.[0-9]+') {
    Fail "invalid version: $version. Expected a tag like v0.1.0"
}

$versionNumber = $version.Substring(1)
$archiveName = "${binaryName}_${versionNumber}_windows_${arch}.zip"
$baseUrl = "https://github.com/$repo/releases/download/$version"
$archiveUrl = "$baseUrl/$archiveName"
$checksumsUrl = "$baseUrl/checksums.txt"

# Choose where to put the binary.
if (-not $installDir) {
    if ($env:LOCALAPPDATA) {
        $installDir = Join-Path $env:LOCALAPPDATA "Programs\wa-wrapped\bin"
    } elseif ($env:USERPROFILE) {
        $installDir = Join-Path $env:USERPROFILE "bin"
    } else {
        Fail "LOCALAPPDATA and USERPROFILE are not set; set WA_WRAPPED_INSTALL_DIR to choose an install directory"
    }
}

# Create the install folder if it does not exist.
try {
    New-Item -ItemType Directory -Path $installDir -Force | Out-Null
} catch {
    Fail "could not create install directory: $installDir"
}

# Use a temporary folder and remove it on exit.
$tmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("wa-wrapped-" + [Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $tmpDir | Out-Null
try {
    $archivePath = Join-Path $tmpDir $archiveName
    $checksumsPath = Join-Path $tmpDir "checksums.txt"

    # Download the archive and the checksum list.
    Write-Host "Downloading WA-Wrapped $version for windows/$arch..."
    try {
        Invoke-WebRequest -Uri $archiveUrl -OutFile $archivePath -UseBasicParsing
        Invoke-WebRequest -Uri $checksumsUrl -OutFile $checksumsPath -UseBasicParsing
    } catch {
        Fail "download failed: $($_.Exception.Message)"
    }

    # Find the expected hash for this archive in checksums.txt.
    $expectedHash = $null
    foreach ($line in Get-Content $checksumsPath) {
        $parts = $line -split '\s+'
        if ($parts.Count -ge 2 -and $parts[1] -eq $archiveName) {
            $expectedHash = $parts[0].ToLower()
            break
        }
    }
    if (-not $expectedHash) { Fail "no checksum found for $archiveName" }

    # Compute the hash of the downloaded archive.
    $actualHash = (Get-FileHash -Path $archivePath -Algorithm SHA256).Hash.ToLower()
    if ($actualHash -ne $expectedHash) { Fail "checksum mismatch for $archiveName" }

    # Extract the archive and check that the binary is inside.
    Expand-Archive -Path $archivePath -DestinationPath $tmpDir -Force
    $binaryPath = Join-Path $tmpDir $binaryName
    if (-not (Test-Path $binaryPath)) { Fail "archive did not contain $binaryName" }

    # Install the binary.
    $target = Join-Path $installDir $binaryName
    Copy-Item -Path $binaryPath -Destination $target -Force

    Write-Host "Installed $binaryName to $target"

    # Tell the user how to run it if the folder is not in PATH.
    $pathEntries = ($env:PATH -split ';') | ForEach-Object { $_.TrimEnd('\') }
    if ($pathEntries -notcontains $installDir.TrimEnd('\')) {
        Write-Host "Add $installDir to your PATH to run wa-wrapped from any folder."
    }

    Write-Host "Run 'wa-wrapped' and open http://localhost:8080."
} finally {
    # Always remove the temporary folder.
    Remove-Item -Path $tmpDir -Recurse -Force -ErrorAction SilentlyContinue
}
