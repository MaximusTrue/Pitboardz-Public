# Run once from PowerShell after installing Go and MSYS2.
[CmdletBinding()]
param(
    [string]$MsysRoot = 'C:\msys64',
    [string]$GoBin = 'C:\Program Files\Go\bin'
)

$ErrorActionPreference = 'Stop'
$bashPath = Join-Path $MsysRoot 'usr\bin\bash.exe'
if (-not (Test-Path -LiteralPath $bashPath)) {
    throw "Install MSYS2 first (https://www.msys2.org/), or pass -MsysRoot with its installation directory."
}
if (-not (Test-Path -LiteralPath (Join-Path $GoBin 'go.exe'))) {
    throw "Install Go for Windows first (https://go.dev/dl/), or pass -GoBin with its bin directory."
}

& $bashPath -lc 'pacman -S --needed --noconfirm make coreutils sed mingw-w64-ucrt-x86_64-gcc mingw-w64-ucrt-x86_64-binutils'
if ($LASTEXITCODE -ne 0) {
    throw 'MSYS2 package installation failed; PATH has not been changed.'
}

$toolPaths = @($GoBin, (Join-Path $MsysRoot 'ucrt64\bin'), (Join-Path $MsysRoot 'usr\bin'))
foreach ($toolPath in $toolPaths) {
    if ($toolPath.Contains(';')) {
        throw "Tool installation paths cannot contain semicolons: $toolPath"
    }
}

# Preserve existing user entries and avoid duplicates when the script is rerun.
# Do not copy the combined process/system PATH into the user's persistent PATH.
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
$userEntries = @($userPath -split ';' | Where-Object { $_ -and $_ -notin $toolPaths })
[Environment]::SetEnvironmentVariable('Path', (($toolPaths + $userEntries) -join ';'), 'User')
$processEntries = @($env:Path -split ';' | Where-Object { $_ -and $_ -notin $toolPaths })
$env:Path = ($toolPaths + $processEntries) -join ';'

foreach ($toolName in @('go', 'make', 'x86_64-w64-mingw32-gcc', 'x86_64-w64-mingw32-g++', 'windres')) {
    $toolCommand = Get-Command $toolName -CommandType Application -ErrorAction Stop
    Write-Host "$toolName -> $($toolCommand.Source)"
}
Write-Host 'Setup complete. You can run make dlo, make installer, go test ./..., and go vet ./... from PowerShell.'
Write-Host 'Restart already-open Windows Terminal/editor windows to pick up the saved PATH.'
