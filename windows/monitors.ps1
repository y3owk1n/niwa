DisplaySwitch.exe $mode
foreach ($i in 1..100) {
  if ([System.Windows.Forms.SystemInformation]::MonitorCount -eq $count) { exit 0 }
  Start-Sleep -Milliseconds 100
}
[Console]::Error.WriteLine("the number of monitors did not change to $count")
exit 1
