$ProgressPreference = $WarningPreference = 'SilentlyContinue'
$ErrorActionPreference = 'Stop'
$off = 'Get-ScheduledTask | Where-Object TaskName -notlike niwa-* | Disable-ScheduledTask -ErrorAction SilentlyContinue'
Register-ScheduledTask niwa-quiet -User SYSTEM -RunLevel Highest -Force -Action (New-ScheduledTaskAction -Execute powershell.exe -Argument "-NoProfile -Command $off") | Out-Null
Start-ScheduledTask niwa-quiet
do { Start-Sleep 1 } while ((Get-ScheduledTask niwa-quiet).State -ne 'Ready')
Unregister-ScheduledTask niwa-quiet -Confirm:$false
# Windows starts its update service again after a while. With the policy it does nothing then.
$policy = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU'
New-Item -Force $policy | Out-Null
Set-ItemProperty $policy NoAutoUpdate 1
foreach ($name in 'UsoSvc', 'wuauserv', 'edgeupdate', 'edgeupdatem') {
  Set-Service $name -StartupType Disabled
  Stop-Service $name -Force -ErrorAction SilentlyContinue
}
Get-Process MicrosoftEdgeUpdate, MoUsoCoreWorker -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Set-MpPreference -ScanScheduleDay Never -RemediationScheduleDay Never -SignatureScheduleDay Never -SignatureUpdateInterval 0 -SignatureUpdateCatchupInterval 0 -DisableCatchupQuickScan $true -DisableCatchupFullScan $true
# Defender would get its newest version from the internet, seven minutes after each reset, and
# start again. It now looks only in shared folders, and there is none.
Set-MpPreference -SignatureFallbackOrder FileShares
# Defender holds a new program for up to 18 seconds, until a server of Microsoft answers. After
# a reset, each program is new again.
Set-MpPreference -MAPSReporting Disabled -SubmitSamplesConsent NeverSend -DisableBlockAtFirstSeen $true
# OneDrive and the tips of Windows open over the program of a check, and take its focus.
Get-Process OneDrive, OneDrive.Sync.Service -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Remove-ItemProperty HKCU:\Software\Microsoft\Windows\CurrentVersion\Run OneDrive -ErrorAction SilentlyContinue
$policy = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\OneDrive'
New-Item -Force $policy | Out-Null
Set-ItemProperty $policy DisableFileSyncNGSC 1
$tips = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager'
foreach ($name in 'SoftLandingEnabled', 'SystemPaneSuggestionsEnabled', 'SilentInstalledAppsEnabled', 'SubscribedContent-338389Enabled') { Set-ItemProperty $tips $name 0 }
$setup = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\UserProfileEngagement'
if (!(Test-Path $setup)) { New-Item $setup | Out-Null }
Set-ItemProperty $setup ScoobeSystemSettingEnabled 0
$quiet = 0
foreach ($i in 1..60) {
  Start-Sleep 2
  $busy = (Get-CimInstance Win32_PerfFormattedData_PerfOS_Processor -Filter "Name='_Total'").PercentProcessorTime
  if ($busy -lt 10) { $quiet++ } else { $quiet = 0 }
  if ($quiet -ge 3) { break }
}
# A reset loads all memory that is not zero. This empties the cache for files, and Windows
# then writes zeros over the free memory.
$system = Add-Type -PassThru -Name Memory -Namespace Niwa -MemberDefinition @'
[DllImport("ntdll.dll")] public static extern int NtSetSystemInformation(int kind, ref int command, int size);
[DllImport("ntdll.dll")] public static extern int RtlAdjustPrivilege(int privilege, bool on, bool thread, out bool was);
'@
$was = $false
[void]$system::RtlAdjustPrivilege(13, $true, $false, [ref]$was) # SeProfileSingleProcessPrivilege
foreach ($command in 3, 4) { # write what changed to the disk, then empty the cache
  $result = $system::NtSetSystemInformation(80, [ref]$command, 4)
  if ($result) { throw "Windows does not empty its cache: $result" }
}
Start-Sleep 15
exit 0
