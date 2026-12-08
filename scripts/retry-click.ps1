# Presses the detail page's 重试 control with real mouse input, after taking the
# foreground the one way Windows allows a background process to take it
# (AttachThreadInput to the thread that owns it). It is how the retry was shown to
# work end to end: the failure, the click, and the page that comes back.
#
#   powershell -NoProfile -ExecutionPolicy Bypass -File scripts/retry-click.ps1 `
#     -Target uicheck -ClientX 438 -ClientY 453
#
# The coordinates are the button's place in the client area of the window the
# probe opened; change them when the layout moves. Needs a real desktop.
param([string]$Target = "uicheck", [int]$ClientX = 438, [int]$ClientY = 453)
Add-Type @"
using System;using System.Runtime.InteropServices;
public class R3 {
  [StructLayout(LayoutKind.Sequential)] public struct POINT { public int X, Y; }
  [StructLayout(LayoutKind.Sequential)] public struct MOUSEINPUT { public int dx,dy; public uint mouseData,dwFlags,time; public IntPtr extra; }
  [StructLayout(LayoutKind.Sequential)] public struct KEYBDINPUT { public ushort wVk,wScan; public uint dwFlags,time; public IntPtr extra; }
  [StructLayout(LayoutKind.Explicit)] public struct U { [FieldOffset(0)] public MOUSEINPUT mi; [FieldOffset(0)] public KEYBDINPUT ki; }
  [StructLayout(LayoutKind.Sequential)] public struct INPUT { public uint type; public U u; }
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
  [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
  [DllImport("kernel32.dll")] public static extern uint GetCurrentThreadId();
  [DllImport("user32.dll")] public static extern bool AttachThreadInput(uint a, uint b, bool attach);
  [DllImport("user32.dll")] public static extern bool ClientToScreen(IntPtr h, ref POINT p);
  [DllImport("user32.dll")] public static extern uint SendInput(uint n, INPUT[] a, int s);
  [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
  public static bool TakeForeground(IntPtr h) {
    uint pid; uint other = GetWindowThreadProcessId(GetForegroundWindow(), out pid);
    uint me = GetCurrentThreadId();
    AttachThreadInput(me, other, true);
    bool ok = SetForegroundWindow(h);
    AttachThreadInput(me, other, false);
    return ok && GetForegroundWindow() == h;
  }
  public static void ClickClient(IntPtr h, int x, int y) {
    var p = new POINT(); p.X = x; p.Y = y;
    ClientToScreen(h, ref p);
    SetCursorPos(p.X, p.Y);
    System.Threading.Thread.Sleep(250);
    var i = new INPUT[1]; i[0].type = 0; i[0].u.mi.dwFlags = 2;
    SendInput(1, i, Marshal.SizeOf(typeof(INPUT)));
    System.Threading.Thread.Sleep(150);
    i[0].u.mi.dwFlags = 4;
    SendInput(1, i, Marshal.SizeOf(typeof(INPUT)));
    System.Threading.Thread.Sleep(400);
  }
}
"@
$p = Get-Process -Name $Target | Where-Object {$_.MainWindowHandle -ne 0} | Select-Object -First 1
$h = $p.MainWindowHandle
"foreground taken: $([R3]::TakeForeground($h))"
[R3]::ClickClient($h, $ClientX, $ClientY)
"clicked ($ClientX,$ClientY) with real mouse input after AttachThreadInput"
