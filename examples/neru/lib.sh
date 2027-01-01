# Shared by prepare and the checks. Sourced with $m set to the machine.
kind=${NIWA_RECIPE:-$m} # a copy of a machine has another name
neru=neru; [ "$kind" != macos ] || neru=/opt/neru/macos/neru # /opt/neru/neru is for Linux
skip_on() { # REASON MACHINE...
  local reason=$1 on; shift
  for on in "$@"; do [ "$kind" != "$on" ] || { echo "$reason"; exit 77; }; done
}
no_place="Neru cannot ask this desktop where a window is"
start_neru() {
  niwa app "$m" $neru launch
  niwa run --wait 10 "$m" $neru status >/dev/null 2>&1 && return
  echo "neru did not start"
  niwa log "$m" | head -c 600
  exit 1
}
# Prints the hints once $expect has one and three readings in a row agree. Browsers keep adding
# buttons after a page loads, so a single early reading can be wrong.
settled_hints() {
  local now last= same=0
  for _ in $(seq 25); do
    # On Wayland, query hints uses an old pointer position to choose the monitor.
    # This command refreshes it.
    niwa run "$m" $neru query cursor >/dev/null 2>&1 || true
    now=$(niwa run "$m" $neru query hints "$@" --json 2>/dev/null | jq -c '.hints // []' 2>/dev/null || true)
    if [ "$now" = "$last" ] && jq -e --arg t "${expect:-three}" 'any(.title == $t)' <<<"$now" >/dev/null 2>&1; then same=$((same + 1)); else same=0; fi
    [ $same = 2 ] && break
    last=$now; sleep 0.7
  done
  echo "${now:-[]}"
}
# Compares the hint of the magenta button with where the button is on a monitor.
on_target() { # MONITOR
  local hint button at
  hint=$(expect=mark settled_hints --role button | jq -r 'map(select(.title == "mark"))[0] // empty | "\(.x) \(.y) \(.width) \(.height)"')
  [ -n "$hint" ] || { echo "the button has no hint"; return 1; }
  button=$(niwa find "$m" ff00ff --monitor "$1")
  at=$(niwa monitors "$m" | sed -n "$1p")
  echo "$hint $button ${at:-0 0 0 0 1}" | awk '
    function far(a, b) { return a - b > 3 || b - a > 3 }
    { x = $9 + $5 / $13; y = $10 + $6 / $13; w = $7 / $13
      printf "the hint is at %d,%d and %d wide, the button at %d,%d and %d wide\n", $1, $2, $3, x, y, w
      exit far($1, x) || far($2, y) || far($3, w) }'
}
