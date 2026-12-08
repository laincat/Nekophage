# Drives the app's own title bar with injected mouse and keyboard input, on
# Windows, and reports whether the window reacted the way a user expects:
# dragging moves it by the distance the mouse moved, double-clicking maximizes
# and restores, the three system buttons do what they say, the edges still
# resize, and typing reaches the content instead of being swallowed by the
# caption's drag region.
#
# This needs a real desktop session and real input: it moves the pointer and
# types. Run it against a window that is meant to be driven (cmd/uicheck with
# -hold), on a desktop at 100%; pass -Scale 1.25 or 1.5 for a scaled one, since
# the system buttons and the caption grow with the desktop's scale.
#
#   powershell -NoProfile -ExecutionPolicy Bypass -File scripts/windows-caption-check.ps1 \
#     -ProcessName uicheck -OutDir build/caption-check -Scale 1
#
# The window is left where the drag put it, except that it is closed at the end.

param(
  [string]$ProcessName = "uicheck",
  [string]$OutDir = "build/caption-check",
  # The window's title, when the process has more than one: "源管理", "阅读".
  [string]$WindowTitle = "",
  [double]$Scale = 1.0,
  [switch]$SkipClose
)

if ($env:OS -ne "Windows_NT") { Write-Error "this check drives Windows windows"; exit 2 }
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null


# Real input, not window calls: the pointer is placed with SetCursorPos, and
# the clicks and keys go through SendInput, which is what a mouse and a keyboard
# send. Nothing here calls SetWindowPos or posts a window message.
Add-Type @"
using System;
using System.Runtime.InteropServices;
public class Raw {
  [StructLayout(LayoutKind.Sequential)] public struct MOUSEINPUT { public int dx, dy; public uint mouseData, dwFlags, time; public IntPtr extra; }
  [StructLayout(LayoutKind.Sequential)] public struct KEYBDINPUT { public ushort wVk, wScan; public uint dwFlags, time; public IntPtr extra; }
  [StructLayout(LayoutKind.Explicit)] public struct INPUTUNION { [FieldOffset(0)] public MOUSEINPUT mi; [FieldOffset(0)] public KEYBDINPUT ki; }
  [StructLayout(LayoutKind.Sequential)] public struct INPUT { public uint type; public INPUTUNION u; }
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }

  [DllImport("user32.dll")] public static extern uint SendInput(uint n, INPUT[] inputs, int size);
  [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool IsIconic(IntPtr h);
  [DllImport("user32.dll")] public static extern bool IsZoomed(IntPtr h);
  [DllImport("user32.dll")] public static extern bool IsWindow(IntPtr h);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int c);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll")] public static extern bool EnumWindows(EnumProc f, IntPtr p);
  [DllImport("user32.dll")] public static extern int GetWindowText(IntPtr h, System.Text.StringBuilder s, int n);
  [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
  public delegate bool EnumProc(IntPtr h, IntPtr p);
  public static IntPtr Find(uint pid, string title) {
    IntPtr found = IntPtr.Zero;
    EnumWindows(delegate(IntPtr h, IntPtr p) {
      uint wpid; GetWindowThreadProcessId(h, out wpid);
      if (wpid != pid || !IsWindowVisible(h)) return true;
      var sb = new System.Text.StringBuilder(256);
      GetWindowText(h, sb, 256);
      if (sb.ToString() == title) { found = h; return false; }
      return true;
    }, IntPtr.Zero);
    return found;
  }

  public static void Down() { Btn(0x0002); }
  public static void Up() { Btn(0x0004); }
  static void Btn(uint flag) {
    var i = new INPUT[1];
    i[0].type = 0;
    i[0].u.mi.dwFlags = flag;
    SendInput(1, i, Marshal.SizeOf(typeof(INPUT)));
  }
  public static void DblClick() { Btn(0x0002); Btn(0x0004); Btn(0x0002); Btn(0x0004); }
  public static void Type(string s) {
    var list = new System.Collections.Generic.List<INPUT>();
    foreach (char c in s) {
      var down = new INPUT[1]; down[0].type = 1; down[0].u.ki.wScan = (ushort)c; down[0].u.ki.dwFlags = 0x0004;
      var up = new INPUT[1]; up[0].type = 1; up[0].u.ki.wScan = (ushort)c; up[0].u.ki.dwFlags = 0x0004 | 0x0002;
      list.Add(down[0]); list.Add(up[0]);
    }
    var arr = list.ToArray();
    if (arr.Length > 0) SendInput((uint)arr.Length, arr, Marshal.SizeOf(typeof(INPUT)));
  }
  public static void Key(ushort vk) {
    var d = new INPUT[1]; d[0].type = 1; d[0].u.ki.wVk = vk;
    var u = new INPUT[1]; u[0].type = 1; u[0].u.ki.wVk = vk; u[0].u.ki.dwFlags = 0x0002;
    SendInput(1, d, Marshal.SizeOf(typeof(INPUT)));
    SendInput(1, u, Marshal.SizeOf(typeof(INPUT)));
  }
  public static void Place(int x, int y) { SetCursorPos(x, y); }
}
"@

$script:failed = 0
function Check($name, $ok, $detail) {
  if ($ok) { "PASS  $name  $detail" } else { "FAIL  $name  $detail"; $script:failed++ }
}
function Rect($h) { $r = New-Object Raw+RECT; [void][Raw]::GetWindowRect($h, [ref]$r); $r }
function Settle { Start-Sleep -Milliseconds 260 }

$p = Get-Process -Name $ProcessName -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -ne 0 } | Select-Object -First 1
if (-not $p) { Write-Error "no window for process '$ProcessName'"; exit 2 }
$h = $p.MainWindowHandle
if ($WindowTitle -ne "") {
  $h = [Raw]::Find([uint32]$p.Id, $WindowTitle)
  if ($h -eq [IntPtr]::Zero) { Write-Error "no window titled '$WindowTitle' in process $($p.Id)"; exit 2 }
}
[void][Raw]::ShowWindow($h, 9)   # SW_RESTORE
# AppActivate is the one route Windows still allows from a background process;
# SetForegroundWindow alone is ignored unless the caller already has it.
try { $shell = New-Object -ComObject WScript.Shell; [void]$shell.AppActivate($p.Id) } catch { }
[void][Raw]::SetForegroundWindow($h)
Start-Sleep -Milliseconds 500
# Windows does not let a script take the foreground: it only honours a request
# from the window that already has it. Pressing and dragging only reaches this
# window if it is in front and focused, so the script says so instead of
# reporting the caption broken.
if ([Raw]::GetForegroundWindow() -ne $h) {
  Write-Error "the window must be in front and focused before this runs (foreground is $([Raw]::GetForegroundWindow())); click it once and run again"
  exit 3
}
Settle

$r0 = Rect $h
$scale = $Scale

# The caption's controls track the pointer before they answer a press, so a
# driver has to hover first and hold the button long enough to be a press and not
# only a message pair.
function ClickAt([int]$x, [int]$y) {
  [void][Raw]::Place($x, $y); Start-Sleep -Milliseconds 300
  [Raw]::Down(); Start-Sleep -Milliseconds 150
  [Raw]::Up(); Start-Sleep -Milliseconds 500
}

# 1. Drag: the caption moves the window, by the distance the pointer moved.
$fromX = [int]($r0.L + 200 * $scale); $fromY = [int]($r0.T + 19 * $scale)
$dx = [int](80 * $scale); $dy = [int](40 * $scale)
[void][Raw]::Place($fromX, $fromY); Start-Sleep -Milliseconds 300
[Raw]::Down(); Start-Sleep -Milliseconds 150
for ($i = 1; $i -le 8; $i++) {
  [void][Raw]::Place($fromX + [int]($dx * $i / 8), $fromY + [int]($dy * $i / 8)); Start-Sleep -Milliseconds 30
}
Settle; [Raw]::Up(); Settle
$r1 = Rect $h
$gotX = $r1.L - $r0.L; $gotY = $r1.T - $r0.T
Check "drag moves the window" ([Math]::Abs($gotX - $dx) -le 4 -and [Math]::Abs($gotY - $dy) -le 4) "asked $dx,$dy got $gotX,$gotY"

# 2. Double-click the caption: maximize, then restore. The rectangles are read
# again after each change: a maximized window is not where it was.
function CapPoint($h) {
  $r = Rect $h
  return @([int]($r.L + 200 * $scale), [int]($r.T + 19 * $scale))
}
if ([Raw]::IsZoomed($h)) { [void][Raw]::ShowWindow($h, 9); Settle }
$pt = CapPoint $h
[void][Raw]::Place($pt[0], $pt[1]); Start-Sleep -Milliseconds 300
[Raw]::DblClick(); Start-Sleep -Milliseconds 500
Check "double-click maximizes" ([Raw]::IsZoomed($h)) ""
$pt = CapPoint $h
[void][Raw]::Place($pt[0], $pt[1]); Start-Sleep -Milliseconds 300
[Raw]::DblClick(); Start-Sleep -Milliseconds 500
Check "double-click restores" (-not [Raw]::IsZoomed($h)) ""

# 3. The three system buttons, at the offsets Windows lays them out at (46 DIPs
# each, in a 32 DIP band at the top right).
if ([Raw]::IsZoomed($h)) { [void][Raw]::ShowWindow($h, 9); Settle }
$r = Rect $h
ClickAt ([int]($r.R - 69 * $scale)) ([int]($r.T + 16 * $scale))
Check "maximize button" ([Raw]::IsZoomed($h)) ""
[void][Raw]::ShowWindow($h, 9); Settle
$r = Rect $h
ClickAt ([int]($r.R - 115 * $scale)) ([int]($r.T + 16 * $scale))
Check "minimize button" ([Raw]::IsIconic($h)) ""
[void][Raw]::ShowWindow($h, 9); Settle

# 4. The edges still resize.
$r = Rect $h
$w0 = $r.R - $r.L; $hh0 = $r.B - $r.T
$ex = $r.R - 3; $ey = $r.B - 3
[void][Raw]::Place($ex, $ey); Start-Sleep -Milliseconds 300
[Raw]::Down(); Start-Sleep -Milliseconds 150
for ($i = 1; $i -le 8; $i++) {
  [void][Raw]::Place($ex + [int](60 * $scale * $i / 8), $ey + [int](40 * $scale * $i / 8)); Start-Sleep -Milliseconds 30
}
Settle; [Raw]::Up(); Settle
$r = Rect $h
$w1 = $r.R - $r.L; $hh1 = $r.B - $r.T
Check "edge resize" (($w1 - $w0) -ge 40 -and ($hh1 - $hh0) -ge 20) "asked 60,40 got $($w1 - $w0),$($hh1 - $hh0)"

# 5. Keyboard reaches the content: a neutral click gives the window focus, then
# Tab walks into the controls and a letter is typed after each step, so a caption
# that keeps the keyboard to itself shows up as a search field that never fills.
$r = Rect $h
ClickAt ([int]($r.L + 600 * $scale)) ([int]($r.T + 400 * $scale))
for ($i = 0; $i -lt 12; $i++) {
  [Raw]::Key(0x09)   # Tab
  [Raw]::Type("z")
  Start-Sleep -Milliseconds 250
}
"typed through Tab into the content area; the app's own log says what the search field holds"

# 6. Close, last: the window has to go.
if (-not $SkipClose) {
  $r = Rect $h
  ClickAt ([int]($r.R - 23 * $scale)) ([int]($r.T + 19 * $scale))
  Start-Sleep -Milliseconds 600
  Check "close button" (-not [Raw]::IsWindow($h)) ""
}

if ($script:failed -gt 0) { "FAILED $($script:failed)"; exit 1 }
"all caption checks passed"
