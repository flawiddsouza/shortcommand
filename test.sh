#!/bin/bash

# Run tests using Docker (useful when Go is not installed locally)
docker run --rm -v "$PWD":/app -w /app golang:1.21 go test -v -buildvcs=false "$@"
