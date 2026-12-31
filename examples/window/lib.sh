# Shared by the checks. Sourced with $m set to the machine.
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
  echo "$colour is not on the screen" >&2; return 1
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
# Every action of the mouse on the box of mouse.html, which gets a new colour for each.
use_mouse() { # MONITOR
  local x y w h left top on="--monitor $1"
  read -r x y w h < <(niwa find "$m" ff00ff --wait 20 $on)
  x=$((x + w / 2)) y=$((y + h / 2))
  sees() { niwa find "$m" "$1" --wait 5 $on >/dev/null || { echo "no $2"; exit 1; }; }
  for _ in 1 2 3; do # a new page can miss the first events
    niwa click "$m" $x $((y + h)) $on; niwa move "$m" $x $y $on
    niwa find "$m" 0000ff --wait 2 $on >/dev/null 2>&1 && break
  done
  sees 0000ff move
  niwa click "$m" $x $y right $on; sees ff0000 "right click"
  niwa click "$m" $x $y double $on; sees 00ff00 "double click"
  niwa click "$m" $x $y middle $on; sees 00ffff "middle click"
  niwa scroll "$m" down 2; sees ffff00 "scroll down"
  niwa scroll "$m" up; sees ff8000 "scroll up"
  read -r left top _ < <(niwa find "$m" ff8000 $on)
  niwa drag "$m" $x $y $((x + 300)) $((y + 200)) $on
  for _ in $(seq 20); do # the box can still move
    read -r x y _ < <(niwa find "$m" ff8000 --wait 5 $on)
    [ $((x - left)) -ge 295 ] && [ $((x - left)) -le 305 ] && [ $((y - top)) -ge 195 ] && [ $((y - top)) -le 205 ] && return
    sleep 0.2
  done
  echo "dragged by $((x - left)),$((y - top)), want 300,200"; exit 1
}
