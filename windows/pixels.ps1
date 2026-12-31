$pixels = Add-Type -PassThru -Name Pixels -Namespace Niwa -MemberDefinition @'
[DllImport("user32.dll")] public static extern IntPtr SetThreadDpiAwarenessContext(IntPtr kind);
[DllImport("user32.dll")] public static extern IntPtr MonitorFromPoint(long point, int nearest);
[DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
[DllImport("user32.dll")] public static extern bool SystemParametersInfoW(int action, int size, int[] value, int save);
[DllImport("shcore.dll")] public static extern int GetDpiForMonitor(IntPtr monitor, int kind, out int x, out int y);
'@
[void]$pixels::SetThreadDpiAwarenessContext([IntPtr](-4))
