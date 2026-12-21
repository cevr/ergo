#!/bin/sh
# stub lanework.sh for v5/test.sh (LANEWORK): "create NAME BASE" clones $STUB_HUB into $LANE_DIR/NAME at BASE with an empty .git/lane.env;
# "remove PATH --force" deletes PATH only when it lies under $LANE_DIR, a temp folder of the test. Nothing else.
case $LANE_DIR in /tmp/opencode/?*) ;; *) echo "stub lanework: LANE_DIR must be a folder under /tmp/opencode" >&2; exit 1 ;; esac
case $1 in
create) d=$LANE_DIR/$2; [ -d "$d" ] && { echo "$d"; exit 0; }
  git clone -q "$STUB_HUB" "$d" && git -C "$d" checkout -q "$3" && echo ": stub lane env" > "$d/.git/lane.env" && echo "$d" ;;
remove) case $2 in "$LANE_DIR"/acc-*|"$LANE_DIR"/async*) rm -r -f "$2" ;; *) echo "stub lanework: refusing $2" >&2; exit 1 ;; esac ;;
*) exit 2 ;;
esac
