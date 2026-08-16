# Cutlass builds offline and ships as a single static binary.
#
# The builder stage compiles with the module cache disabled and the network turned
# off, so the image content is a function of the source tree alone. The final stage
# is scratch: the tool reads delimited text on standard input or from a file and
# writes text back, and needs no shell, no certificates and no user database.
FROM golang:1.22 AS builder

ENV GOTOOLCHAIN=local \
    CGO_ENABLED=0 \
    GOPROXY=off \
    GOFLAGS=-mod=mod

WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal

RUN go vet ./... \
 && go test ./... \
 && go build -trimpath -ldflags "-s -w" -o /out/cutlass ./cmd/cutlass

FROM scratch

COPY --from=builder /out/cutlass /cutlass
COPY examples /examples

ENTRYPOINT ["/cutlass"]
CMD ["--help"]
