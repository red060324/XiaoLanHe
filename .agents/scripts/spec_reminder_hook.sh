#!/bin/sh
# Keep stdin available for the client's JSON event.
dir=$(dirname "$0")
python3 -I "$dir/spec_reminder.py" "${1:-antigravity}" 2>/dev/null || printf '{}\n'
