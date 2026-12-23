# Takes rolly off Windows: removes the program that install.ps1 put in .rolly\bin in your user
# folder. It never removes your contacts, photos, backups or settings, and it does not edit PATH.
#
#   irm https://raw.githubusercontent.com/agentic-incubator/rolly/main/uninstall.ps1 | iex
#
# Everything is inside one block, so a download cut short runs nothing. It stops with "throw", never
# "exit", which would close the window of someone who piped it to iex.

& {
    $ErrorActionPreference = 'Stop'

    $userFolder = $env:USERPROFILE
    if (-not $userFolder) { $userFolder = $HOME }
    $root = Join-Path $userFolder '.rolly'
    $bin = Join-Path $root 'bin'
    $program = Join-Path $bin 'rolly.exe'

    if (Test-Path -LiteralPath $program) {
        try { Remove-Item -LiteralPath $program -Force }
        catch { throw "rolly uninstall: could not remove $program. If rolly is running, close it and try again. $_" }
        # Only if nothing else is in it.
        if (-not (Get-ChildItem -LiteralPath $bin -Force)) { Remove-Item -LiteralPath $bin }
        Write-Host "Removed $program"
    }
    else {
        Write-Host "There is no rolly program in $bin, so nothing was removed."
    }

    if (Test-Path -LiteralPath $root) {
        Write-Host ''
        Write-Host "Your contacts, backups and settings were left where they are, in $root"
        Write-Host 'Delete that folder yourself only if you want them gone for good.'
    }
    Write-Host ''
    Write-Host 'If you added them, also remove:'
    Write-Host "  - $bin from your PATH (search Windows for ""environment variables"")"
    Write-Host '  - rolly from the settings of any AI agent you connected'
}
