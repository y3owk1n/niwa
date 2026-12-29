# Shared by prepare and the checks. Sourced with $m set to the machine.
start_neru() {
  niwa app "$m" neru launch
  for _ in $(seq 30); do niwa run "$m" neru status >/dev/null 2>&1 && return; sleep 0.2; done
  echo "neru did not start"
  if [ "$m" = windows ]; then niwa run "$m" cmd /c 'type C:\Users\lab\app.log'; else niwa run "$m" head -c 600 /tmp/app.log; fi
  exit 1
}
open_form() {
  if [ "$m" = windows ]; then
    niwa app "$m" 'C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe' --no-first-run --start-maximized file:///C:/opt/neru/pages/form.html
    return
  fi
  niwa app "$m" env MOZ_ENABLE_WAYLAND=1 GNOME_ACCESSIBILITY=1 firefox --no-remote file:///opt/neru/pages/form.html
}
# Prints the hints once three readings in a row agree. Browsers keep adding
# buttons after a page loads, so a single early reading can be wrong.
settled_hints() {
  local now last= same=0
  for _ in $(seq 25); do
    now=$(niwa run "$m" neru query hints "$@" --json 2>/dev/null | jq -c '.hints // []' 2>/dev/null || true)
    if [ "$now" = "$last" ] && jq -e 'any(.title == "three")' <<<"$now" >/dev/null 2>&1; then same=$((same + 1)); else same=0; fi
    [ $same = 2 ] && break
    last=$now; sleep 0.7
  done
  echo "${now:-[]}"
}
