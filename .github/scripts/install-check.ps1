# The Windows half of the install check: see install-check.sh. It refuses to run where .rolly already
# exists in the user folder. $env:WANT is the version; $env:SCRIPTS is for trying the check.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

if (-not $env:WANT) { throw 'install check: set WANT to the version that should be installed.' }
$scripts = $env:SCRIPTS
if (-not $scripts) { $scripts = 'https://raw.githubusercontent.com/agentic-incubator/rolly/main' }
$userFolder = $env:USERPROFILE
if (-not $userFolder) { $userFolder = $HOME }
$root = Join-Path $userFolder '.rolly'
if (Test-Path -LiteralPath $root) { throw "install check: $root already exists. Run this only on a throwaway machine." }

$work = Join-Path ([IO.Path]::GetTempPath()) ('rolly-check-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
Set-Location $work

# Invoke-Rolly runs the program and stops the check if it fails.
function Invoke-Rolly {
    & $script:rolly @args
    if ($LASTEXITCODE -ne 0) { throw "install check: rolly $($args[0]) failed." }
}

Invoke-RestMethod -UseBasicParsing "$scripts/install.ps1" | Invoke-Expression
$rolly = Join-Path (Join-Path $root 'bin') 'rolly.exe'
if (-not (Test-Path -LiteralPath $rolly)) { throw "install check: the install line did not put rolly in $root." }

$got = Invoke-Rolly version
if (-not "$got".StartsWith("rolly $($env:WANT) ")) { throw "install check: wanted version $($env:WANT), got: $got" }
Write-Host $got

Invoke-Rolly init
Invoke-Rolly doctor
Invoke-Rolly demo (Join-Path $work 'practice') | Out-Null

# The log holds a sign-in link, so it is never printed.
$server = Start-Process -FilePath $rolly -PassThru `
    -ArgumentList 'serve', '--data-dir', "`"$(Join-Path $work 'practice')`"", '--port', '7792' `
    -RedirectStandardOutput (Join-Path $work 'serve.log') -RedirectStandardError (Join-Path $work 'serve.err')
try {
    $code = 0
    foreach ($try in 1..10) {
        try { $code = (Invoke-WebRequest -UseBasicParsing 'http://127.0.0.1:7792/').StatusCode; break }
        catch { Start-Sleep -Seconds 1 }
    }
    if ($code -ne 200) { throw 'install check: rolly serve did not answer.' }
    Write-Host 'rolly serve answered.'
}
finally {
    Stop-Process -Id $server.Id -Force -ErrorAction SilentlyContinue
    $server.WaitForExit()
}

Invoke-RestMethod -UseBasicParsing "$scripts/uninstall.ps1" | Invoke-Expression
if (Test-Path -LiteralPath $rolly) { throw 'install check: the uninstall line left the program behind.' }
if (-not (Get-ChildItem -LiteralPath (Join-Path $root 'data/contacts'))) { throw 'install check: the uninstall line removed the contacts.' }
Write-Host 'Install check passed.'
