$ErrorActionPreference = 'Stop'
Add-Type -TypeDefinition @'
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text;
public static class Niwa {
  [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
  struct Mode {
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 32)] public string device;
    public short spec, driver, size, extra;
    public int fields, x, y, orientation, output;
    public short color, duplex, resolution, option, collate;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 32)] public string form;
    public short pixels;
    public int bits, w, h, flags, hertz, icm, intent, media, dither, reserved1, reserved2, panningW, panningH;
  }
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern bool EnumDisplaySettingsW(string device, int n, ref Mode mode);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int ChangeDisplaySettingsExW(string device, ref Mode mode, IntPtr window, int flags, IntPtr param);
  [DllImport("user32.dll")] static extern int GetDisplayConfigBufferSizes(int flags, out int paths, out int modes);
  [DllImport("user32.dll")] static extern int QueryDisplayConfig(int flags, ref int paths, byte[] path, ref int modes, byte[] mode, IntPtr topology);
  [DllImport("user32.dll")] static extern int DisplayConfigGetDeviceInfo(byte[] packet);
  [DllImport("user32.dll")] static extern int DisplayConfigSetDeviceInfo(byte[] packet);

  static readonly int[] scales = { 100, 125, 150, 175, 200, 225, 250, 300, 350, 400, 450, 500 };

  static void Must(int code, string what) {
    if (code != 0) throw new Exception("Windows did not " + what + ": " + code);
  }

  static Mode Read(string device, int n) {
    var mode = new Mode();
    mode.size = (short)Marshal.SizeOf(typeof(Mode));
    if (!EnumDisplaySettingsW(device, n, ref mode)) mode.w = 0;
    return mode;
  }

  static void Resize(string device, int w, int h) {
    var mode = Read(device, -1);
    if (mode.w == w && mode.h == h) return;
    mode.w = w;
    mode.h = h;
    mode.fields = 0x180000;
    Must(ChangeDisplaySettingsExW(device, ref mode, IntPtr.Zero, 1, IntPtr.Zero), "take the size");
  }

  static byte[] Packet(int kind, int size, byte[] paths, int at) {
    var packet = new byte[size];
    BitConverter.GetBytes(kind).CopyTo(packet, 0);
    BitConverter.GetBytes(size).CopyTo(packet, 4);
    Array.Copy(paths, at, packet, 8, 12);
    return packet;
  }

  // Returns the scales that the monitor can have, or null when it took this one.
  static string Scale(string device, int percent) {
    int count, modes;
    Must(GetDisplayConfigBufferSizes(2, out count, out modes), "list its monitors");
    var paths = new byte[72 * count];
    Must(QueryDisplayConfig(2, ref count, paths, ref modes, new byte[64 * modes], IntPtr.Zero), "list its monitors");
    for (int at = 0; at < 72 * count; at += 72) {
      var name = Packet(1, 84, paths, at);
      Must(DisplayConfigGetDeviceInfo(name), "name a monitor");
      if (Encoding.Unicode.GetString(name, 20, 64).TrimEnd('\0') != device) continue;
      var get = Packet(-3, 32, paths, at);
      Must(DisplayConfigGetDeviceInfo(get), "tell the scale");
      int min = BitConverter.ToInt32(get, 20), max = BitConverter.ToInt32(get, 28);
      int want = Array.IndexOf(scales, percent) + min;
      if (want < min || want > max) {
        var can = new List<string>();
        for (int i = 0; i <= max - min && i < scales.Length; i++) can.Add((scales[i] / 100.0).ToString());
        return string.Join(" ", can);
      }
      var set = Packet(-4, 24, paths, at);
      BitConverter.GetBytes(want).CopyTo(set, 20);
      Must(DisplayConfigSetDeviceInfo(set), "take the scale");
      return null;
    }
    throw new Exception("Windows does not list " + device);
  }

  public static string Set(string device, int w, int h, int percent) {
    var sizes = new List<string>();
    for (int n = 0; ; n++) {
      var mode = Read(device, n);
      if (mode.w == 0) break;
      string size = mode.w + "x" + mode.h;
      if (!sizes.Contains(size)) sizes.Add(size);
    }
    if (!sizes.Contains(w + "x" + h)) return "Windows takes only these sizes: " + string.Join(" ", sizes);
    var old = Read(device, -1);
    Resize(device, w, h);
    string can = Scale(device, percent);
    if (can == null) return null;
    Resize(device, old.w, old.h);
    return "Windows takes only these scales at " + w + "x" + h + ": " + can;
  }
}
'@
$screens = @([System.Windows.Forms.Screen]::AllScreens | Sort-Object Primary -Descending)
if ($screens.Count -lt $monitor) { throw "monitor $monitor is off" }
[Niwa]::Set($screens[$monitor - 1].DeviceName, $w, $h, $percent)
