timeout 1800s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./nb2/emit && ../bin/ergo fmt --check ./nb2/emit'
