# Inspect raw Go blocks. Even a single miss can round to 100.0% in go test.
NR == 1 && /^mode: (set|count|atomic)$/ { header = 1; next }
!header || NF != 3 || $1 !~ /:[0-9]+\.[0-9]+,[0-9]+\.[0-9]+$/ || $2 !~ /^[0-9]+$/ || $3 !~ /^[0-9]+$/ {
    print "Invalid coverage record", NR, $0
    invalid = 1
    next
}
{
    # With -coverpkg, each test binary reports the same source blocks.
    # Count each block once across the binaries in this build configuration.
    if ($1 in size && size[$1] != $2) {
        print "Inconsistent statement count", $1
        invalid = 1
        next
    }
    size[$1] = $2
    if ($3 > 0) hit[$1] = 1
}
END {
    for (block in size) {
        total += size[block]
        if (size[block] > 0 && !hit[block]) {
            print "Uncovered", block, size[block]
            missed += size[block]
        }
    }
    printf "%d/%d Go statements covered\n", total - missed, total
    if (invalid || total == 0 || missed > 0) exit 1
}
