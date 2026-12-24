#!/bin/sh
# instabox.sh: a stand-in for the instabox CLI, put first on PATH (as
# "instabox") by dry.sh case 43. It holds what land.sh's box pool uses:
# snapshot ls, create, exec (--stdin, --background --json), jobs wait|logs|kill,
# rm and ls. A box is a folder FAKE_BOXES/boxes/NAME whose home holds ergo, a
# clone of FAKE_ORIGIN (the scratch origin, where land.sh pushes its ref); a
# command runs there with sh -c and HOME set to it. A job runs to its end when
# it starts (no waits) and keeps its exit for jobs wait.
#
# Faults, drawn by the case: FAKE_BOXES/KIND.faults holds one fault a line,
# taken in call order (none left: ok), each taken one written to
# FAKE_BOXES/consumed. KIND create: fail (the create fails, its box left
# behind for rm). setup: fetchfail (the setup job exits 4, running nothing).
# job (a line's job): lose (the box is gone: its folder removed, the line not
# run), oom (the job is killed by memory before the line runs: exit 137,
# oomKilled), kill (the job is killed before the line runs: exit 143, no rc
# file), net (the line's toolchain download fails before the line runs: its rc
# file says exit 1, its log holds the download's error). Every call is a line of FAKE_BOXES/calls.
F=${FAKE_BOXES:?}
mkdir -p "$F/boxes" "$F/jobs"
echo "$*" >>"$F/calls"

take() {
  (
    flock 9
    t=$(head -n 1 "$F/$1.faults" 2>/dev/null)
    if [ -n "$t" ]; then
      sed -i '1d' "$F/$1.faults"
      echo "$1 $t" >>"$F/consumed"
    fi
    echo "${t:-ok}"
  ) 9>"$F/lock"
}

cmd=$1
shift
case $cmd in
  snapshot)
    [ "$1" = ls ] || exit 2
    printf '[{"name":"ergo-main-%s","status":"ready","createdAt":"2026-12-18T00:00:00Z"}]\n' \
      "$(git -C "$FAKE_ORIGIN" rev-parse refs/heads/main | cut -c1-10)"
    ;;
  create)
    name=
    while [ $# -gt 0 ]; do
      case $1 in
        --name) name=$2; shift 2 ;;
        --snapshot | --delete-after | --secrets | --vcpus | --mem-mib | --meta) shift 2 ;;
        *) shift ;;
      esac
    done
    [ -n "$name" ] && [ ! -e "$F/boxes/$name" ] || { echo "create: bad or taken name $name" >&2; exit 2; }
    mkdir -p "$F/boxes/$name/home"
    [ "$(take create)" = ok ] || { echo "create $name: failed (drawn)" >&2; exit 1; }
    git clone -q --shared "$FAKE_ORIGIN" "$F/boxes/$name/home/ergo" || exit 1
    ;;
  exec)
    in=0
    bg=0
    name=
    while [ $# -gt 0 ]; do
      case $1 in
        --stdin) in=1; shift ;;
        --background) bg=1; shift ;;
        --json) shift ;;
        --timeout | --cwd) shift 2 ;;
        --) shift; break ;;
        *) name=$1; shift ;;
      esac
    done
    h=$F/boxes/$name/home
    [ -d "$h" ] || { echo "exec: no sandbox $name" >&2; exit 1; }
    if [ "$bg" = 0 ]; then
      if [ "$in" = 1 ]; then
        (cd "$h" && HOME=$h sh -c "$*")
      else
        (cd "$h" && HOME=$h sh -c "$*") </dev/null
      fi
      exit
    fi
    j=$(
      flock 9
      n=$(($(cat "$F/jobs/n" 2>/dev/null || echo 0) + 1))
      echo "$n" >"$F/jobs/n"
      echo "j$n"
    ) 9>"$F/jobs.lock"
    f=ok
    case $* in
      *item.sh*) f=$(take job) ;;
      *setup.sh*) f=$(take setup) ;;
    esac
    oom=false
    case $f in
      lose)
        rm -r -f "$F/boxes/$name"
        r=255
        ;;
      oom) r=137; oom=true ;;
      kill) r=143 ;;
      net)
        i=$*
        i=${i##* }
        echo 'install go1.27.4 for linux/amd64: Get "https://proxy.golang.org/golang.org/toolchain/@v/v0.0.1-go1.27.4.linux-amd64.zip": EOF' >"$h/landbox/$i.log"
        echo 'RC 1 SECONDS 0' >"$h/landbox/$i.rc"
        r=0
        ;;
      fetchfail) r=4 ;;
      *)
        (cd "$h" && HOME=$h sh -c "$*") >"$F/jobs/$name.$j.log" 2>&1 </dev/null
        r=$?
        ;;
    esac
    printf '%s %s\n' "$r" "$oom" >"$F/jobs/$name.$j"
    printf '{"jobId":"%s","pid":1}\n' "$j"
    ;;
  jobs)
    sub=$1
    name=$2
    j=$3
    [ -d "$F/boxes/$name" ] || { echo "jobs: no sandbox $name" >&2; exit 1; }
    [ -f "$F/jobs/$name.$j" ] || { echo "jobs: no job $j" >&2; exit 1; }
    read -r r oom <"$F/jobs/$name.$j"
    case $sub in
      wait)
        case " $* " in *" --json "*) printf '{"jobId":"%s","status":"exited","exitCode":%s,"oomKilled":%s}\n' "$j" "$r" "$oom" ;; esac
        exit "$r"
        ;;
      logs) cat "$F/jobs/$name.$j.log" 2>/dev/null ;;
      kill) ;;
      *) exit 2 ;;
    esac
    ;;
  rm)
    [ -d "$F/boxes/$1" ] || { echo "rm: no sandbox $1" >&2; exit 1; }
    rm -r -f "$F/boxes/$1"
    echo "$1" >>"$F/removed"
    ;;
  ls) ls "$F/boxes" ;;
  *) echo "instabox (dry stand-in): no command $cmd" >&2; exit 2 ;;
esac
