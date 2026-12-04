FROM golang:1.26-alpine AS wipe
COPY . /src
WORKDIR /src/wipe
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags "-s -w" -o wipe

FROM scratch
COPY --from=wipe /src/wipe/wipe /usr/bin/wipe
ENTRYPOINT ["/usr/bin/wipe"]
