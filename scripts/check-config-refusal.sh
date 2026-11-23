#!/bin/sh
# Pin configRefusal's signatures to the amneziawg-tools source. configRefusal
# matches the exact rendered forms of these lines - backtick and quote
# characters, whole-line equality, fixed prefix plus fixed tail - and only
# what reaches stderr, so this check greps the exact source statements that
# render them (message text with its quote characters, the "\n" that makes a
# line whole, the stderr stream, die()'s format line), not message stems: an
# AWG_TOOLS_VERSION bump that re-quotes, re-punctuates, re-streams or moves
# one of them must fail the image build here rather than silently turning a
# recognized config refusal into an unknown failure - no restart, no repair.
# Exact-needle discipline as in scripts/patch-awg-quick.sh: exact strings at
# their exact occurrence counts. The Go classifier and its trigger semantics
# are deliberately untouched by this check. Out of this script's reach: the
# strerror tails configRefusal accepts after "Unable to modify interface: "
# and perror's own ": " join come from the image's libc, not from this source
# tree.
set -e

src=$1
if [ -z "$src" ]; then
    echo "usage: $0 path/to/amneziawg-tools/src" >&2
    exit 2
fi

check() {
    file=$1
    needle=$2
    want=$3
    count=$(grep -cF "$needle" "$src/$file" || true)
    if [ "$count" != "$want" ]; then
        echo "check-config-refusal: expected $want line(s) in $file matching: $needle (found $count)" >&2
        exit 1
    fi
}

# config.c: the fprintf behind "Line unrecognized: `<line>'" - its backtick is
# exactly what configRefusal's prefix matches, and stderr is where
# configRefusal looks, so pin the statement as written.
check config.c 'fprintf(stderr, "Line unrecognized: `%s'\''\n", line);' 1
# The "Unable to parse <key>: `<value>'" family (parse_uint16 and parse_bool,
# both exit(1) mid-read), pinned at its two sites.
check config.c 'fprintf(stderr, "Unable to parse %s: `%s'\''\n", name, value);' 2
# The environment-variable member configRefusal deliberately excludes by its
# exact rendered prefix - same shape, wrong class; pin what the exclusion
# matches so it cannot silently fall into the family.
check config.c 'fprintf(stderr, "Unable to parse WG_ENDPOINT_RESOLUTION_RETRIES: `%s'\''\n", retries);' 1
# setconf.c: the two whole-line refusals as full statements - the "\n" is part
# of the pin because configRefusal compares the whole rendered line - and the
# perror behind "Unable to modify interface: <strerror>" (perror writes
# stderr by definition).
check setconf.c 'fprintf(stderr, "Configuration parsing error\n");' 1
check setconf.c 'fprintf(stderr, "Invalid configuration\n");' 1
check setconf.c 'perror("Unable to modify interface");' 1
# wg-quick/linux.bash: the "$PROGRAM: " prefix chain (PROGRAM derived from $0,
# die()'s format to stderr) and read_bool's die argument; together they render
# "awg-quick: `<value>' is neither true nor false".
check wg-quick/linux.bash 'PROGRAM="${0##*/}"' 1
check wg-quick/linux.bash 'echo "$PROGRAM: $*" >&2' 1
check wg-quick/linux.bash 'die "\`$2'\'' is neither true nor false"' 1
