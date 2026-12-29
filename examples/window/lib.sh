# Shared by the checks. Sourced with $m set to the machine.
open_page() { # [PAGE]
  local page=${1:-page}.html
  if [ "$m" = windows ]; then
    niwa app "$m" 'C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe' --no-first-run --start-maximized "file:///C:/opt/window/$page"
  else
    niwa app "$m" env MOZ_ENABLE_WAYLAND=1 firefox --no-remote "file:///opt/window/$page"
  fi
}
# Waits for a colour, and prints the middle of it and the monitor that shows it.
middle() { # COLOUR MONITOR...
  local colour=$1 on x y w h now last=; shift
  for _ in $(seq 40); do
    for on in "$@"; do
      read -r x y w h < <(niwa find "$m" "$colour" --monitor "$on" 2>/dev/null) || continue
      now="$((x + w / 2)) $((y + h / 2)) --monitor $on"
      [ "$now" != "$last" ] || { echo "$now"; return; } # a new window can still move
      last=$now
    done
    sleep 0.3
  done
  for on in "$@"; do niwa shot "$m" "build/$m-$on.png" --monitor "$on" >/dev/null; done
  echo "$colour is not on the screen, see build/$m-*.png" >&2; return 1
}
# Clicks the button and waits until it is green. The click below the button gives
# the window focus first, which can move it.
press_button() { # MONITOR...
  local at x y rest
  at=$(middle ff00ff "$@"); read -r x y rest <<<"$at"
  niwa click "$m" "$x" $((y + 150)) $rest
  at=$(middle ff00ff "$@")
  niwa click "$m" $at
  middle 00ff00 "$@" >/dev/null || { echo "clicked at $at"; return 1; }
}
