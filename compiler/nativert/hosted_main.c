/* The hosted Linux form's C entry (compiler/nativeabi/thread.ergo, the
   hosted Linux form): libc's start calls main, which sets the runtime up
   (ergo_rt_init: thread 0's block and the published slot offset) and then
   runs the program's own entry, ergo_main (HostedEntrySymbol), on the
   same arguments. Only the hosted form links it; the freestanding form's
   start is objfmt's _start. */
#include "ergo_os.h"

int ergo_main(int argc, char **argv, char **envp);

int main(int argc, char **argv, char **envp) {
    ergo_rt_init(argc, argv, envp);
    return ergo_main(argc, argv, envp);
}
