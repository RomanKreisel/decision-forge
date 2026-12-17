param(
  [Parameter(Mandatory = $true)][string]$InstallerPath,
  [Parameter(Mandatory = $true)][string]$Version
)

$ErrorActionPreference = 'Stop'

$installer = (Resolve-Path -LiteralPath $InstallerPath).Path
$appDir = Join-Path $env:LOCALAPPDATA 'Programs\DecisionForge'
$launcher = Join-Path $appDir 'DecisionForge.exe'
$dfcli = Join-Path $appDir 'dfcli.exe'
$startMenuShortcut = Join-Path $env:APPDATA 'Microsoft\Windows\Start Menu\Programs\DecisionForge\DecisionForge.lnk'
$uninstallKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall'

function Get-DfcliUninstallEntry {
  Get-ChildItem -LiteralPath $uninstallKey -ErrorAction SilentlyContinue |
    ForEach-Object { Get-ItemProperty -LiteralPath $_.PSPath -ErrorAction SilentlyContinue } |
    Where-Object { $_.DisplayName -eq 'DecisionForge' } |
    Select-Object -First 1
}

function Get-UserPathEntries {
  $value = [Environment]::GetEnvironmentVariable('Path', 'User')
  if ([string]::IsNullOrWhiteSpace($value)) {
    return @()
  }
  return @(
    $value -split ';' |
      Where-Object { $_.Trim() -ne '' } |
      ForEach-Object { $_.Trim().Trim('"').TrimEnd('\') }
  )
}

function Test-UserPathContains([string]$Directory) {
  $needle = $Directory.TrimEnd('\')
  return @(Get-UserPathEntries | Where-Object { $_ -ieq $needle }).Count -gt 0
}

function Wait-For([scriptblock]$Condition, [string]$Description, [int]$TimeoutSeconds = 30) {
  $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
  while ((Get-Date) -lt $deadline) {
    if (& $Condition) {
      return
    }
    Start-Sleep -Milliseconds 250
  }
  throw "Timed out waiting for $Description"
}

function Invoke-Uninstaller {
  $uninstaller = Join-Path $appDir 'unins000.exe'
  if (-not (Test-Path -LiteralPath $uninstaller)) {
    return
  }
  $process = Start-Process -FilePath $uninstaller `
    -ArgumentList @('/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART') -Wait -PassThru
  if ($process.ExitCode -ne 0) {
    throw "Uninstaller exited with code $($process.ExitCode)"
  }
  Wait-For {
    -not (Test-Path -LiteralPath $appDir) -and -not (Test-Path -LiteralPath $startMenuShortcut)
  } 'uninstall cleanup' 30
}

if (Test-Path -LiteralPath $appDir) {
  throw "Refusing to run: $appDir already exists. Uninstall DecisionForge first."
}
if (Test-Path -LiteralPath $startMenuShortcut) {
  throw "Refusing to run: $startMenuShortcut already exists. Uninstall DecisionForge first."
}
if (Get-DfcliUninstallEntry) {
  throw 'Refusing to run: DecisionForge is already registered as installed.'
}

try {
  Write-Host "Installing $installer ..."
  $install = Start-Process -FilePath $installer `
    -ArgumentList @('/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART') -Wait -PassThru
  if ($install.ExitCode -ne 0) {
    throw "Installer exited with code $($install.ExitCode)"
  }

  foreach ($path in @($launcher, $dfcli, $startMenuShortcut)) {
    if (-not (Test-Path -LiteralPath $path)) {
      throw "Expected installed file or shortcut is missing: $path"
    }
  }

  $shortcut = (New-Object -ComObject WScript.Shell).CreateShortcut($startMenuShortcut)
  if ($shortcut.TargetPath -ine $launcher) {
    throw "Start Menu shortcut targets '$($shortcut.TargetPath)', expected '$launcher'"
  }

  $entry = Get-DfcliUninstallEntry
  if (-not $entry) {
    throw 'The DecisionForge uninstall entry was not registered in HKCU.'
  }
  if ($entry.DisplayVersion -ne $Version) {
    throw "Uninstall entry DisplayVersion is '$($entry.DisplayVersion)', expected '$Version'"
  }
  if ($entry.Publisher -ne 'Roman Kreisel') {
    throw "Uninstall entry Publisher is '$($entry.Publisher)', expected 'Roman Kreisel'"
  }

  if (-not (Test-UserPathContains $appDir)) {
    throw "The user PATH does not contain '$appDir' after install."
  }

  $versionOutput = & $dfcli --version 2>&1 | Out-String
  if ($LASTEXITCODE -ne 0) {
    throw "dfcli --version exited with code $LASTEXITCODE"
  }
  if ($versionOutput -notmatch [regex]::Escape("dfcli version $Version")) {
    throw "dfcli --version reported '$($versionOutput.Trim())', expected version $Version"
  }

  Write-Host 'Uninstalling ...'
  Invoke-Uninstaller

  if (Test-Path -LiteralPath $appDir) {
    throw "Install directory still exists after uninstall: $appDir"
  }
  if (Test-Path -LiteralPath $startMenuShortcut) {
    throw "Start Menu shortcut still exists after uninstall: $startMenuShortcut"
  }
  if (Get-DfcliUninstallEntry) {
    throw 'The uninstall entry still exists after uninstall.'
  }
  if (Test-UserPathContains $appDir) {
    throw "The user PATH still contains '$appDir' after uninstall."
  }

  Write-Host "Installer smoke passed for version $Version"
}
finally {
  if (Test-Path -LiteralPath (Join-Path $appDir 'unins000.exe')) {
    try {
      $cleanup = Start-Process -FilePath (Join-Path $appDir 'unins000.exe') `
        -ArgumentList @('/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART') -Wait -PassThru
      if ($cleanup.ExitCode -ne 0) {
        Write-Warning "Cleanup uninstall exited with code $($cleanup.ExitCode)"
      }
    }
    catch {
      Write-Warning "Cleanup uninstall failed: $($_.Exception.Message)"
    }
  }
}
