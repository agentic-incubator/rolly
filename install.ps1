# Installs rolly on Windows: downloads a release, checks that it arrived intact and puts the program
# in .rolly\bin in your user folder. It does not touch your contacts or your PATH.
#
#   irm https://raw.githubusercontent.com/agentic-incubator/rolly/main/install.ps1 | iex
#
# $env:ROLLY_VERSION = '1.2.3' picks a release other than the newest. $env:ROLLY_DOWNLOAD_URL reads
# the releases from somewhere else, which the tests use.
#
# Everything is inside one block, so a download cut short runs nothing. It stops with "throw", never
# "exit", which would close the window of someone who piped it to iex.

& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'  # the progress bar makes Windows PowerShell very slow

    function Get-RollyFile($Url, $Path) {
        if ($Url -notmatch '^(https://|http://127\.0\.0\.1:)') { throw "rolly install: refusing to download from $Url" }
        Invoke-WebRequest -UseBasicParsing -Uri $Url -OutFile $Path
    }

    # Windows PowerShell does not always offer the TLS version GitHub needs.
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $cpu = $env:PROCESSOR_ARCHITEW6432
    if (-not $cpu) { $cpu = $env:PROCESSOR_ARCHITECTURE }
    if (-not $cpu) { $cpu = [string][System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture }
    switch ($cpu.ToUpperInvariant()) {
        { $_ -in 'AMD64', 'X64' } { $arch = 'amd64' }
        'ARM64' { $arch = 'arm64' }
        default { throw "rolly install: there is no download for this kind of processor ($cpu)." }
    }

    $userFolder = $env:USERPROFILE
    if (-not $userFolder) { $userFolder = $HOME }

    $base = $env:ROLLY_DOWNLOAD_URL
    if (-not $base) { $base = 'https://github.com/agentic-incubator/rolly/releases' }
    $version = "$env:ROLLY_VERSION" -replace '^v', ''

    $work = Join-Path ([IO.Path]::GetTempPath()) ('rolly-install-' + [Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $work | Out-Null
    try {
        $list = "$base/latest/download/checksums.txt"
        if ($version) { $list = "$base/download/v$version/checksums.txt" }
        $sums = Join-Path $work 'checksums.txt'
        try { Get-RollyFile $list $sums }
        catch { throw "rolly install: could not get the list of downloads from $list. Is there a release yet, and are you online? $_" }

        # The list names each file with its version, which says what the newest release is.
        $pattern = "^([0-9a-f]{64})  (rolly_([0-9A-Za-z.+-]+)_windows_$arch\.zip)$"
        $line = Get-Content $sums | Where-Object { $_ -match $pattern } | Select-Object -First 1
        if (-not $line) { throw "rolly install: this release has no download for Windows on $arch." }
        $null = $line -match $pattern
        $want, $file, $version = $Matches[1], $Matches[2], $Matches[3]

        Write-Host "Downloading rolly $version for Windows on $arch."
        $zip = Join-Path $work $file
        Get-RollyFile "$base/download/v$version/$file" $zip
        if ((Get-FileHash -Algorithm SHA256 $zip).Hash -ne $want) {
            throw 'rolly install: the download does not match its checksum, so it was not installed. Try again.'
        }

        $unpacked = Join-Path $work 'unpacked'
        Expand-Archive -Path $zip -DestinationPath $unpacked
        $program = Join-Path $unpacked 'rolly.exe'
        if (-not (Test-Path $program)) { throw "rolly install: $file does not hold the rolly program." }
        if ($env:OS -eq 'Windows_NT') {
            & $program version | Out-Null
            if ($LASTEXITCODE -ne 0) { throw 'rolly install: the downloaded program does not run on this computer.' }
        }

        $bin = Join-Path (Join-Path $userFolder '.rolly') 'bin'
        New-Item -ItemType Directory -Force -Path $bin | Out-Null
        $target = Join-Path $bin 'rolly.exe'
        try { Copy-Item -Force $program $target }
        catch { throw "rolly install: could not replace $target. If rolly is running, close it and try again. $_" }

        Write-Host "Installed $target"
        Write-Host ''
        if (($env:PATH -split [IO.Path]::PathSeparator) -contains $bin) {
            Write-Host 'Next: rolly init'
        }
        else {
            Write-Host 'To run rolly from any folder, run this line once, then open a new window:'
            Write-Host ''
            Write-Host "  [Environment]::SetEnvironmentVariable('Path', `"$bin;`" + [Environment]::GetEnvironmentVariable('Path', 'User'), 'User')"
            Write-Host ''
            Write-Host 'Or run it by its full name now:'
            Write-Host ''
            Write-Host "  & `"$target`" init"
        }
    }
    finally {
        Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
    }
}
