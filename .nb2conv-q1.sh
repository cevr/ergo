cd compiler && ../bin/ergo fmt ./nb2/fromcheck && ../bin/ergo lint ./nb2/fromcheck && ../bin/ergo test --fresh -j 2 --law BareCallInAContextLawIsTheOwnersOnlyByName ./nb2/fromcheck; echo LAWEXIT $?
