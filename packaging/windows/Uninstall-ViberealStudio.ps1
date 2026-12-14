param()
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$powershellExecutable = switch ($PSVersionTable.PSEdition) {
    'Core' { Join-Path $PSHOME 'pwsh.exe' }
    'Desktop' { Join-Path $PSHOME 'powershell.exe' }
    default { throw 'Vibereal Studio uninstaller requires Windows PowerShell or PowerShell 7.' }
}
if (-not (Test-Path -LiteralPath $powershellExecutable -PathType Leaf)) {
    throw 'The active PowerShell executable could not be found for the cleanup process.'
}

$installRoot = [IO.Path]::GetFullPath($PSScriptRoot)
$programsRoot = [IO.Path]::GetFullPath((Join-Path $env:LOCALAPPDATA 'Programs'))
$expectedRoot = [IO.Path]::GetFullPath((Join-Path $programsRoot 'Vibereal Studio'))
if (-not $installRoot.Equals($expectedRoot, [StringComparison]::OrdinalIgnoreCase)) {
    throw 'The uninstaller only removes the current-user Vibereal Studio installation.'
}
$targetExe = Join-Path $installRoot 'Vibereal Studio.exe'
$running = Get-Process -Name 'Vibereal Studio' -ErrorAction SilentlyContinue | Where-Object {
    try { $_.Path -and [IO.Path]::GetFullPath($_.Path).Equals($targetExe, [StringComparison]::OrdinalIgnoreCase) }
    catch { $false }
}
if ($running) {
    throw 'Close Vibereal Studio before uninstalling. Your open project has not been changed.'
}

$classes = 'HKCU:\Software\Classes'
$progId = 'ViberealStudio.Project'
$progKey = Join-Path $classes $progId
$commandKey = Join-Path $progKey 'shell\open\command'
$expectedCommand = '"{0}" --open-project "%1"' -f $targetExe
$registeredCommand = $null
if (Test-Path -LiteralPath $commandKey) {
    $commandValue = Get-ItemProperty -LiteralPath $commandKey -Name '(default)' -ErrorAction SilentlyContinue
    if ($commandValue) { $registeredCommand = $commandValue.'(default)' }
}
if ($registeredCommand -and $registeredCommand.Equals($expectedCommand, [StringComparison]::OrdinalIgnoreCase)) {
    Remove-Item -LiteralPath $progKey -Recurse -Force
}
$openWith = Join-Path $classes '.vibereal\OpenWithProgids'
Remove-ItemProperty -LiteralPath $openWith -Name $progId -ErrorAction SilentlyContinue
$supportedTypes = Join-Path $classes 'Applications\Vibereal Studio.exe\SupportedTypes'
Remove-ItemProperty -LiteralPath $supportedTypes -Name '.vibereal' -ErrorAction SilentlyContinue

$uninstallKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\ViberealStudio'
$registeredRoot = $null
if (Test-Path -LiteralPath $uninstallKey) {
    $uninstallValue = Get-ItemProperty -LiteralPath $uninstallKey -Name 'InstallLocation' -ErrorAction SilentlyContinue
    if ($uninstallValue) { $registeredRoot = $uninstallValue.InstallLocation }
}
if ($registeredRoot -and [IO.Path]::GetFullPath($registeredRoot).Equals($installRoot, [StringComparison]::OrdinalIgnoreCase)) {
    Remove-Item -LiteralPath $uninstallKey -Recurse -Force
}
$startMenu = Join-Path ([Environment]::GetFolderPath('Programs')) 'Vibereal Studio'
Remove-Item -LiteralPath (Join-Path $startMenu 'Vibereal Studio.lnk') -Force -ErrorAction SilentlyContinue
if ((Test-Path -LiteralPath $startMenu -PathType Container) -and -not (Get-ChildItem -LiteralPath $startMenu -Force | Select-Object -First 1)) {
    Remove-Item -LiteralPath $startMenu -Force
}

Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class ViberealShellRefresh {
    [DllImport("shell32.dll")]
    public static extern void SHChangeNotify(uint eventId, uint flags, IntPtr item1, IntPtr item2);
}
'@
[ViberealShellRefresh]::SHChangeNotify(0x08000000, 0, [IntPtr]::Zero, [IntPtr]::Zero)

$cleanupPath = Join-Path $env:TEMP ("ViberealStudio-uninstall-{0}.ps1" -f $PID)
$cleanup = @'
param([int]$WaitForProcess, [string]$InstallRoot)
while (Get-Process -Id $WaitForProcess -ErrorAction SilentlyContinue) { Start-Sleep -Milliseconds 250 }
foreach ($name in @('Vibereal Studio.exe', 'Install-ViberealStudio.ps1', 'Uninstall-ViberealStudio.ps1')) {
    Remove-Item -LiteralPath (Join-Path $InstallRoot $name) -Force -ErrorAction SilentlyContinue
}
if ((Test-Path -LiteralPath $InstallRoot -PathType Container) -and -not (Get-ChildItem -LiteralPath $InstallRoot -Force | Select-Object -First 1)) {
    Remove-Item -LiteralPath $InstallRoot -Force
}
Remove-Item -LiteralPath $PSCommandPath -Force -ErrorAction SilentlyContinue
'@
Set-Content -LiteralPath $cleanupPath -Value $cleanup -Encoding UTF8
Start-Process -FilePath $powershellExecutable -ArgumentList @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', "`"$cleanupPath`"", [string]$PID, "`"$installRoot`"") -WindowStyle Hidden

Write-Host 'Vibereal Studio and its project-file registration were removed.'
Write-Host 'Projects, user settings, save files and portable saves were preserved.'
