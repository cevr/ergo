set pagination off
set debuginfod enabled off
set confirm off
break ergo_task_spawn
commands
silent
printf "SPAWN by fiber %p\n", ergo_fiber_self()
continue
end
break ergo_timeline_advance
commands
silent
printf "ADVANCE d=%ld fiber=%p now=%ld nwaiters=%u\n", (long)$rsi, 0, *(long*)($rdi+16), *(unsigned*)($rdi+48)
continue
end
break ergo_timeline_wait
commands
silent
printf "SLEEP d=%ld now=%ld\n", (long)$rsi, *(long*)($rdi+16)
continue
end
break ergo_yield
commands
silent
printf "YIELD\n"
continue
end
break ergo_park
commands
silent
printf "PARK\n"
bt 4
continue
end
run
