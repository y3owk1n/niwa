# Windows 11 for ARM. Needs the installer that NIWA_WINDOWS_ISO names.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

# Log in at every boot, and never sleep or lock. Lima saved the password.
$k = 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon'
Set-ItemProperty $k AutoAdminLogon '1'
Set-ItemProperty $k DefaultUserName 'lab'
Set-ItemProperty $k DefaultDomainName $env:COMPUTERNAME
Set-ItemProperty $k DefaultPassword (Get-Content C:\Users\lab\password.txt -Raw).Trim()
Remove-ItemProperty $k AutoLogonCount -ErrorAction SilentlyContinue
Set-LocalUser lab -PasswordNeverExpires $true
powercfg /change monitor-timeout-ac 0
powercfg /change standby-timeout-ac 0
powercfg /hibernate off

# niwa sets the clock in UTC. Updates would start again after every reset.
Set-TimeZone -Id UTC
Stop-Service wuauserv -Force
Set-Service wuauserv -StartupType Disabled

# sudo without a prompt, as on Linux.
Set-ItemProperty HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System ConsentPromptBehaviorAdmin 0
sudo config --enable normal | Out-Null

# What Lima's SSH server runs cannot open a window. This second one starts
# inside the desktop session, without administrator rights.
$d = 'C:\niwa'
$bin = "$env:ProgramFiles\OpenSSH"
New-Item -ItemType Directory -Force $d, C:\opt | Out-Null
icacls $d /inheritance:r /grant 'lab:(OI)(CI)F' 'SYSTEM:(OI)(CI)F' | Out-Null
Get-Content C:\ProgramData\ssh\administrators_authorized_keys | Set-Content -Encoding ascii $d\authorized_keys
cmd /c "`"$bin\ssh-keygen.exe`" -q -t ed25519 -N `"`" -f $d\host_key"
@'
Port 2222
ListenAddress 127.0.0.1
HostKey C:/niwa/host_key
AuthorizedKeysFile C:/niwa/authorized_keys
PidFile C:/niwa/sshd.pid
StrictModes no
PasswordAuthentication no
'@ | Set-Content -Encoding ascii $d\sshd_config
@'
@echo off
for /d %%d in (C:\opt\*) do call set "PATH=%%d;%%PATH%%"
'@ | Set-Content -Encoding ascii $d\env.cmd
$action = New-ScheduledTaskAction -Execute conhost.exe -Argument "--headless `"$bin\sshd.exe`" -f $d\sshd_config -E $d\sshd.log"
$trigger = New-ScheduledTaskTrigger -AtLogOn -User lab
$principal = New-ScheduledTaskPrincipal -UserId lab -LogonType Interactive -RunLevel Limited
$settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -ExecutionTimeLimit 0
Register-ScheduledTask niwa-session -Action $action -Trigger $trigger -Principal $principal -Settings $settings -Force | Out-Null
