# A body member whose shape emit does not write is refused by name: the
# slice with Owner (a member of each listed Object) turned into a union.
sed 's/"com.amazonaws.s3#Owner":{"type":"structure"/"com.amazonaws.s3#Owner":{"type":"union"/' "$1/../../../../modules/clientgen/testdata/models/s3.json" > s3.json
mkdir out
