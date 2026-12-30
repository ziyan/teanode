# Sourced by the iOS workflow. Keep the phone list in feature order but
# change the simulator's appearance and text size only once per group.
simctl=$(xcrun --find simctl)
shown_appearance="" shown_size=""
phone_screens=()
unconfirmed_screens=()

screen_selected() {
  grep -Fxq -- "$1" "$SCREENSHOT_LIST"
}

screen_known() {
  if ! grep -Fxq -- "$1" "$SCREENSHOT_CATALOG"; then
    echo "Screenshot $1 has no catalog entry."
    exit 1
  fi
}

note_unconfirmed() {
  local screen=$1 reason=$2 index
  for ((index=0; index<${#unconfirmed_screens[@]}; index++)); do
    if [ "${unconfirmed_screens[$index]}" = "$screen" ]; then return; fi
  done
  unconfirmed_screens+=("$screen")
  echo "$screen not confirmed: $reason"
  printf '::warning::%s not confirmed: %s\n' "$screen" "$reason"
  if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
    if [ "${#unconfirmed_screens[@]}" = 1 ]; then
      printf '### Screenshots not confirmed\n\n' >> "$GITHUB_STEP_SUMMARY"
    fi
    printf -- '- `%s`: not confirmed (%s)\n' "$screen" "$reason" >> "$GITHUB_STEP_SUMMARY"
  fi
}

check_unconfirmed_screens() {
  if [ "${#unconfirmed_screens[@]}" -le 3 ]; then return 0; fi
  printf '::error::%s screenshots not confirmed: %s\n' "${#unconfirmed_screens[@]}" "${unconfirmed_screens[*]}"
  return 1
}

check_selected_screens() {
  local screen
  while IFS= read -r screen; do
    if [ ! -s "screenshots/$screen.png" ]; then
      echo "Selected screenshot $screen is missing."
      return 1
    fi
  done < "$SCREENSHOT_LIST"
}

wait_for_quiet_simulator() {
  local started=$SECONDS load
  while :; do
    load=$(sysctl -n vm.loadavg | awk '{print $2}')
    if awk -v current_load="$load" 'BEGIN { exit !(current_load < 300) }'; then
      echo "Simulator quiet after $((SECONDS - started)) s (one-minute load $load)"
      return
    fi
    if [ $((SECONDS - started)) -ge 180 ]; then
      echo "Simulator still busy after $((SECONDS - started)) s (one-minute load $load)"
      return
    fi
    sleep 2
  done
}

warm_simulator() {
  local started=$SECONDS marker="warmup-$RANDOM" revision
  SIMCTL_CHILD_TEANODE_SCREENSHOT="$marker" "$simctl" launch --terminate-running-process "$device" "$bundle" -TeaNodeDemo -TeaNodeScreen conversation
  while [ $((SECONDS - started)) -lt 132 ]; do
    revision=""
    if [ -f "$ready" ]; then revision=$(<"$ready"); fi
    if [[ "$revision" == "$marker:ready:"* ]]; then
      echo "Warm launch ready after $((SECONDS - started)) s"
      return
    fi
    sleep 0.05
  done
  echo "Warm launch did not become ready after $((SECONDS - started)) s (last marker $revision)"
  if [ "${1:-}" = required ]; then return 1; fi
}

shoot() {
  local row
  screen_known "$1"
  if ! screen_selected "$1"; then return; fi
  printf -v row '%s\t' "$@"
  phone_screens+=("$row")
}

capture_selected() {
  screen_known "$1"
  if screen_selected "$1"; then capture "$@"; fi
}

capture_phone_screens() {
  local row arguments
  if [ "${#phone_screens[@]}" = 0 ]; then return; fi
  local grouped="$RUNNER_TEMP/phone-screens"
  printf '%s\n' "${phone_screens[@]}" | LC_ALL=C sort -s -k2,3 > "$grouped"
  while IFS= read -r row; do
    IFS=$'\t' read -r -a arguments <<< "$row"
    capture "${arguments[@]}"
  done < "$grouped"
}

# The simulator may still show the previous launch or a blank splash.
# Wait for this launch to draw and finish its demo work before comparing frames.
settle() {
  local target=$1 previous="$RUNNER_TEMP/settle-previous.png" look revision
  # Even a single launch interval reached 132 seconds on a busy runner.
  local deadline=$((SECONDS + 132)) retry_started="" retry_reason="" assertion_status
  while [ "$SECONDS" -lt "$deadline" ]; do
    revision=""
    if [ -f "$ready" ]; then revision=$(<"$ready"); fi
    if [[ "$revision" == "$marker:"* && "$has_frame" = false ]]; then
      echo "First frame $name after $((SECONDS - launched)) s"
      has_frame=true
    fi
    if [[ "$revision" != "$marker:ready:"* ]]; then
      sleep 0.05
      continue
    fi
    echo "Ready $name after $((SECONDS - launched)) s"
    "$simctl" io "$device" screenshot "$previous" >/dev/null 2>&1
    for look in {1..7}; do
      "$simctl" io "$device" screenshot "$target" >/dev/null 2>&1
      if [ "$(<"$ready")" != "$revision" ]; then break; fi
      # A continuously animated screen gets its last frame, as before.
      if cmp -s "$previous" "$target" || [ "$look" = 7 ]; then
        if [ "$SECONDS" -ge "$deadline" ]; then break; fi
        if SCREENSHOT_CHECK_SECONDS=$((deadline - SECONDS)) build/assert-drawn-screenshot "$name" "$target"; then
          if [ "$(<"$ready")" != "$revision" ]; then break; fi
          if [ -n "$retry_started" ]; then
            echo "Retried $name ($retry_reason) for $((SECONDS - retry_started)) s"
          fi
          return 0
        else
          assertion_status=$?
          case "$assertion_status" in
            1) retry_reason=blank ;;
            3) retry_reason="missing sheet or menu" ;;
            *) retry_reason="marker unreadable" ;;
          esac
          if [ -z "$retry_started" ]; then
            echo "Retrying $name ($retry_reason)"
            retry_started=$SECONDS
            deadline=$((retry_started + 30))
          fi
        fi
        break
      fi
      if [ "$SECONDS" -ge "$deadline" ]; then break; fi
      cp "$target" "$previous"
    done
  done
  echo "App did not settle for $name (first frame $has_frame, last marker $revision, $retry_reason)"
  if ! "$simctl" io "$device" screenshot "$target" >/dev/null 2>&1; then
    echo "Screenshot missing for $name"
    exit 1
  fi
  if build/assert-drawn-screenshot "$name" "$target"; then
    note_unconfirmed "$name" "${retry_reason:-ready marker missing}"
  else
    case "$?" in
      1|3)
        echo "Screenshot failed its content check for $name"
        exit 1
        ;;
      *) note_unconfirmed "$name" "marker unreadable" ;;
    esac
  fi
}

capture() {
  local name=$1 appearance=$2 size=$3 started=$SECONDS
  shift 3
  if [ "$appearance" != "$shown_appearance" ]; then
    "$simctl" ui "$device" appearance "$appearance"
    shown_appearance=$appearance
  fi
  if [ "$size" != "$shown_size" ]; then
    "$simctl" ui "$device" content_size "$size"
    shown_size=$size
  fi
  local marker="$name-$RANDOM" assertion
  local launched=$SECONDS has_frame=false
  echo "Launching $name"
  SIMCTL_CHILD_TEANODE_SCREENSHOT="$marker" "$simctl" launch --terminate-running-process "$device" "$bundle" "$@"
  settle "screenshots/$name.png"
  echo "Saved $name after $((SECONDS - started)) s"
  case "$name" in
    recordings-*|recording-*|device-setup-*|knowledge-records-*|conversation-long-message-*|search-open-*)
      # The screen may still be loading its demo answers: look
      # again a few times before calling it wrong.
      case "$name" in
        device-setup-*) assertion=build/assert-device-setup-screenshot ;;
        knowledge-records-*) assertion=build/assert-knowledge-screenshot ;;
        conversation-long-message-*) assertion=build/assert-conversation-screenshot ;;
        search-open-*) assertion=build/assert-search-page-screenshot ;;
        *) assertion=build/assert-recording-screenshot ;;
      esac
      if ! "$assertion" "$name" "screenshots/$name.png"; then
        note_unconfirmed "$name" "content marker missing"
      fi
      ;;
  esac
  if [ "$name" = finance-accounts-dark ]; then
    if build/assert-drawn-screenshot finance-receipt-entry-light "screenshots/$name.png"; then
      echo "Receipt sheet assertion accepted the accounts screen."
      exit 1
    elif [ "$?" != 3 ]; then
      note_unconfirmed "$name" "receipt marker unreadable"
    fi
  fi
  if [ "$name" = conversation-light ] && build/assert-recording-screenshot recordings-light screenshots/conversation-light.png; then
    echo "Recording content assertion accepted the conversation screen."
    exit 1
  fi
  if [ "$name" = conversation-light ] && build/assert-device-setup-screenshot device-setup-light screenshots/conversation-light.png; then
    echo "Device setup assertion accepted the conversation screen."
    exit 1
  fi
  echo "Captured $name in $((SECONDS - started)) s"
}
