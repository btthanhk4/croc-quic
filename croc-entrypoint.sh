#!/bin/sh
# Entrypoint of the croc-quic relay image. The relay takes its settings from
# the environment (CROC_PORT, CROC_PASS, CROC_TLS_CERT, CROC_TLS_KEY,
# CROC_RETRY, CROC_MAX_*, see Dockerfile), so this only defaults the command
# to "relay" and passes any arguments through:
#     docker run IMAGE                    -> croc relay
#     docker run IMAGE relay --debug      -> croc relay --debug
#     docker run IMAGE --debug relay      -> croc --debug relay
set -e
if [ "$#" -eq 0 ]; then
    set -- relay
fi
exec /croc "$@"
