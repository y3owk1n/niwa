$x = $y = 0
[void]$pixels::GetDpiForMonitor($pixels::MonitorFromPoint(0, 1), 0, [ref]$x, [ref]$y)
[System.Windows.Forms.Screen]::AllScreens | Sort-Object Primary -Descending | ForEach-Object { $b = $_.Bounds; "$($b.X) $($b.Y) $($b.Width) $($b.Height) $($x / 96)" }
