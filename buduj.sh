#!/bin/sh
# Buduje serwer jako jeden statyczny plik, który działa w pustym obrazie. Flagi budowania są tylko tutaj:
# korzystają z nich bramka i Dockerfile z KredaEnvironment. Uruchom w katalogu repo: sh buduj.sh PLIK
CGO_ENABLED=1 exec go build -trimpath \
  -tags "sqlite_omit_load_extension netgo osusergo" \
  -ldflags '-s -w -linkmode external -extldflags "-static"' \
  -o "$1" ./cmd/kreda
