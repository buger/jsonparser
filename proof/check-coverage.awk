# Inspect raw Go blocks. Even a single miss can round to 100.0% in go test.
NR == 1 && /^mode: (set|count|atomic)$/ { header = 1; next }
!header || NF != 3 || $1 !~ /:[0-9]+\.[0-9]+,[0-9]+\.[0-9]+$/ || $2 !~ /^[0-9]+$/ || $3 !~ /^[0-9]+$/ {
    print "Invalid coverage record", NR, $0
    invalid = 1
    next
}
{
    total += $2
    if ($2 > 0 && $3 == 0) {
        print "Uncovered", $1, $2
        missed += $2
    }
}
END {
    printf "%d/%d Go statements covered\n", total - missed, total
    if (invalid || total == 0 || missed > 0) exit 1
}
