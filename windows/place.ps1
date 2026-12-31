$ErrorActionPreference = 'Stop'
[void]$pixels::SystemParametersInfoW(4, 0, [int[]](0, 0, 0), 0) # SPI_SETMOUSE
$s = [System.Windows.Forms.Screen]::AllScreens | Where-Object { !$_.Primary }
if (!$s) { throw 'the second monitor is off' }
$x, $y = ($s.Bounds.X + $x), ($s.Bounds.Y + $y)
[void]$pixels::SetCursorPos($x, $y)
[void]$pixels::GetDpiForMonitor($pixels::MonitorFromPoint(([long]$y -shl 32) + $x, 2), 0, [ref]$x, [ref]$y)
$x / 96
