FROM golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY examples/audit-archive-health/exporter ./examples/audit-archive-health/exporter
RUN CGO_ENABLED=0 go build -o /out/audit-archive-health-exporter ./examples/audit-archive-health/exporter

FROM scratch

USER 65532:65532
COPY --from=build /out/audit-archive-health-exporter /audit-archive-health-exporter

ENTRYPOINT ["/audit-archive-health-exporter"]
