$ProgressPreference = 'SilentlyContinue'
$ErrorActionPreference = 'Stop'
foreach ($card in Get-PnpDevice -Class Display -Status OK) {
  $key = (Get-PnpDeviceProperty -InstanceId $card.InstanceId -KeyName DEVPKEY_Device_Driver).Data
  Set-ItemProperty "HKLM:\SYSTEM\CurrentControlSet\Control\Class\$key" HWCursor 1
  pnputil /restart-device $card.InstanceId | Out-Null
  if ($LASTEXITCODE) { throw "the graphics card did not restart: $LASTEXITCODE" }
}
Start-Sleep 3
