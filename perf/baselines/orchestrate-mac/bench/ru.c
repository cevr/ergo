// ru OUT CMD...: runs CMD, appends one JSON line of its cost to the file OUT. Child rusage is proc_pid_rusage read
// after exit and before the reap, so it is the process's own (its children's in "c_*").
#include <libproc.h>
#include <spawn.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/resource.h>
#include <sys/wait.h>
#include <mach/mach_time.h>
#include <signal.h>
#include <fcntl.h>
extern char **environ;
int main(int argc,char**argv){
  mach_timebase_info_data_t tb; mach_timebase_info(&tb);
  double ms=(double)tb.numer/tb.denom/1e6;
  posix_spawnattr_t a; posix_spawnattr_init(&a);
  pid_t pid; uint64_t t0=mach_absolute_time();
  int e=posix_spawnp(&pid,argv[2],NULL,&a,argv+2,environ);
  if(e){fprintf(stderr,"spawn %d\n",e);return 127;}
  siginfo_t si; waitid(P_PID,pid,&si,WEXITED|WNOWAIT);
  uint64_t t1=mach_absolute_time();
  struct rusage_info_v6 r={0}; int ok=proc_pid_rusage(pid,RUSAGE_INFO_V6,(rusage_info_t*)&r);
  int st; struct rusage u; wait4(pid,&st,0,&u);
  FILE*f=fopen(argv[1],"a");
  fprintf(f,"{\"wall_ms\":%.3f,\"user_ms\":%.3f,\"sys_ms\":%.3f,\"instr\":%llu,\"peak\":%llu,\"faults\":%ld,\"majflt\":%ld,\"diskr\":%llu,\"rss\":%ld,\"c_ms\":%.3f,\"ctx\":%ld,\"exit\":%d}\n",
   (t1-t0)*ms,r.ri_user_time*ms,r.ri_system_time*ms,r.ri_instructions,r.ri_lifetime_max_phys_footprint,u.ru_minflt,u.ru_majflt,r.ri_diskio_bytesread,u.ru_maxrss,(r.ri_child_user_time+r.ri_child_system_time)*ms,u.ru_nvcsw+u.ru_nivcsw,ok?-1:WIFEXITED(st)?WEXITSTATUS(st):128+WTERMSIG(st));
  return 0;}
