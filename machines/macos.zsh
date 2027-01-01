# macOS, the newest one that runs on this Mac. Needs a Mac with Apple silicon and macOS 27.
# desktop: yes
mine() { sudo -u lab "$@"; }
# Nothing may cover the screen or stop the machine.
pmset -a sleep 0 displaysleep 0 disksleep 0 womp 0 powernap 0
mine sysadminctl -screenLock off -password niwa 2> /dev/null || true
updates=/Library/Preferences/com.apple.SoftwareUpdate
for key in AutomaticCheckEnabled AutomaticDownload AutomaticallyInstallMacOSUpdates ConfigDataInstall CriticalUpdateInstall; do
  defaults write $updates $key -bool false
done
defaults write /Library/Preferences/com.apple.commerce AutoUpdate -bool false
# No widgets with the weather, and a click on the wallpaper leaves the windows where they are.
mine defaults write com.apple.WindowManager StandardHideWidgets -bool true
mine defaults write com.apple.WindowManager EnableStandardClickToShowDesktop -bool false
# Down on the wheel is down on the page, as everywhere else.
mine defaults write -g com.apple.swipescrolldirection -bool false
# An app gets the text that niwa types, not a nicer one.
for key in NSAutomaticQuoteSubstitutionEnabled NSAutomaticDashSubstitutionEnabled NSAutomaticPeriodSubstitutionEnabled NSAutomaticCapitalizationEnabled NSAutomaticSpellingCorrectionEnabled NSAutomaticInlinePredictionEnabled; do
  mine defaults write -g $key -bool false
done
# A crash or a stop of an app opens no window, and no windows come back.
mine defaults write com.apple.CrashReporter DialogType none
mine defaults write -g NSQuitAlwaysKeepsWindows -bool false
# A new macOS downloads dictionaries, fonts, voices, and models for hours. It also looks at
# photos and shortcuts, updates itself, and reports to Apple. All that would start again after
# each reset. Spotlight, widgets, and notifications stay.
for job in Siri.agent assistantd assistant_service assistant_cdmd campo siriactionsd siriappintentsd siriinferenced siriknowledged sirittsd SiriTTSTrainingAgent siriusergroundingd \
  generativeexperiencesd GenerativeFunctions.agentstored intelligencecontextd intelligenceflowd intelligenceplatformd intelligencetasksd visualintelligenced knowledgeconstructiond ModelCatalogAgent \
  mediaanalysisd photoanalysisd duetexpertd proactived proactiveeventtrackerd suggestd parsecd parsec-fbf amsengagementd languageassetd SoftwareUpdateNotificationManager newsd tipsd gamed homed homeenergyd homeeventsd; do
  launchctl disable gui/501/com.apple.$job
done
for job in mobileassetd softwareupdated mobile.softwareupdated modelcatalogd modelmanagerd spindump tailspind analyticsd ecosystemanalyticsd wifianalyticsd audioanalyticsd triald.system SubmitDiagInfo; do
  launchctl disable system/com.apple.$job
done
mkdir -p /usr/local/bin /usr/local/libexec /opt
# Starts a program as a job of launchd. macOS then asks for the permissions of the program
# itself, and not for those of the SSH server.
cat > /usr/local/libexec/niwa-app <<'X'
#!/bin/zsh -eu
if [[ $1 = *.app ]]; then
  [[ $1 = */* ]] && all=($1(N-/)) || all=({/opt/*,/opt/*/*,/Applications,/System/Applications,/System/Applications/Utilities}/$1(N-/))
  [ $#all != 0 ] || { echo "no app named $1" >&2; exit 127; }
  program=$all[1]/Contents/MacOS/$(/usr/libexec/PlistBuddy -c "Print CFBundleExecutable" $all[1]/Contents/Info.plist)
else
  program=$(whence -p -- $1) || { echo "no program named $1" >&2; exit 127; }
fi
shift
job=niwa.app.$$.$RANDOM plist=$(mktemp /tmp/niwa-app.XXXXXX)
rm -f /tmp/app.log
: > /tmp/app.log
plutil -create xml1 $plist
plutil -insert Label -string $job $plist
plutil -insert ProgramArguments -array $plist
for word in ${program:A} "$@"; do plutil -insert ProgramArguments -string "$word" -append $plist; done
plutil -insert EnvironmentVariables -dictionary $plist
for name in PATH LANG; do plutil -insert EnvironmentVariables.$name -string "${(P)name}" $plist; done
plutil -insert WorkingDirectory -string $PWD $plist
plutil -insert StandardOutPath -string /tmp/app.log $plist
plutil -insert StandardErrorPath -string /tmp/app.log $plist
plutil -insert RunAtLoad -bool true $plist
plutil -insert ProcessType -string Interactive $plist
plutil -insert LimitLoadToSessionType -string Aqua $plist
mv $plist $plist.plist
launchctl bootstrap gui/$UID $plist.plist
echo $job > /tmp/app.job
# An app that a person opens comes to the front. One that launchd starts does not.
[[ ${all-} ]] || exit 0
for i in {1..30}; do
  pid=$(launchctl print gui/$UID/$job | awk '/^\tpid = /{print $3}')
  [ -n "$pid" ] || break
  ! osascript -e "tell application \"System Events\" to set frontmost of (first process whose unix id is $pid) to true" > /dev/null 2>&1 || break
  sleep 0.1
done
X
# Lets programs control the computer, see the keys, record the screen, and send commands to
# Finder and System Events, as a person does in System Settings. Takes apps, programs, and
# ids of apps.
cat > /usr/local/bin/niwa-allow <<'X'
#!/bin/zsh -eu
# macOS asks again each month about a program that records the screen, and keeps the date here.
asked=~lab/Library/Group\ Containers/group.com.apple.replayd/ScreenCaptureApprovals.plist
later=$(mktemp) all= own=
cat > $later <<END
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>kScreenCaptureApprovalLastAlerted</key><date>3000-01-01T00:00:00Z</date>
<key>kScreenCaptureApprovalLastUsed</key><date>3000-01-01T00:00:00Z</date>
<key>kScreenCapturePrivacyHintDate</key><date>3000-01-01T00:00:00Z</date>
<key>kScreenCapturePrivacyHintPolicy</key><integer>2592000</integer>
</dict></plist>
END
mkdir -p $asked:h
for client in "$@"; do
  kind=1
  if [[ -f $client/Contents/Info.plist ]]; then
    client=$(plutil -extract CFBundleIdentifier raw $client/Contents/Info.plist) kind=0
  elif [[ -e $client ]]; then client=${client:A}
  else kind=0; fi
  for service in Accessibility PostEvent ListenEvent ScreenCapture; do
    all+="INSERT OR REPLACE INTO access (service, client, client_type, auth_value, auth_reason, auth_version, csreq, flags) VALUES ('kTCCService$service', '${client//\'/''}', $kind, 2, 4, 1, NULL, 0);"
  done
  for app in finder systemevents; do
    own+="INSERT OR REPLACE INTO access (service, client, client_type, auth_value, auth_reason, auth_version, indirect_object_identifier_type, indirect_object_identifier, flags) VALUES ('kTCCServiceAppleEvents', '${client//\'/''}', $kind, 2, 3, 1, 0, 'com.apple.$app', 0);"
  done
  /usr/libexec/PlistBuddy -c "Delete ':$client'" $asked > /dev/null 2>&1 || true
  /usr/libexec/PlistBuddy -c "Add ':$client' dict" -c "Merge $later ':$client'" $asked > /dev/null
done
rm $later
sudo sqlite3 "/Library/Application Support/com.apple.TCC/TCC.db" $all
for db in ${(f)"$(sudo find /private/var/containers/Data/ProtectedSystem -name TCC.db)"}; do sudo sqlite3 $db $own; done
sudo pkill -9 -x 'tccd|replayd' || true
X
# Prints X Y WIDTH HEIGHT of the monitor in the units of the desktop.
cat > /usr/local/libexec/niwa-layout <<'X'
#!/usr/bin/osascript -l JavaScript
ObjC.import('AppKit')
const all = $.NSScreen.screens.js.map(s => s.frame)
all.map(f => [f.origin.x, all[0].size.height - f.origin.y - f.size.height, f.size.width, f.size.height].join(' ')).join('\n')
X
# Shows colours as they are. macOS converts them for the monitor otherwise, and is then one off.
# It keeps this for each size of the monitor.
cat > /usr/local/libexec/niwa-colours <<'X'
#!/usr/bin/osascript -l JavaScript
ObjC.import('AppKit')
ObjC.bindFunction('CGMainDisplayID', ['unsigned int', []])
ObjC.bindFunction('CGDisplayCreateUUIDFromDisplayID', ['id', ['unsigned int']])
ObjC.bindFunction('ColorSyncDeviceSetCustomProfiles', ['bool', ['id', 'id', 'id']])
const profile = $.NSURL.fileURLWithPath('/System/Library/ColorSync/Profiles/sRGB Profile.icc')
const monitor = $.CGDisplayCreateUUIDFromDisplayID($.CGMainDisplayID())
if (!$.ColorSyncDeviceSetCustomProfiles($('mntr'), monitor, $({DeviceDefaultProfileID: profile}))) throw new Error('macOS does not take the sRGB profile')
X
chmod 755 /usr/local/libexec/niwa-app /usr/local/libexec/niwa-colours /usr/local/libexec/niwa-layout /usr/local/bin/niwa-allow
# So the commands of niwa run can do all of this too.
mine /usr/local/bin/niwa-allow /usr/libexec/sshd-keygen-wrapper
