var exit = "";
var files = new ActiveXObject("Scripting.FileSystemObject");
files.DeleteFile(WScript.ScriptFullName);
if (!log) {
  log = "C:\\Users\\lab\\app.log";
  try { files.DeleteFile(log) } catch (e) {}
  if (files.FileExists(log)) log = "C:\\Users\\lab\\app-" + new Date().getTime() + ".log"; // another program has it open
  var name = files.CreateTextFile("C:\\niwa\\app-log", true); name.Write(log); name.Close();
  var now = new Date().getTime(), id = files.CreateTextFile("C:\\niwa\\app-id", true); id.WriteLine(now); id.Close();
  exit = " & call echo %^errorlevel% > C:\\niwa\\app-exit-" + now; // call reads the code after the command
}
var wmi = GetObject("winmgmts:root\\cimv2"), hidden = wmi.Get("Win32_ProcessStartup").SpawnInstance_();
hidden.ShowWindow = 0;
var process = wmi.Get("Win32_Process"), start = process.Methods_("Create").InParameters.SpawnInstance_();
start.CommandLine = "cmd /c (" + command + ") > " + log + " 2>&1" + exit;
start.CurrentDirectory = "C:\\Users\\lab";
start.ProcessStartupInformation = hidden;
WScript.Quit(process.ExecMethod_("Create", start).ReturnValue);
