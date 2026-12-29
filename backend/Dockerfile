FROM golang:1.25-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY cmd cmd
COPY internal internal
COPY db db
RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false -o /kw ./cmd/kw
FROM debian:bookworm-slim
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /kw /usr/local/bin/kw
WORKDIR /srv
COPY examples/works.csv /srv/examples/works.csv
USER 65532:65532
ENTRYPOINT ["kw"]
CMD ["api"]
