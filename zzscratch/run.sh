cd zzscratch || exit 3
export CI=1
../bin/ergo build -o /tmp/zzrec . || exit 4
timeout 60 /tmp/zzrec > answers.txt; echo rec=$?; go version; wc answers.txt; cut -c1-200 answers.txt
