FROM golang:1.25.7-bookworm AS source
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/

FROM source AS test
RUN go test -race -timeout 90s ./... && go vet ./...

FROM source AS build
RUN CGO_ENABLED=0 go build -trimpath -o /out/farm-server ./cmd \
    && mkdir -p /out/data && chmod 0700 /out/data

FROM scratch AS runtime
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/farm-server /app/farm-server
COPY --from=build --chown=1000:1000 /out/data/ /data/
WORKDIR /app
ENV ALERT_STATE_PATH=/data/alert_state.json
USER 1000:1000
ENTRYPOINT ["/app/farm-server"]
