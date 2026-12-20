CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || exit 9
python3 .plet-mut.py
