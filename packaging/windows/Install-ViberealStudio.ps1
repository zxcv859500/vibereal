Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$powershellExecutable = switch ($PSVersionTable.PSEdition) {
    'Core' { Join-Path $PSHOME 'pwsh.exe' }
    'Desktop' { Join-Path $PSHOME 'powershell.exe' }
    default { throw 'Vibereal Studio installer requires Windows PowerShell or PowerShell 7.' }
}
if (-not (Test-Path -LiteralPath $powershellExecutable -PathType Leaf)) {
    throw 'The active PowerShell executable could not be found for the uninstall command.'
}

$programsRoot = [IO.Path]::GetFullPath((Join-Path $env:LOCALAPPDATA 'Programs'))
$installRoot = [IO.Path]::GetFullPath((Join-Path $programsRoot 'Vibereal Studio'))
$sourceExe = Join-Path $PSScriptRoot 'Vibereal Studio.exe'
$targetExe = Join-Path $installRoot 'Vibereal Studio.exe'
$installScript = Join-Path $PSScriptRoot 'Install-ViberealStudio.ps1'
$uninstallScript = Join-Path $PSScriptRoot 'Uninstall-ViberealStudio.ps1'
$progId = 'ViberealStudio.Project'

if (-not (Test-Path -LiteralPath $sourceExe -PathType Leaf)) {
    throw 'Vibereal Studio.exe is missing. Extract the complete Windows installer archive first.'
}
if (-not $installRoot.StartsWith($programsRoot + [IO.Path]::DirectorySeparatorChar, [StringComparison]::OrdinalIgnoreCase)) {
    throw 'The install location must stay inside the current user Programs folder.'
}
if (Test-Path -LiteralPath $installRoot) {
    $existing = Get-Item -LiteralPath $installRoot -Force
    if (($existing.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) {
        throw 'The install location cannot be a symbolic link or junction.'
    }
}

New-Item -ItemType Directory -Path $installRoot -Force | Out-Null
$stagedExe = Join-Path $installRoot '.Vibereal Studio.exe.new'
try {
    Copy-Item -LiteralPath $sourceExe -Destination $stagedExe -Force
    Move-Item -LiteralPath $stagedExe -Destination $targetExe -Force
    $installedInstallScript = Join-Path $installRoot 'Install-ViberealStudio.ps1'
    $installedUninstallScript = Join-Path $installRoot 'Uninstall-ViberealStudio.ps1'
    if (-not [IO.Path]::GetFullPath($installScript).Equals([IO.Path]::GetFullPath($installedInstallScript), [StringComparison]::OrdinalIgnoreCase)) {
        Copy-Item -LiteralPath $installScript -Destination $installedInstallScript -Force
    }
    if (-not [IO.Path]::GetFullPath($uninstallScript).Equals([IO.Path]::GetFullPath($installedUninstallScript), [StringComparison]::OrdinalIgnoreCase)) {
        Copy-Item -LiteralPath $uninstallScript -Destination $installedUninstallScript -Force
    }
} finally {
    Remove-Item -LiteralPath $stagedExe -Force -ErrorAction SilentlyContinue
}

$classes = 'HKCU:\Software\Classes'
$progKey = Join-Path $classes $progId
$openCommand = '"{0}" --open-project "%1"' -f $targetExe
New-Item -Path (Join-Path $classes '.vibereal\OpenWithProgids') -Force | Out-Null
New-ItemProperty -Path (Join-Path $classes '.vibereal\OpenWithProgids') -Name $progId -Value '' -PropertyType String -Force | Out-Null
New-Item -Path (Join-Path $progKey 'DefaultIcon') -Force | Out-Null
New-ItemProperty -Path $progKey -Name '(default)' -Value 'Vibereal Studio Project' -PropertyType String -Force | Out-Null
New-ItemProperty -Path (Join-Path $progKey 'DefaultIcon') -Name '(default)' -Value ('"{0}",0' -f $targetExe) -PropertyType String -Force | Out-Null
$commandKey = Join-Path $progKey 'shell\open\command'
New-Item -Path $commandKey -Force | Out-Null
New-ItemProperty -Path $commandKey -Name '(default)' -Value $openCommand -PropertyType String -Force | Out-Null

$supportedTypes = Join-Path $classes 'Applications\Vibereal Studio.exe\SupportedTypes'
New-Item -Path $supportedTypes -Force | Out-Null
New-ItemProperty -Path $supportedTypes -Name '.vibereal' -Value '' -PropertyType String -Force | Out-Null

$startMenu = Join-Path ([Environment]::GetFolderPath('Programs')) 'Vibereal Studio'
New-Item -ItemType Directory -Path $startMenu -Force | Out-Null
$shortcutPath = Join-Path $startMenu 'Vibereal Studio.lnk'
$shell = New-Object -ComObject WScript.Shell
$shortcut = $shell.CreateShortcut($shortcutPath)
$shortcut.TargetPath = $targetExe
$shortcut.WorkingDirectory = $installRoot
$shortcut.IconLocation = "$targetExe,0"
$shortcut.Save()

$uninstallKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\ViberealStudio'
New-Item -Path $uninstallKey -Force | Out-Null
New-ItemProperty -Path $uninstallKey -Name 'DisplayName' -Value 'Vibereal Studio' -PropertyType String -Force | Out-Null
$displayVersion = [Diagnostics.FileVersionInfo]::GetVersionInfo($targetExe).ProductVersion
if ([string]::IsNullOrWhiteSpace($displayVersion)) { $displayVersion = 'Unknown' }
New-ItemProperty -Path $uninstallKey -Name 'DisplayVersion' -Value $displayVersion -PropertyType String -Force | Out-Null
New-ItemProperty -Path $uninstallKey -Name 'InstallLocation' -Value $installRoot -PropertyType String -Force | Out-Null
$uninstallCommand = '"{0}" -NoProfile -ExecutionPolicy Bypass -File "{1}"' -f $powershellExecutable, (Join-Path $installRoot 'Uninstall-ViberealStudio.ps1')
New-ItemProperty -Path $uninstallKey -Name 'UninstallString' -Value $uninstallCommand -PropertyType String -Force | Out-Null
New-ItemProperty -Path $uninstallKey -Name 'NoModify' -Value 1 -PropertyType DWord -Force | Out-Null
New-ItemProperty -Path $uninstallKey -Name 'NoRepair' -Value 1 -PropertyType DWord -Force | Out-Null

Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class ViberealShellRefresh {
    [DllImport("shell32.dll")]
    public static extern void SHChangeNotify(uint eventId, uint flags, IntPtr item1, IntPtr item2);
}
'@
[ViberealShellRefresh]::SHChangeNotify(0x08000000, 0, [IntPtr]::Zero, [IntPtr]::Zero)

Write-Host 'Vibereal Studio was installed for this Windows user.'
Write-Host 'The installer adds Vibereal projects to Open with; it does not change your default app.'
Write-Host 'To make it the default, choose Settings > Apps > Default apps > .vibereal.'
Start-Process -FilePath $targetExe
